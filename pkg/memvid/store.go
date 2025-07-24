// Package memvid stores short text snippets inside an MP4 file. Each
// frame carries raw bytes so the hummingbird engine can flutter
// through them quickly when searching.
package memvid

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/pkg/logging"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// videoEncoder abstracts the MP4 backend. The default implementation wraps
// the ffmpeg CLI while build tag `memvid_bindings` switches to cgo bindings.
// CTX-24 tracks progress on the pure Go encoder.
type videoEncoder interface {
	check(*Store) error
	encodeSegments(*Store, []string) error
	decodeSegments(*Store) ([]string, error)
	decodeFrame(*Store, int) (string, error)
}

// Store manages a lightweight MP4 based index. Segments are encoded as tiny
// video frames via ffmpeg (or delegated to the optional memvid-rs binary). A
// small inverted index keeps keyword lookups fast and, when compiled with the
// `memvid_hnsw` build tag, an HNSW index accelerates approximate searches.
type Store struct {
	mu        sync.RWMutex
	dataDir   string
	videoPath string
	loaded    bool
	segments  []string
	keepText  bool
	// The built-in map uses the Swiss Table implementation since Go 1.24,
	// which keeps lookups fast even when the in-memory index grows.
	index       map[int][]int  // word ID -> segment positions
	words       map[string]int // lowercased word -> ID
	nextWordID  int
	rustBin     string     // optional memvid-rs binary
	ffmpegPath  string     // ffmpeg executable used for encoding/decoding
	ffmpegCodec string     // video codec passed to ffmpeg (default libx264rgb)
	ffmpegArgs  []string   // additional ffmpeg arguments for encoding
	jobs        int        // number of parallel workers when building
	hnsw        *hnswIndex // optional approximate index
	embed       func(string) ([]float64, error)
	enc         videoEncoder
	cache       map[string]cacheEntry
	cacheTTL    time.Duration
}

type cacheEntry struct {
	res []string
	exp time.Time
}

// cleanupCache removes expired search results from the local map.
func (s *Store) cleanupCache() {
	now := time.Now()
	for q, ce := range s.cache {
		if now.After(ce.exp) {
			delete(s.cache, q)
		}
	}
}

// SetEmbedder overrides the embedding function used for the optional HNSW index.
func (s *Store) SetEmbedder(fn func(string) ([]float64, error)) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	s.embed = fn
	s.mu.Unlock()
}

// NewStore creates a new Memvid store. The MP4 index is not actually
// loaded yet; this only sets up the paths.
func NewStore(dataDir, videoPath string) *Store {
	bin := os.Getenv("MEMVID_RS_BIN")
	ff := config.FFMPEGPath()
	codec := os.Getenv("FFMPEG_CODEC")
	if codec == "" {
		codec = "libx264rgb"
	}
	args := strings.Fields(os.Getenv("FFMPEG_ARGS"))
	jobs := 0
	if v := os.Getenv("MEMVID_JOBS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			jobs = n
		}
	}
	keepText := true
	if v := os.Getenv("MEMVID_KEEP_TEXT"); v == "0" {
		keepText = false
	}
	cacheTTL := time.Duration(0)
	var cache map[string]cacheEntry
	if v := os.Getenv("MEMVID_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cacheTTL = d
			cache = make(map[string]cacheEntry)
		}
	}
	s := &Store{
		dataDir:     dataDir,
		videoPath:   videoPath,
		rustBin:     bin,
		ffmpegPath:  ff,
		ffmpegCodec: codec,
		ffmpegArgs:  args,
		jobs:        jobs,
		keepText:    keepText,
		index:       make(map[int][]int),
		words:       make(map[string]int),
		hnsw:        newHNSW(8),
		embed:       func(t string) ([]float64, error) { return textVec(t), nil },
		enc:         ffmpegCLI{},
		cache:       cache,
		cacheTTL:    cacheTTL,
	}
	if bin != "" {
		logging.Logger.Sugar().Infof("using memvid-rs binary %s", bin)
	} else {
		if _, err := exec.LookPath(ff); err != nil {
			logging.Logger.Sugar().Warnf("memvid backend not available – %s not found", ff)
		} else {
			logging.Logger.Sugar().Infof("memvid using ffmpeg binary %s", ff)
		}
	}
	if cacheTTL > 0 {
		go func() {
			ticker := time.NewTicker(cacheTTL)
			for range ticker.C {
				s.mu.Lock()
				if s.cache != nil {
					s.cleanupCache()
				}
				s.mu.Unlock()
			}
		}()
	}
	return s
}

// Loaded reports whether the MP4 index was built or loaded successfully.
func (s *Store) Loaded() bool {
	return s.loaded
}

// Build scans the documents and writes each segment into the MP4 file. When
// `MEMVID_RS_BIN` is set the call is delegated to the Rust binary. Otherwise
// ffmpeg must be available and is invoked to encode tiny PNG frames. A simple
// in-memory index (and optional HNSW structure) is populated for searches.
func (s *Store) Build() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rustBin != "" {
		out, err := exec.Command(s.rustBin, "encode", s.dataDir, "--output", s.videoPath).CombinedOutput()
		if err != nil {
			logging.Logger.Sugar().Errorf("memvid-rs encode failed: %v", err)
			logging.Logger.Sugar().Errorf("output: %s", string(out))
		} else {
			logging.Logger.Sugar().Infof("memvid-rs created %s", s.videoPath)
			s.loaded = true
			return nil
		}
	}
	if err := s.enc.check(s); err != nil {
		return err
	}
	files := make([]string, 0)
	if err := filepath.WalkDir(s.dataDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		files = append(files, path)
		return nil
	}); err != nil {
		return err
	}
	segs := make([]string, len(files))
	if s.jobs <= 0 {
		s.jobs = runtime.NumCPU()
	}
	jobs := make(chan int, len(files))
	for i := range files {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	var mtx sync.Mutex
	var firstErr error
	for w := 0; w < s.jobs; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				b, err := os.ReadFile(files[idx])
				if err != nil {
					mtx.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mtx.Unlock()
					continue
				}
				segs[idx] = string(b)
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	index := make(map[int][]int)
	words := make(map[string]int)
	nextID := 0
	for i, text := range segs {
		for _, w := range tokenize(text) {
			id, ok := words[w]
			if !ok {
				id = nextID
				words[w] = id
				nextID++
			}
			index[id] = append(index[id], i)
		}
		if s.hnsw != nil {
			vec, err := s.embed(text)
			if err != nil {
				vec = textVec(text)
			}
			s.hnsw.Add(i, vec)
		}
	}
	if err := s.enc.encodeSegments(s, segs); err != nil {
		return err
	}
	if s.keepText {
		s.segments = segs
	} else {
		s.segments = make([]string, len(segs))
	}
	s.index = index
	s.words = words
	s.nextWordID = nextID
	s.loaded = true
	if s.cacheTTL > 0 {
		s.cache = make(map[string]cacheEntry)
	} else {
		s.cache = nil
	}
	logging.Logger.Sugar().Infof("memvid Build() encoded %d segments to %s", len(segs), s.videoPath)
	return nil
}

// Load reconstructs the in-memory structures from the MP4 file. When
// `MEMVID_RS_BIN` is set the function simply checks that the video exists.
// Otherwise ffmpeg is used to decode each frame back into text.
func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rustBin != "" {
		if _, err := os.Stat(s.videoPath); err != nil {
			return err
		}
		s.loaded = true
		return nil
	}
	if err := s.enc.check(s); err != nil {
		return err
	}
	segs, err := s.enc.decodeSegments(s)
	if err != nil {
		return err
	}
	index := make(map[int][]int)
	words := make(map[string]int)
	nextID := 0
	for i, seg := range segs {
		for _, w := range tokenize(seg) {
			id, ok := words[w]
			if !ok {
				id = nextID
				words[w] = id
				nextID++
			}
			index[id] = append(index[id], i)
		}
		if s.hnsw != nil {
			vec, err := s.embed(seg)
			if err != nil {
				vec = textVec(seg)
			}
			s.hnsw.Add(i, vec)
		}
	}
	if s.keepText {
		s.segments = segs
	} else {
		s.segments = make([]string, len(segs))
	}
	s.index = index
	s.words = words
	s.nextWordID = nextID
	s.loaded = true
	if s.cacheTTL > 0 {
		s.cache = make(map[string]cacheEntry)
	} else {
		s.cache = nil
	}
	logging.Logger.Sugar().Infof("memvid Load() loaded %d segments from %s", len(segs), s.videoPath)
	return nil
}

// Search looks up a query in the MP4 index. When the Rust binary is
// configured the call is delegated to it; otherwise results come from
// the in-memory index built during `Build` or `Load`.
func (s *Store) Search(query string, topK int) []string {
	if s.cache != nil {
		s.mu.Lock()
		s.cleanupCache()
		s.mu.Unlock()
	}
	s.mu.RLock()
	locked := true
	defer func() {
		if locked {
			s.mu.RUnlock()
		}
	}()
	if !s.loaded {
		locked = false
		s.mu.RUnlock()
		logging.Logger.Sugar().Warnf("memvid Search() called before Build; returning empty")
		return []string{}
	}
	if topK <= 0 {
		topK = 5
	}
	if s.cache != nil {
		if ce, ok := s.cache[query]; ok {
			if time.Now().After(ce.exp) {
				locked = false
				s.mu.RUnlock()
				s.mu.Lock()
				if cce, ok := s.cache[query]; ok && time.Now().After(cce.exp) {
					delete(s.cache, query)
				}
				s.mu.Unlock()
				s.mu.RLock()
				locked = true
			} else {
				res := ce.res
				if len(res) > topK {
					res = res[:topK]
				}
				out := make([]string, len(res))
				copy(out, res)
				locked = false
				s.mu.RUnlock()
				return out
			}
		}
	}
	if s.rustBin != "" {
		out, err := exec.Command(s.rustBin, "search", query, "--video", s.videoPath).Output()
		if err != nil {
			logging.Logger.Sugar().Errorf("memvid-rs search failed: %v", err)
		} else {
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if len(lines) > 0 {
				if len(lines) > topK {
					lines = lines[:topK]
				}
				res := lines
				locked = false
				s.mu.RUnlock()
				return res
			}
		}
	}
	res := make([]string, 0, topK)
	seen := make(map[int]bool)
searchIndexed:
	for _, w := range tokenize(query) {
		id, ok := s.words[w]
		if !ok {
			continue
		}
		for _, idx := range s.index[id] {
			if !seen[idx] {
				res = append(res, s.getSegment(idx))
				seen[idx] = true
				if len(res) == topK {
					break searchIndexed
				}
			}
		}
	}
	if len(res) < topK && s.hnsw != nil {
		vec, err := s.embed(query)
		if err != nil {
			vec = textVec(query)
		}
		ids := s.hnsw.Search(vec, topK)
		for _, id := range ids {
			if seen[id] || id >= len(s.segments) {
				continue
			}
			res = append(res, s.getSegment(id))
			seen[id] = true
			if len(res) == topK {
				break
			}
		}
	}
	locked = false
	s.mu.RUnlock()
	if s.cache != nil {
		s.mu.Lock()
		s.cleanupCache()
		s.cache[query] = cacheEntry{res: append([]string(nil), res...), exp: time.Now().Add(s.cacheTTL)}
		s.mu.Unlock()
	}
	return res
}

// Segment returns the raw text for the given index. When MEMVID_KEEP_TEXT=0 the
// frame is decoded on demand.
func (s *Store) Segment(idx int) string {
	s.mu.RLock()
	seg := s.getSegment(idx)
	s.mu.RUnlock()
	return seg
}

// Add appends a new segment to the store and rewrites the MP4 file. The
// in-memory index is updated so subsequent searches include the text.
func (s *Store) Add(text string) (int, error) {
	s.mu.Lock()
	defer func() {
		if s.cache != nil {
			s.cleanupCache()
		}
		s.mu.Unlock()
	}()
	if !s.loaded {
		if _, err := os.Stat(s.videoPath); err == nil {
			if err := s.Load(); err != nil {
				return 0, err
			}
		} else {
			s.index = make(map[int][]int)
			s.words = make(map[string]int)
			s.nextWordID = 0
			s.segments = nil
			s.loaded = true
		}
	}
	idx := len(s.segments)
	s.segments = append(s.segments, text)
	for _, w := range tokenize(text) {
		id, ok := s.words[w]
		if !ok {
			id = s.nextWordID
			s.words[w] = id
			s.nextWordID++
		}
		s.index[id] = append(s.index[id], idx)
	}
	if s.hnsw != nil {
		vec, err := s.embed(text)
		if err != nil {
			vec = textVec(text)
		}
		s.hnsw.Add(idx, vec)
	}
	segs := make([]string, len(s.segments))
	for i := range s.segments {
		segs[i] = s.getSegment(i)
	}
	if err := s.enc.encodeSegments(s, segs); err != nil {
		return 0, err
	}
	s.cache = make(map[string]cacheEntry)
	if !s.keepText {
		s.segments[idx] = ""
	}
	return idx, nil
}

// Remove deletes all segments containing the query string and rebuilds the MP4.
func (s *Store) Remove(query string) error {
	s.mu.Lock()
	defer func() {
		if s.cache != nil {
			s.cleanupCache()
		}
		s.mu.Unlock()
	}()
	if !s.loaded {
		return nil
	}
	lower := strings.ToLower(query)
	keep := make([]string, 0, len(s.segments))
	for i := range s.segments {
		seg := s.getSegment(i)
		if !strings.Contains(strings.ToLower(seg), lower) {
			keep = append(keep, seg)
		}
	}
	// rebuild index and optional hnsw
	index := make(map[int][]int)
	words := make(map[string]int)
	nextID := 0
	if s.hnsw != nil {
		s.hnsw = newHNSW(8)
	}
	for i, seg := range keep {
		for _, w := range tokenize(seg) {
			id, ok := words[w]
			if !ok {
				id = nextID
				words[w] = id
				nextID++
			}
			index[id] = append(index[id], i)
		}
		if s.hnsw != nil {
			vec, err := s.embed(seg)
			if err != nil {
				vec = textVec(seg)
			}
			s.hnsw.Add(i, vec)
		}
	}
	if err := s.enc.encodeSegments(s, keep); err != nil {
		return err
	}
	s.cache = make(map[string]cacheEntry)
	if s.keepText {
		s.segments = keep
	} else {
		s.segments = make([]string, len(keep))
	}
	s.index = index
	s.words = words
	s.nextWordID = nextID
	return nil
}

// Stats returns the number of indexed segments and the current size of the
// MP4 file. It succeeds even when the store was not loaded yet so callers can
// inspect an index without triggering a full decode.
func (s *Store) Stats() (int, int64, error) {
	s.mu.RLock()
	count := len(s.segments)
	s.mu.RUnlock()
	fi, err := os.Stat(s.videoPath)
	if err != nil {
		if os.IsNotExist(err) {
			return count, 0, nil
		}
		return count, 0, err
	}
	return count, fi.Size(), nil
}

// Sample returns up to n segments from the beginning of the index. When the
// store does not contain enough entries it returns everything that is available.
func (s *Store) Sample(n int) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if n > len(s.segments) {
		n = len(s.segments)
	}
	res := make([]string, n)
	for i := 0; i < n; i++ {
		res[i] = s.getSegment(i)
	}
	return res
}

func tokenize(text string) []string {
	f := func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}
	parts := strings.FieldsFunc(strings.ToLower(text), f)
	return parts
}

// checkFFmpeg verifies that the ffmpeg binary is available.
func (s *Store) checkFFmpeg() error {
	if _, err := exec.LookPath(s.ffmpegPath); err != nil {
		return err
	}
	return nil
}

// encodeSegmentsFFmpeg writes each segment as a PNG frame and pipes the result
// to ffmpeg which creates the final MP4 file. Using the lossless
// `libx264rgb` codec preserves the bytes exactly so our tiny frames can be
// round‑tripped without errors.
func (s *Store) encodeSegmentsFFmpeg(segs []string) error {
	if len(segs) == 0 {
		if err := os.Remove(s.videoPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		// Nothing to encode
		return nil
	}
	codec := s.ffmpegCodec
	if codec == "" {
		codec = "libx264rgb"
	}
	args := []string{"-loglevel", "error", "-y", "-f", "image2pipe", "-framerate", "1", "-vcodec", "png", "-i", "-", "-c:v", codec, "-crf", "0", "-preset", "ultrafast", "-pix_fmt", "rgb24"}
	args = append(args, s.ffmpegArgs...)
	args = append(args, s.videoPath)
	cmd := exec.Command(s.ffmpegPath, args...)
	w, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	bw := bufio.NewWriter(w)
	for _, seg := range segs {
		img := segmentImage(seg)
		if err := png.Encode(bw, img); err != nil {
			w.Close()
			return err
		}
	}
	if err := bw.Flush(); err != nil {
		w.Close()
		return err
	}
	w.Close()
	return cmd.Wait()
}

// decodeSegmentsFFmpeg reverses encodeSegmentsFFmpeg by piping frames out of
// ffmpeg and decoding the pixel data back into strings. The decode loop treats
// io.ErrUnexpectedEOF as the natural end of the PNG stream so partial reads do
// not abort the load process.
func (s *Store) decodeSegmentsFFmpeg() ([]string, error) {
	cmd := exec.Command(s.ffmpegPath, "-loglevel", "error", "-i", s.videoPath, "-f", "image2pipe", "-vcodec", "png", "-")
	r, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	res := make([]string, 0)
	for {
		img, err := png.Decode(r)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		if err != nil {
			cmd.Process.Kill()
			return nil, err
		}
		res = append(res, decodeImage(img))
	}
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	return res, nil
}

// decodeFrameFFmpeg extracts a single frame from the MP4 file and decodes it
// back into text. It is used when keepText is disabled and a segment is lazily
// loaded.
func (s *Store) decodeFrameFFmpeg(idx int) (string, error) {
	cmd := exec.Command(s.ffmpegPath, "-loglevel", "error", "-i", s.videoPath,
		"-vf", fmt.Sprintf("select=eq(n\\,%d)", idx), "-vframes", "1",
		"-f", "image2pipe", "-vcodec", "png", "-")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		return "", err
	}
	return decodeImage(img), nil
}

// getSegment returns the text for the given index. When keepText is false the
// segment is decoded from the video on first access and cached in memory.
func (s *Store) getSegment(idx int) string {
	if idx >= len(s.segments) {
		return ""
	}
	if s.segments[idx] != "" {
		return s.segments[idx]
	}
	if s.keepText {
		return ""
	}
	txt, err := s.enc.decodeFrame(s, idx)
	if err == nil {
		s.segments[idx] = txt
		return txt
	}
	return ""
}

// segmentImage converts the text into an image where each pixel encodes up to
// three bytes of data.
func segmentImage(seg string) image.Image {
	data := []byte(seg)
	width := 64
	height := (len(data)+2)/3/width + 1
	if height%2 != 0 {
		height++
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.Black}, image.Point{}, draw.Src)
	for i := 0; i < len(data); i += 3 {
		r := data[i]
		g := byte(0)
		b := byte(0)
		if i+1 < len(data) {
			g = data[i+1]
		}
		if i+2 < len(data) {
			b = data[i+2]
		}
		x := (i / 3) % width
		y := (i / 3) / width
		img.SetRGBA(x, y, color.RGBA{r, g, b, 255})
	}
	return img
}

// decodeImage reconstructs the original text from segmentImage output.
func decodeImage(img image.Image) string {
	b := make([]byte, 0, img.Bounds().Dx()*img.Bounds().Dy()*3)
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			r, g, b2, _ := img.At(x, y).RGBA()
			b = append(b, byte(r>>8), byte(g>>8), byte(b2>>8))
		}
	}
	b = bytes.TrimRight(b, "\x00")
	return string(b)
}

// textVec creates a naive embedding by counting letter frequencies.
func textVec(text string) []float64 {
	vec := make([]float64, 26)
	for _, ch := range strings.ToLower(text) {
		if ch >= 'a' && ch <= 'z' {
			vec[int(ch-'a')]++
		}
	}
	return vec
}

// ffmpegCLI uses the external ffmpeg binary for encoding and decoding.
type ffmpegCLI struct{}

func (ffmpegCLI) check(s *Store) error                          { return s.checkFFmpeg() }
func (ffmpegCLI) encodeSegments(s *Store, segs []string) error  { return s.encodeSegmentsFFmpeg(segs) }
func (ffmpegCLI) decodeSegments(s *Store) ([]string, error)     { return s.decodeSegmentsFFmpeg() }
func (ffmpegCLI) decodeFrame(s *Store, idx int) (string, error) { return s.decodeFrameFFmpeg(idx) }

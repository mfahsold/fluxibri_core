package memvid

import (
	"bufio"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Store is an early stub for the Memvid vector store. It writes
// segments to an MP4 file while scanning the document folder and
// keeps a small in-memory inverted index for keyword lookups. The
// real implementation will encode video frames via ffmpeg and add an
// HNSW index for approximate searches.
//
// TODO(CTX-24): use ffmpeg bindings to encode segments as video frames
// TODO(CTX-25): integrate an HNSW index for approximate nearest-neighbour search
// TODO(CTX-26): evaluate calling the optional memvid-rs binary for better performance
type Store struct {
	dataDir   string
	videoPath string
	loaded    bool
	segments  []string
	index     map[string][]int // lowercased word -> segment positions
	rustBin   string           // optional memvid-rs binary
}

// NewStore creates a new Memvid store. The MP4 index is not actually
// loaded yet; this only sets up the paths.
func NewStore(dataDir, videoPath string) *Store {
	bin := os.Getenv("MEMVID_RS_BIN")
	s := &Store{dataDir: dataDir, videoPath: videoPath, rustBin: bin}
	if bin != "" {
		log.Printf("using memvid-rs binary %s", bin)
	} else {
		log.Printf("memvid backend not available – using stub")
	}
	return s
}

// Loaded reports whether the MP4 index was built or loaded successfully.
func (s *Store) Loaded() bool {
	return s.loaded
}

// Build scans the documents and streams each segment to the MP4 file.
// In this stub we simply write plain text lines, but the structure
// matches how a real encoder would append frames. Meanwhile a small
// inverted index is populated so searches work without the binary.
func (s *Store) Build() error {
	if s.rustBin != "" {
		out, err := exec.Command(s.rustBin, "encode", s.dataDir, "--output", s.videoPath).CombinedOutput()
		if err != nil {
			log.Printf("memvid-rs encode failed: %v", err)
			log.Printf("output: %s", string(out))
		} else {
			log.Printf("memvid-rs created %s", s.videoPath)
			s.loaded = true
			return nil
		}
	}
	segs := make([]string, 0)
	index := make(map[string][]int)
	out, err := os.Create(s.videoPath)
	if err != nil {
		return err
	}
	defer out.Close()
	bw := bufio.NewWriter(out)
	err = filepath.WalkDir(s.dataDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(b)
		if _, err := bw.WriteString(text + "\n"); err != nil {
			return err
		}
		pos := len(segs)
		segs = append(segs, text)
		for _, w := range tokenize(text) {
			index[w] = append(index[w], pos)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := bw.Flush(); err != nil {
		return err
	}
	s.segments = segs
	s.index = index
	s.loaded = true
	log.Printf("memvid Build() stub wrote %d segments to %s", len(segs), s.videoPath)
	return nil
}

// Load reads the stub index from the MP4 file and rebuilds the
// in-memory structures. The file is expected to contain one segment
// per line.
func (s *Store) Load() error {
	f, err := os.Open(s.videoPath)
	if err != nil {
		return err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	segs := make([]string, 0)
	index := make(map[string][]int)
	for scanner.Scan() {
		seg := scanner.Text()
		pos := len(segs)
		segs = append(segs, seg)
		for _, w := range tokenize(seg) {
			index[w] = append(index[w], pos)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	s.segments = segs
	s.index = index
	s.loaded = true
	log.Printf("memvid Load() stub loaded %d segments from %s", len(segs), s.videoPath)
	return nil
}

// Search looks up a query in the MP4 index. When the Rust binary is
// configured the call is delegated to it; otherwise results come from
// the in-memory index built during `Build` or `Load`.
func (s *Store) Search(query string, topK int) []string {
	if !s.loaded {
		log.Printf("memvid Search() called before Build; returning empty")
		return []string{}
	}
	if topK <= 0 {
		topK = 5
	}
	if s.rustBin != "" {
		out, err := exec.Command(s.rustBin, "search", query, "--video", s.videoPath).Output()
		if err != nil {
			log.Printf("memvid-rs search failed: %v", err)
		} else {
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if len(lines) > 0 {
				if len(lines) > topK {
					lines = lines[:topK]
				}
				return lines
			}
		}
	}
	res := make([]string, 0, topK)
	seen := make(map[int]bool)
	for _, w := range tokenize(query) {
		for _, idx := range s.index[w] {
			if !seen[idx] {
				res = append(res, s.segments[idx])
				seen[idx] = true
				if len(res) == topK {
					return res
				}
			}
		}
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

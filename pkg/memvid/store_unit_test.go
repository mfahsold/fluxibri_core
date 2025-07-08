package memvid

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

func TestSegmentImageRoundTrip(t *testing.T) {
	seg := "fluxibri"
	img := segmentImage(seg)
	out := decodeImage(img)
	if out != seg {
		t.Fatalf("round-trip mismatch: %q != %q", out, seg)
	}
}

func TestTokenizeAndTextVec(t *testing.T) {
	words := tokenize("Hello, World! 123")
	exp := []string{"hello", "world", "123"}
	if !reflect.DeepEqual(words, exp) {
		t.Fatalf("unexpected tokens %v", words)
	}
	vec := textVec("abAB")
	if vec[0] != 2 || vec[1] != 2 {
		t.Fatalf("unexpected vector %v", vec[:2])
	}
}

func TestSearchInMemory(t *testing.T) {
	s := &Store{
		loaded:   true,
		segments: []string{"alpha one", "beta two"},
		index: map[string][]int{
			"alpha": {0},
			"one":   {0},
			"beta":  {1},
			"two":   {1},
		},
		keepText: true,
	}
	res := s.Search("beta", 1)
	if len(res) != 1 || res[0] != "beta two" {
		t.Fatalf("unexpected result %v", res)
	}
	res = s.Search("one beta", 2)
	if !reflect.DeepEqual(res, []string{"alpha one", "beta two"}) {
		t.Fatalf("unexpected multi result %v", res)
	}
}

func TestGetSegmentLazyLoad(t *testing.T) {
	img := segmentImage("bird")
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode: %v", err)
	}

	dir := t.TempDir()
	pngPath := filepath.Join(dir, "f.png")
	if err := os.WriteFile(pngPath, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
	script := filepath.Join(dir, "ffmpeg_mock.sh")
	if err := os.WriteFile(script, []byte("#!/usr/bin/env bash\ncat "+strconv.Quote(pngPath)+"\n"), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}
	s := &Store{
		videoPath:  "dummy.mp4",
		ffmpegPath: script,
		segments:   []string{""},
		keepText:   false,
	}
	got := s.getSegment(0)
	if got != "bird" {
		t.Fatalf("expected bird, got %q", got)
	}
	if s.segments[0] != "bird" {
		t.Fatalf("segment not cached")
	}
}

func TestBuildLoadWithMockFFmpeg(t *testing.T) {
	dir := t.TempDir()
	docDir := filepath.Join(dir, "docs")
	os.Mkdir(docDir, 0o755)
	os.WriteFile(filepath.Join(docDir, "a.txt"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(docDir, "b.txt"), []byte("bye"), 0o644)
	script := filepath.Join(dir, "ffmpeg.sh")
	content := `#!/usr/bin/env bash
last=${!#}
if [[ "$last" == "-" ]]; then
  for ((i=1;i<=$#;i++)); do
    if [[ ${!i} == "-i" ]]; then
      j=$((i+1))
      cat ${!j}
      exit 0
    fi
  done
else
  cat > "$last"
fi`
	os.WriteFile(script, []byte(content), 0o755)
	s := NewStore(docDir, filepath.Join(dir, "vid.mp4"))
	s.ffmpegPath = script
	if err := s.Build(); err != nil {
		t.Fatalf("build: %v", err)
	}
	s2 := NewStore(docDir, filepath.Join(dir, "vid.mp4"))
	s2.ffmpegPath = script
	if err := s2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}
	res := s2.Search("hello", 2)
	if len(res) == 0 || res[0] != "hello" {
		t.Fatalf("unexpected result %v", res)
	}
}

package lora

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSaveAdapterToGGUF(t *testing.T) {
	ad := Adapter{1, 2, 3}
	dir := t.TempDir()
	path := filepath.Join(dir, "ad.gguf")
	if err := SaveAdapterToGGUF(path, ad); err != nil {
		t.Fatalf("save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data[:4]) != "GGUF" {
		t.Fatalf("missing magic")
	}
	r := bytes.NewReader(data[4:])
	var ver uint32
	var nTensor int64
	var nKV int64
	binary.Read(r, binary.LittleEndian, &ver)
	binary.Read(r, binary.LittleEndian, &nTensor)
	binary.Read(r, binary.LittleEndian, &nKV)
	if nTensor != 1 || nKV != 1 {
		t.Fatalf("unexpected counts")
	}
	var klen uint64
	binary.Read(r, binary.LittleEndian, &klen)
	key := make([]byte, klen)
	r.Read(key)
	var typ int32
	binary.Read(r, binary.LittleEndian, &typ)
	var vlen uint64
	binary.Read(r, binary.LittleEndian, &vlen)
	val := make([]byte, vlen)
	r.Read(val)
	if string(key) != "general.architecture" || string(val) != "meta-lora" {
		t.Fatalf("kv mismatch")
	}
	var nameLen uint32
	binary.Read(r, binary.LittleEndian, &nameLen)
	name := make([]byte, nameLen)
	r.Read(name)
	var ndims uint32
	binary.Read(r, binary.LittleEndian, &ndims)
	var dim uint64
	binary.Read(r, binary.LittleEndian, &dim)
	var dtype uint32
	binary.Read(r, binary.LittleEndian, &dtype)
	var offset uint64
	binary.Read(r, binary.LittleEndian, &offset)

	if string(name) != "adapter" || dim != uint64(len(ad)) {
		t.Fatalf("tensor meta mismatch")
	}

	vals := make([]float32, len(ad))
	if _, err := r.Seek(int64(offset)-4, io.SeekStart); err != nil {
		t.Fatalf("seek: %v", err)
	}
	for i := range vals {
		binary.Read(r, binary.LittleEndian, &vals[i])
	}
	if !reflect.DeepEqual(vals, []float32(ad)) {
		t.Fatalf("data mismatch: %v", vals)
	}
}

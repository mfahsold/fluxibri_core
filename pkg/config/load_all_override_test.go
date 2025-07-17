package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestLoadAllOverride(t *testing.T) {
	envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env"), []byte("RETRIEVER_PORT=9105\n"), 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)

	viper.Reset()
	os.Unsetenv("RETRIEVER_PORT")
	if err := LoadAll(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if viper.GetString("RETRIEVER_PORT") != "9105" {
		t.Fatalf("viper override failed: %s", viper.GetString("RETRIEVER_PORT"))
	}
}

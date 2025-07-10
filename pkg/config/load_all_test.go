package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestLoadAll(t *testing.T) {
	dir := t.TempDir()
	env := []byte("REDIS_HOST=1.2.3.4\n")
	os.WriteFile(filepath.Join(dir, ".env"), env, 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)

	os.Unsetenv("REDIS_PORT")
	os.Unsetenv("REDIS_HOST")
	viper.Reset()

	if err := LoadAll(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if os.Getenv("REDIS_HOST") != "1.2.3.4" {
		t.Fatalf("env not applied")
	}
	if viper.GetString("REDIS_HOST") != "1.2.3.4" {
		t.Fatalf("viper missing env")
	}
	if viper.GetString("REDIS_PORT") != "6379" {
		t.Fatalf("default missing")
	}
}

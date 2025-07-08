package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestRedisAddrDefault(t *testing.T) {
	Load()
	got := RedisAddr()
	if got != "localhost:6379" {
		t.Fatalf("addr %s", got)
	}
}

func TestApplyCGOEnv(t *testing.T) {
	Load()
	os.Setenv("CGO_CFLAGS", "")
	viper.Set("CGO_CFLAGS", "-I/foo")
	ApplyCGOEnv()
	if os.Getenv("CGO_CFLAGS") != "-I/foo" {
		t.Fatalf("flag not applied")
	}
}

func TestLoadConfigFile(t *testing.T) {
	dir := t.TempDir()
	cfg := []byte("REDIS_PORT = 6380\n")
	os.WriteFile(filepath.Join(dir, "config.toml"), cfg, 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)

	Load()
	if p := viper.GetInt("REDIS_PORT"); p != 6380 {
		t.Fatalf("got %d", p)
	}
}

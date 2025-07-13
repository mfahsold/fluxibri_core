package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestRedisAddrDefault(t *testing.T) {
	envLoaded = false
	Load()
	got := RedisAddr()
	if got != "localhost:6379" {
		t.Fatalf("addr %s", got)
	}
}

func TestApplyCGOEnv(t *testing.T) {
	envLoaded = false
	Load()
	t.Setenv("CGO_CFLAGS", "")
	viper.Set("CGO_CFLAGS", "-I/foo")
	ApplyCGOEnv()
	if os.Getenv("CGO_CFLAGS") != "-I/foo" {
		t.Fatalf("flag not applied")
	}
}

func TestLoadConfigFile(t *testing.T) {
	envLoaded = false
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

func TestModelCacheDirDefault(t *testing.T) {
	envLoaded = false
	t.Setenv("MODEL_CACHE", "")
	t.Setenv("HOME", "/home/test")
	Load()
	got := ModelCacheDir()
	want := filepath.Join("/home/test", "fluxibri-models")
	if got != want {
		t.Fatalf("cache dir %s want %s", got, want)
	}
}

func TestModelCacheDirEnv(t *testing.T) {
	envLoaded = false
	t.Setenv("MODEL_CACHE", "/tmp/cache")
	Load()
	if ModelCacheDir() != "/tmp/cache" {
		t.Fatal("MODEL_CACHE not used")
	}
}

func TestCTXStoreDefault(t *testing.T) {
	envLoaded = false
	t.Setenv("CTX_STORE", "")
	Load()
	if CTXStore() != "redissearch" {
		t.Fatalf("got %s", CTXStore())
	}
}

func TestHardwareFileDefault(t *testing.T) {
	envLoaded = false
	t.Setenv("HARDWARE_FILE", "")
	Load()
	if HardwareFile() != "infra/hardware.yaml" {
		t.Fatalf("got %s", HardwareFile())
	}
}

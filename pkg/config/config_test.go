package config

import (
	"os"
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

package simpleworker

import (
	"fmt"
	"log"
	"runtime"
	"strings"
	"testing"
)

func TestLoadConfigDefaults(t *testing.T) {
	opt := Options{ModelEnv: "MODEL_PATH", QueueEnv: "Q", DefaultQueue: "d"}
	t.Setenv("MODEL_PATH", "/m")
	cfg := loadConfig(opt)
	if cfg.redisAddr != "localhost:6379" {
		t.Fatalf("addr %s", cfg.redisAddr)
	}
	if cfg.modelPath != "/m" {
		t.Fatalf("model %s", cfg.modelPath)
	}
	if cfg.queue != "d" {
		t.Fatalf("queue %s", cfg.queue)
	}
	if cfg.threads != runtime.NumCPU() {
		t.Fatalf("threads %d", cfg.threads)
	}
}

func TestCheckModelPath(t *testing.T) {
	var msg string
	Fatalf = func(f string, a ...interface{}) { msg = fmt.Sprintf(f, a...) }
	defer func() { Fatalf = log.Fatalf }()
	checkModelPath("X", "")
	if !strings.Contains(msg, "X") {
		t.Fatalf("missing env name in %q", msg)
	}
}

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"testing"

	"github.com/spf13/viper"
)

type bindFixture struct {
	Endpoint string `mapstructure:"endpoint"`
	Timeout  int    `mapstructure:"timeout"`
	Enabled  bool   `mapstructure:"enabled"`
}

type nestedFixture struct {
	Queue string `mapstructure:"queue"`
}

type workerFixture struct {
	Threads int           `mapstructure:"threads"`
	Redis   bindFixture   `mapstructure:"redis"`
	Voice   nestedFixture `mapstructure:"voice"`
}

func TestBind_AllSettings(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	viper.Set("endpoint", "localhost:9000")
	viper.Set("timeout", "15")
	viper.Set("enabled", "1")

	var cfg bindFixture
	if err := Bind("", &cfg); err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	if cfg.Endpoint != "localhost:9000" || cfg.Timeout != 15 || !cfg.Enabled {
		t.Fatalf("unexpected decode: %+v", cfg)
	}
}

func TestBind_Prefix(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	viper.Set("worker.threads", 4)
	viper.Set("worker.redis.endpoint", "redis:6379")
	viper.Set("worker.redis.timeout", 5)
	viper.Set("worker.redis.enabled", true)
	viper.Set("worker.voice.queue", "jobs.voice")

	var cfg workerFixture
	if err := Bind("worker", &cfg); err != nil {
		t.Fatalf("Bind error: %v", err)
	}
	if cfg.Threads != 4 || cfg.Redis.Endpoint != "redis:6379" || cfg.Redis.Timeout != 5 || !cfg.Redis.Enabled {
		t.Fatalf("unexpected worker decode: %+v", cfg)
	}
	if cfg.Voice.Queue != "jobs.voice" {
		t.Fatalf("unexpected voice queue: %s", cfg.Voice.Queue)
	}
}

func TestBindMissingPrefix(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	var cfg bindFixture
	if err := Bind("unknown", &cfg); err == nil {
		t.Fatalf("expected error for missing prefix")
	}
}

func TestBindNilTarget(t *testing.T) {
	if err := Bind("", nil); err == nil {
		t.Fatalf("expected error when target is nil")
	}
}

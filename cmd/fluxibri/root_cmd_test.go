package main

import (
	"errors"
	"testing"
)

func TestNewRootCmdSubcommands(t *testing.T) {
	cmd := newRootCmd()
	wants := []string{"dev-up", "devstack", "install", "check", "env-info", "logs", "cleanup", "prompt", "pull", "model", "api"}
	for _, w := range wants {
		found := false
		for _, c := range cmd.Commands() {
			if c.Name() == w {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("subcommand %s not found", w)
		}
	}
}

func TestRunEConfigError(t *testing.T) {
	orig := loadAll
	loadAll = func() error { return errors.New("boom") }
	defer func() { loadAll = orig }()

	if err := RunE(); err == nil {
		t.Fatal("expected error")
	}
}

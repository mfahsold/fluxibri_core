package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestRunBootstrapWorkerSudo(t *testing.T) {
	var calls []string
	execCommand = func(name string, args ...string) *exec.Cmd {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return exec.Command("true")
	}
	getEuid = func() int { return 1000 }
	defer func() { execCommand = exec.Command; getEuid = os.Geteuid }()

	if err := runBootstrapWorker(true, true, false, "", "", ""); err != nil {
		t.Fatalf("runBootstrapWorker: %v", err)
	}
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "sudo ") {
		t.Fatalf("expected sudo call, got %v", calls)
	}
}

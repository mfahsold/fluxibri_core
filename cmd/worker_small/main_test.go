package main

import (
	"log"
	"testing"
)

func TestCheckModelPathEmpty(t *testing.T) {
	called := false
	fatalf = func(format string, args ...interface{}) {
		called = true
	}
	defer func() { fatalf = log.Fatalf }()
	checkModelPath("")
	if !called {
		t.Fatal("fatalf not triggered")
	}
}

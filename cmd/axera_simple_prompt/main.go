package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func main() {
	flag.Parse()
	args := flag.Args()
	
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, `Quick Axera Prompt Tool

Usage: axera_quick_prompt "your prompt"

Examples:
  axera_quick_prompt "What is 2+2?"
  axera_quick_prompt "Explain quantum computing"

This tool will auto-detect and use the best available inference backend.
`)
		os.Exit(1)
	}
	
	prompt := strings.Join(args, " ")
	
	// Try various backends
	if tryOllama(prompt) {
		return
	}
	
	if tryLocalAI(prompt) {
		return
	}
	
	// Print help
	fmt.Printf("\n════════════════════════════════════════════════════════════════\n")
	fmt.Printf("❌ No inference backend found!\n")
	fmt.Printf("\nAvailable options:\n")
	fmt.Printf("  1. Ollama: ollama serve\n")
	fmt.Printf("  2. LocalAI: localai start\n")
	fmt.Printf("\n════════════════════════════════════════════════════════════════\n\n")
	os.Exit(1)
}

func tryOllama(prompt string) bool {
	// Check if ollama is in PATH
	path, err := exec.LookPath("ollama")
	if err != nil {
		return false
	}
	
	// Try to run ollama generate with a model
	// First try common models
	models := []string{"mistral", "qwen2.5:0.5b", "tinyllama", "neural-chat"}
	
	for _, model := range models {
		cmd := exec.Command(path, "run", model, prompt)
		output, err := cmd.CombinedOutput()
		if err == nil {
			fmt.Printf("\n════════════════════════════════════════════════════════════════\n")
			fmt.Printf("Query: %s\n", prompt)
			fmt.Printf("════════════════════════════════════════════════════════════════\n\n")
			fmt.Printf("%s\n", strings.TrimSpace(string(output)))
			fmt.Printf("\n════════════════════════════════════════════════════════════════\n\n")
			return true
		}
	}
	
	return false
}

func tryLocalAI(prompt string) bool {
	path, err := exec.LookPath("localai")
	if err != nil {
		return false
	}
	
	cmd := exec.Command(path, "run", prompt)
	output, err := cmd.CombinedOutput()
	if err == nil {
		fmt.Printf("\n════════════════════════════════════════════════════════════════\n")
		fmt.Printf("Query: %s\n", prompt)
		fmt.Printf("════════════════════════════════════════════════════════════════\n\n")
		fmt.Printf("%s\n", strings.TrimSpace(string(output)))
		fmt.Printf("\n════════════════════════════════════════════════════════════════\n\n")
		return true
	}
	
	return false
}

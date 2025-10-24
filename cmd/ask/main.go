package main

// Relevance assessment (2025-10-23): CLI entry point still pending LocalAI/Ollama orchestration wiring; keep active and update once adapters land.

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	// Parse flags
	backend := flag.String("backend", "localai", "Backend to use: localai or ollama")
	timeout := flag.Duration("timeout", 30*time.Second, "Request timeout")
	verbose := flag.Bool("v", false, "Verbose output (show tier selection)")
	interactive := flag.Bool("i", false, "Interactive mode (prompt for multiple queries)")
	flag.Parse()

	args := flag.Args()

	// Interactive mode
	if *interactive {
		runInteractive(*backend, *timeout, *verbose)
		return
	}

	// Single query mode
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "Usage: ask [flags] <query>\n")
		fmt.Fprintf(os.Stderr, "  ask \"What is 2+2?\"\n")
		fmt.Fprintf(os.Stderr, "  ask -backend ollama -v \"Complex question...\"\n")
		fmt.Fprintf(os.Stderr, "  ask -i (interactive mode)\n")
		fmt.Fprintf(os.Stderr, "\nFlags:\n")
		flag.PrintDefaults()
		os.Exit(1)
	}

	query := strings.Join(args, " ")
	runQuery(query, *backend, *timeout, *verbose)
}

// runQuery executes a single query against the orchestrator
func runQuery(query string, backend string, timeout time.Duration, verbose bool) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// TODO: Wire to actual orchestrator
	fmt.Printf("Query: %s\n", query)
	fmt.Printf("Backend: %s\n", backend)
	fmt.Printf("Timeout: %s\n", timeout)

	// This will be wired to the actual cascade logic
	result, err := queryOrchestrator(ctx, query, backend, verbose)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println(result)
}

// runInteractive starts an interactive prompt loop
func runInteractive(backend string, timeout time.Duration, verbose bool) {
	fmt.Printf("🚀 Fluxibri Interactive Mode (backend: %s)\n", backend)
	fmt.Println("Enter queries or 'exit' to quit. 'help' for commands.")
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			break
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		switch input {
		case "exit", "quit", "q":
			fmt.Println("Goodbye!")
			return
		case "help", "?":
			printHelp()
			continue
		case "verbose":
			verbose = !verbose
			fmt.Printf("Verbose: %v\n", verbose)
			continue
		}

		// Execute query
		runQuery(input, backend, timeout, verbose)
		fmt.Println()
	}
}

// queryOrchestrator sends the query to the orchestrator
// This is a placeholder that will be wired to the actual implementation
func queryOrchestrator(ctx context.Context, query string, backend string, verbose bool) (string, error) {
	// TODO: Implement actual orchestrator call
	// For now, this is a placeholder

	// Example of what it should do:
	// 1. Connect to orchestrator (localhost:9000)
	// 2. Send query with backend preference
	// 3. Wait for response
	// 4. Return formatted result

	// Placeholder response
	start := time.Now()

	// Simulate processing
	select {
	case <-time.After(1 * time.Second):
		duration := time.Since(start)

		var result string
		if verbose {
			result = fmt.Sprintf("[DEBUG] Tier: micro | Duration: %dms\n", duration.Milliseconds())
		}
		result += fmt.Sprintf("Response: The answer to '%s' would be processed by %s backend.", query, backend)

		return result, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func printHelp() {
	fmt.Println(`
Commands:
  exit, quit, q  - Exit interactive mode
  verbose        - Toggle verbose output
  help, ?        - Show this help

Examples:
  > What is 2+2?
  > Explain neural networks
  > erstelle mir ein Gedicht
`)
}

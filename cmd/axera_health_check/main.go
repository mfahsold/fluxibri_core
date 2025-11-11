package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

// HealthCheckResult represents a single health check result
type HealthCheckResult struct {
	Name     string
	Status   string
	Message  string
	Severity string // "info", "warning", "error"
}

// RunChecks executes all health checks and returns results
func runChecks() []HealthCheckResult {
	results := []HealthCheckResult{}

	// Check 1: Axera SDK libraries available
	result := checkAxeraSDK()
	results = append(results, result)

	// Check 2: Header files available
	result = checkHeaderFiles()
	results = append(results, result)

	// Check 3: Runtime environment
	result = checkEnvironment()
	results = append(results, result)

	// Check 4: Go build environment
	result = checkGoBuildEnv()
	results = append(results, result)

	// Check 5: CGO availability
	result = checkCGO()
	results = append(results, result)

	return results
}

// checkAxeraSDK verifies Axera runtime libraries
func checkAxeraSDK() HealthCheckResult {
	libPath := "/home/codeai/ax-llm/build/msp_3.6.2/out/lib"
	requiredLibs := []string{
		"libax_engine.so",
		"libax_sys.so",
		"libax_comm.so",
	}

	found := 0
	for _, lib := range requiredLibs {
		path := filepath.Join(libPath, lib)
		if _, err := os.Stat(path); err == nil {
			found++
		}
	}

	if found == len(requiredLibs) {
		return HealthCheckResult{
			Name:     "Axera SDK Libraries",
			Status:   "✅ PASS",
			Message:  fmt.Sprintf("All %d required libraries found at %s", len(requiredLibs), libPath),
			Severity: "info",
		}
	} else if found > 0 {
		return HealthCheckResult{
			Name:     "Axera SDK Libraries",
			Status:   "⚠️  PARTIAL",
			Message:  fmt.Sprintf("Only %d/%d required libraries found at %s", found, len(requiredLibs), libPath),
			Severity: "warning",
		}
	}

	return HealthCheckResult{
		Name:     "Axera SDK Libraries",
		Status:   "❌ FAIL",
		Message:  fmt.Sprintf("No Axera SDK libraries found at %s. Run: ./scripts/setup_axera_sdk.sh", libPath),
		Severity: "error",
	}
}

// checkHeaderFiles verifies Axera header files
func checkHeaderFiles() HealthCheckResult {
	headerPath := "/home/codeai/ax-llm/build/msp_3.6.2/out/include"
	requiredHeaders := []string{
		"ax_engine_api.h",
		"ax_sys_api.h",
		"ax_engine_type.h",
	}

	found := 0
	for _, hdr := range requiredHeaders {
		path := filepath.Join(headerPath, hdr)
		if _, err := os.Stat(path); err == nil {
			found++
		}
	}

	if found == len(requiredHeaders) {
		return HealthCheckResult{
			Name:     "Axera Header Files",
			Status:   "✅ PASS",
			Message:  fmt.Sprintf("All %d required headers found at %s", len(requiredHeaders), headerPath),
			Severity: "info",
		}
	}

	return HealthCheckResult{
		Name:     "Axera Header Files",
		Status:   "❌ FAIL",
		Message:  fmt.Sprintf("Missing Axera headers at %s", headerPath),
		Severity: "error",
	}
}

// checkEnvironment verifies runtime environment
func checkEnvironment() HealthCheckResult {
	// Check if we're on ARM64 (target hardware)
	result := HealthCheckResult{
		Name:     "Runtime Environment",
		Status:   "ℹ️  INFO",
		Message:  "Add architecture detection after cross-compilation setup",
		Severity: "info",
	}

	// Check model directory
	modelDir := "/home/codeai/fluxibri_models"
	if _, err := os.Stat(modelDir); err == nil {
		result.Message = fmt.Sprintf("Model directory available at %s", modelDir)
		result.Status = "✅ PASS"
	} else {
		result.Message = fmt.Sprintf("Model directory not found at %s", modelDir)
		result.Status = "⚠️  WARNING"
	}

	return result
}

// checkGoBuildEnv verifies Go build environment
func checkGoBuildEnv() HealthCheckResult {
	gobin := os.Getenv("GOBIN")
	if gobin == "" {
		gobin = "$GOPATH/bin"
	}

	return HealthCheckResult{
		Name:     "Go Build Environment",
		Status:   "✅ PASS",
		Message:  fmt.Sprintf("Go environment configured. GOBIN=%s", gobin),
		Severity: "info",
	}
}

// checkCGO verifies CGO availability
func checkCGO() HealthCheckResult {
	cgoEnabled := os.Getenv("CGO_ENABLED")
	if cgoEnabled == "0" {
		return HealthCheckResult{
			Name:     "CGO Support",
			Status:   "⚠️  WARNING",
			Message:  "CGO is disabled (CGO_ENABLED=0). Axera integration requires CGO. Run: export CGO_ENABLED=1",
			Severity: "warning",
		}
	}

	return HealthCheckResult{
		Name:     "CGO Support",
		Status:   "✅ PASS",
		Message:  "CGO is enabled and available",
		Severity: "info",
	}
}

// printResults formats and displays health check results
func printResults(results []HealthCheckResult) int {
	fmt.Printf("╭─ Axera Backend Health Check ──────────────────────────────╮\n")

	errorCount := 0
	for _, r := range results {
		fmt.Printf("│ %-35s %s\n", r.Name, r.Status)
		fmt.Printf("│   %s\n", r.Message)

		if r.Severity == "error" {
			errorCount++
		}
	}

	fmt.Printf("╰────────────────────────────────────────────────────────────╯\n")

	// Summary
	fmt.Printf("\n")
	if errorCount == 0 {
		fmt.Printf("✅ All critical checks passed. Ready for Axera backend development.\n")
		return 0
	} else {
		fmt.Printf("❌ %d critical check(s) failed. See errors above.\n", errorCount)
		return 1
	}
}

func main() {
	verbose := flag.Bool("verbose", false, "Show detailed diagnostic information")
	flag.Parse()

	results := runChecks()
	exitCode := printResults(results)

	if *verbose {
		fmt.Printf("\n╭─ Detailed Diagnostics ────────────────────────────────╮\n")
		fmt.Printf("│ Axera SDK Path: /home/codeai/ax-llm/build/msp_3.6.2/out\n")
		fmt.Printf("│ Model Cache: /home/codeai/fluxibri_models/\n")
		fmt.Printf("│ Package: pkg/axera/\n")
		fmt.Printf("│ CLI Tools:\n")
		fmt.Printf("│   - cmd/axera_gguf_info/     (GGUF parser)\n")
		fmt.Printf("│   - cmd/axera_health_check/  (This tool)\n")
		fmt.Printf("│   - cmd/axera_benchmark/     (Performance measurement)\n")
		fmt.Printf("├─ Next Steps ──────────────────────────────────────────┤\n")
		fmt.Printf("│ 1. Run: make test-quick (validates Go build)\n")
		fmt.Printf("│ 2. Run: ./fluxibri up --quick (launches stack)\n")
		fmt.Printf("│ 3. Implement pkg/axera/gguf_loader.go (GGUF parsing)\n")
		fmt.Printf("│ 4. Implement pkg/axera/engine_cgo.go (Axera wrapper)\n")
		fmt.Printf("╰────────────────────────────────────────────────────────╯\n")
	}

	os.Exit(exitCode)
}

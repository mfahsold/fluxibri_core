// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package config provides environment setup and build configuration utilities.
//
// This package handles environment variable processing, llama.cpp build configuration,
// prerequisite validation, and local development environment setup. It ensures
// that all necessary build dependencies and runtime requirements are properly
// configured for Fluxibri development and deployment.
//
// # Key Components
//
//   - Environment Loading: .env file processing and variable normalization
//   - Build Configuration: llama.cpp and ONNX build flag generation
//   - Prerequisite Checking: Validation of build dependencies and runtime requirements
//   - Path Resolution: Repository root detection and architecture-specific paths
//
// # Build System Integration
//
// The package integrates with the llama.cpp build system to:
//   - Generate correct CGO flags for the current architecture
//   - Validate that required libraries are present and correctly built
//   - Set up pkg-config paths for proper library detection
//   - Handle optional backends (Vulkan, OpenCL) when available
//
// # Environment Variables
//
// Key environment variables handled by this package:
//   - Build configuration: LLAMA_OPENMP, LLAMA_LTO, CMAKE_BUILD_TYPE
//   - Model paths: MODEL_CACHE, SMALL_MODEL_PATH, MICRO_MODEL_PATH, etc.
//   - Runtime settings: FLUXIBRI_REPO_ROOT, NO_DOTENV, CTX_STORE
//   - Development flags: ENABLE_PPROF, GRPC_LOGGING, FLUXIBRI_DEBUG
//
// # Usage
//
//	// Load environment with validation and build setup
//	err := config.LoadAll()
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Check that all prerequisites are met
//	err = config.CheckPrerequisites(ctx)
//	if err != nil {
//	    log.Fatal("Prerequisites not met:", err)
//	}
//
//	// Generate build environment files
//	err = config.WriteLocalEnv()
//	if err != nil {
//	    log.Fatal(err)
//	}
package config

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"

	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"

	"github.com/joho/godotenv"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// nm output patterns for verifying the llama build. Compiled once at startup
// to avoid repeated regexp compilation during environment checks.
var (
	repackRe = regexp.MustCompile(`[TW] .*ggml_backend_cpu_repack_buffer_type`)
	quantRe  = regexp.MustCompile(`[TW] .*quantize_row_q4_0`)
)

var dockerCommand = func(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "docker", args...)
}

func repoRoot() string {
	if root := os.Getenv("FLUXIBRI_REPO_ROOT"); root != "" {
		return root
	}
	if root := viper.GetString("FLUXIBRI_REPO_ROOT"); root != "" {
		return root
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return wd
		}
		dir = parent
	}
}

// RepoRoot returns the repository root directory.
// It honours FLUXIBRI_REPO_ROOT when provided and otherwise walks up
// from the current working directory until it finds go.mod.
func RepoRoot() string {
	return repoRoot()
}

// needsLlamaArtifacts reports whether the current backend selection still relies
// on locally built llama.cpp archives. Empty/unspecified values default to the
// historical llama.cpp backend so existing developer environments keep working
// without additional configuration.
func needsLlamaArtifacts() bool {
	backend := strings.ToLower(strings.TrimSpace(FluxibriBackend()))
	return backend == "" || backend == "llama.cpp"
}

// WriteLlamaEnv writes CGO flags to config/env/llama_env.sh. The file can be
// sourced by shell scripts so manual builds use the same configuration as the Go
// CLI. The helper now ignores the GOARCH environment variable and always uses
// the host architecture detected by Go. Build the llama library for your machine
// before invoking this function.
func LlamaFlags() (string, string, error) {
	pc := strings.TrimSuffix(GetStringWithFallback("PKG_CONFIG_PATH", GetEnvDirect("PKG_CONFIG_PATH")), string(os.PathListSeparator))
	root := repoRoot()
	arch := runtime.GOARCH
	switch arch {
	case "x86_64":
		arch = "amd64"
	case "aarch64":
		arch = "arm64"
	}
	defaultPC := filepath.Join(root, "third_party", "llama.cpp", "build", arch, "install", "lib", "pkgconfig")
	absPC, err := filepath.Abs(defaultPC)
	if err != nil {
		return "", "", err
	}
	if fi, err := os.Stat(defaultPC); err == nil && fi.IsDir() {
		if pc == "" {
			pc = absPC
		} else {
			pc = absPC + string(os.PathListSeparator) + pc
		}
	}
	pc = strings.TrimSuffix(pc, string(os.PathListSeparator))
	env := append(os.Environ(), "PKG_CONFIG_PATH="+pc)

	cmd := exec.Command(PkgConfigBin(), "--cflags", "llama")
	cmd.Env = env
	cflags, err := cmd.Output()
	if err != nil {
		return "", "", err
	}

	cf := strings.TrimSpace(string(cflags))
	buildInclude := filepath.Join(root, "third_party", "llama.cpp", "build", arch, "include")
	installInclude := filepath.Join(root, "third_party", "llama.cpp", "build", arch, "install", "include")
	if strings.Contains(cf, buildInclude) {
		if fi, err := os.Stat(installInclude); err == nil && fi.IsDir() {
			cf = strings.ReplaceAll(cf, buildInclude, installInclude)
		}
	}

	cmd = exec.Command(PkgConfigBin(), "--libs", "--static", "llama")
	cmd.Env = env
	ldflags, err := cmd.Output()
	if err != nil {
		return "", "", err
	}
	ld := strings.TrimSpace(string(ldflags))

	// Auto-detect and add optional backend libraries that pkg-config might miss
	// This ensures Vulkan and OpenCL backends are linked if they were built
	buildLib := filepath.Join(root, "third_party", "llama.cpp", "build", arch)
	optionalBackends := []struct {
		lib     string
		syslibs []string
	}{
		{"libggml-vulkan.a", []string{"-lvulkan"}},
		{"libggml-opencl.a", []string{"-lOpenCL"}},
	}

	var backendLibs, backendSysLibs []string
	for _, backend := range optionalBackends {
		libPath := filepath.Join(buildLib, backend.lib)
		if _, err := os.Stat(libPath); err == nil {
			// Backend library exists - add it and its system dependencies
			backendLibs = append(backendLibs, "-l:"+backend.lib)
			backendSysLibs = append(backendSysLibs, backend.syslibs...)
		}
	}

	// Inject backend libraries right after libggml-base.a (before system libs)
	// Pattern: -l:libggml-base.a [BACKENDS HERE] -lcurl ...
	if len(backendLibs) > 0 {
		fields := strings.Fields(ld)
		var result []string
		backendInjected := false
		for _, field := range fields {
			result = append(result, field)
			// Inject after libggml-base.a but before system libs
			if !backendInjected && field == "-l:libggml-base.a" {
				result = append(result, backendLibs...)
				backendInjected = true
			}
			// Inject system libs before -lcurl or -lm (whichever comes first)
			if backendInjected && len(backendSysLibs) > 0 && (field == "-lcurl" || field == "-lm") {
				// Insert before this system lib
				result = result[:len(result)-1]
				result = append(result, backendSysLibs...)
				result = append(result, field)
				backendSysLibs = nil // Only inject once
			}
		}
		// If we didn't inject system libs yet, append them at the end
		if len(backendSysLibs) > 0 {
			result = append(result, backendSysLibs...)
		}
		ld = strings.Join(result, " ")
	}

	buildLib = filepath.Join(root, "third_party", "llama.cpp", "build", arch)
	installBase := filepath.Join(root, "third_party", "llama.cpp", "build", arch, "install")
	installLib := filepath.Join(installBase, "lib")
	if fi, err := os.Stat(installLib); err == nil && fi.IsDir() {
		fields := strings.Fields(ld)
		buildLibClean := filepath.Clean(buildLib)
		installBaseClean := filepath.Clean(installBase)
		installLibClean := filepath.Clean(installLib)
		for i, token := range fields {
			if !strings.HasPrefix(token, "-L") || len(token) <= 2 {
				continue
			}
			pathPart := token[2:]
			if pathPart == "" {
				continue
			}
			cleanPath := filepath.Clean(pathPart)
			if hasPathPrefix(cleanPath, installBaseClean) {
				fields[i] = "-L" + cleanPath
				continue
			}
			if hasPathPrefix(cleanPath, buildLibClean) {
				rel, err := filepath.Rel(buildLibClean, cleanPath)
				if err != nil || strings.HasPrefix(rel, "..") {
					continue
				}
				var target string
				rel = filepath.Clean(rel)
				switch rel {
				case ".", "":
					target = installLibClean
				default:
					target = filepath.Join(installBaseClean, rel)
				}
				fields[i] = "-L" + filepath.Clean(target)
			}
		}
		ld = strings.Join(fields, " ")
	}
	if plugin := strings.TrimSpace(GetStringWithFallback("LLAMA_LTO_PLUGIN_FLAGS", GetEnvDirect("LLAMA_LTO_PLUGIN_FLAGS"))); plugin != "" && !strings.Contains(ld, plugin) {
		ld = strings.TrimSpace(ld + " " + plugin)
	}

	// ROBUSTNESS FIX: Ensure OpenMP flags are present when OPENMP is enabled
	// llama.cpp's CMakeLists.txt may not always add -lgomp to llama.pc Libs field,
	// but libggml-cpu.a still contains OpenMP symbols. Add -lgomp explicitly when:
	// 1. LLAMA_OPENMP is not explicitly set to "0"
	// 2. -lgomp is not already present
	// This prevents "undefined reference to GOMP_*" linker errors.
	openmp := GetStringWithFallback("LLAMA_OPENMP", GetEnvDirect("LLAMA_OPENMP"))
	if openmp != "0" {
		// Add OpenMP flags if not present (llama.pc may omit them)
		if !strings.Contains(ld, "-lgomp") {
			ld = strings.TrimSpace(ld + " -lgomp")
		}
		if !strings.Contains(ld, "-fopenmp") {
			ld = strings.TrimSpace(ld + " -fopenmp")
		}
	} else {
		// Only remove if explicitly disabled
		ld = strings.ReplaceAll(ld, "-fopenmp", "")
		ld = strings.ReplaceAll(ld, "-lgomp", "")
	}

	// ROBUSTNESS FIX: Ensure C++ standard library is present and correctly ordered.
	// It must be one of the last libraries in the linker command to resolve symbols
	// from llama.cpp's unicode.cpp (e.g., operator new/delete, vtables).
	// This prevents "undefined reference to operator new", "__cxa_*", "vtable for __cxxabiv1::*" errors.
	// First, remove any existing instances to avoid ordering issues.
	ld = strings.ReplaceAll(ld, "-lstdc++", "")
	// Then, add it back at the end, where it belongs.
	ld = strings.TrimSpace(ld + " -lstdc++")

	// pkg-config already provides correct library order for llama.cpp b6700+
	// Order: -l:libllama.a -l:libggml.a ... -lstdc++ -fopenmp -lgomp
	// DO NOT reorder - llama.cpp b6700 unicode.cpp requires this exact sequence

	return cf, ld, nil
}

// LlamaFlagsManual provides a fallback mechanism for generating CGO flags
// without relying on pkg-config. It manually constructs the CFLAGS and LDFLAGS
// based on the repository structure and detected libraries.
func LlamaFlagsManual() (string, string) {
	root := repoRoot()
	arch := runtime.GOARCH
	switch arch {
	case "x86_64":
		arch = "amd64"
	case "aarch64":
		arch = "arm64"
	}

	// CFLAGS
	cflags := fmt.Sprintf("-I%s -I%s/common -I%s/ggml/include", root, root, root)

	// LDFLAGS
	buildLib := filepath.Join(root, "third_party", "llama.cpp", "build", arch)
	ldflags := fmt.Sprintf("-L%s", buildLib)

	// Start library group to handle circular dependencies
	ldflags += " -Wl,--start-group -l:libllama.a -l:libggml.a -l:libggml-cpu.a -l:libggml-base.a"

	// Auto-detect and add optional backend libraries
	if _, err := os.Stat(filepath.Join(buildLib, "libggml-vulkan.a")); err == nil {
		ldflags += " -l:libggml-vulkan.a"
	}
	if _, err := os.Stat(filepath.Join(buildLib, "libggml-opencl.a")); err == nil {
		ldflags += " -l:libggml-opencl.a"
	}

	// End library group
	ldflags += " -Wl,--end-group"

	// Add system libraries for backends
	if strings.Contains(ldflags, "libggml-vulkan.a") {
		ldflags += " -lvulkan"
	}
	if strings.Contains(ldflags, "libggml-opencl.a") {
		ldflags += " -lOpenCL"
	}

	// Add other system libraries
	ldflags += " -lcurl -lm -lpthread"

	// Add OpenMP flags if enabled
	if GetStringWithFallback("LLAMA_OPENMP", GetEnvDirect("LLAMA_OPENMP")) != "0" {
		ldflags += " -fopenmp -lgomp"
	}

	// Add LTO plugin flags if present
	if plugin := strings.TrimSpace(GetStringWithFallback("LLAMA_LTO_PLUGIN_FLAGS", GetEnvDirect("LLAMA_LTO_PLUGIN_FLAGS"))); plugin != "" {
		ldflags += " " + plugin
	}

	// CRITICAL: Add C++ standard library at the end
	ldflags += " -lstdc++"

	return cflags, ldflags
}

func hasPathPrefix(path, prefix string) bool {
	if path == prefix {
		return true
	}
	prefixWithSep := prefix + string(os.PathSeparator)
	return strings.HasPrefix(path, prefixWithSep)
}

// llamaFlags points to LlamaFlags for tests to override.
var llamaFlags = LlamaFlags

func WriteLlamaEnv() error {
	cflags, ldflags, err := llamaFlags()
	if err != nil {
		return fmt.Errorf("failed to get llama flags: %w", err)
	}
	arch := runtime.GOARCH
	switch arch {
	case "x86_64":
		arch = "amd64"
	case "aarch64":
		arch = "arm64"
	}
	root := repoRoot()
	pcDir := filepath.Join(root, "third_party", "llama.cpp", "build", arch, "install", "lib", "pkgconfig")
	// Also include BitNet stub's pkg-config directory when present
	bitnetPC := filepath.Join(root, "third_party", "bitnet", "build", arch, "install", "lib", "pkgconfig")
	absPC, err := filepath.Abs(pcDir)
	if err != nil {
		return fmt.Errorf("failed to get absolute path for pkg-config directory: %w", err)
	}
	out := fmt.Sprintf("export CGO_CFLAGS=\"%s\"\nexport CGO_CXXFLAGS=\"%s\"\nexport CGO_LDFLAGS=\"%s\"\n", cflags, cflags, ldflags)
	out += "export CGO_LDFLAGS_ALLOW=\"-fopenmp|-flto(=.+)?\"\n"
	if fi, err := os.Stat(pcDir); err == nil && fi.IsDir() {
		out += fmt.Sprintf("export PKG_CONFIG_PATH=\"%s${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}\"\n", absPC)
	}
	if fi, err := os.Stat(bitnetPC); err == nil && fi.IsDir() {
		absBN, _ := filepath.Abs(bitnetPC)
		out += fmt.Sprintf("export PKG_CONFIG_PATH=\"%s${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}\"\n", absBN)
	}
	localEnvDir := filepath.Join(root, "config/env")
	if err := os.MkdirAll(localEnvDir, 0o755); err != nil {
		// Don't fail in read-only containers (e.g., Docker) - CGO env files are only needed for local builds
		logging.Logger.Sugar().Warnf("cannot create local_env directory (read-only filesystem?): %v", err)
		return nil
	}
	if err := os.WriteFile(filepath.Join(localEnvDir, "llama_env.sh"), []byte(out), 0o644); err != nil {
		return fmt.Errorf("cannot write llama_env.sh: %w", err)
	}
	return nil
}

// CheckLlamaEnv verifies that libllama.a exists for the current architecture
// and that CGO_LDFLAGS contains the correct path. It mirrors the logic from
// scripts/check_llama_env.sh so tests can depend on a single source.
func CheckLlamaEnv(ctx context.Context) error {
	arch := runtime.GOARCH
	root := repoRoot()
	dir := filepath.Join(root, "third_party", "llama.cpp", "build", arch)
	lib := filepath.Join(dir, "libllama.a")
	cpu := filepath.Join(dir, "libggml-cpu.a")
	ggml := filepath.Join(dir, "libggml.a")
	base := filepath.Join(dir, "libggml-base.a")
	libs := []string{lib, cpu, ggml, base}
	for _, l := range libs {
		if _, err := os.Stat(l); err != nil {
			flags := "--arch " + arch
			if GetStringWithFallback("LLAMA_LTO", GetEnvDirect("LLAMA_LTO")) == "1" {
				flags = "--lto " + flags
			}
			return fmt.Errorf("%s missing. Run scripts/setup_llama_cpp.sh %s", l, flags)
		}
	}
	if _, err := exec.LookPath("nm"); err != nil {
		return fmt.Errorf("'nm' not found in PATH")
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cmdCtx, "nm", "-g", lib).Output()
	if err != nil {
		return fmt.Errorf("nm failed: %w", err)
	}
	if !repackRe.Match(out) {
		out, err = exec.CommandContext(cmdCtx, "nm", "-g", cpu).Output()
		if err != nil || !repackRe.Match(out) {
			return fmt.Errorf("%s missing ggml_backend_cpu_repack_buffer_type. Run scripts/setup_llama_cpp.sh --force", lib)
		}
	}
	out, err = exec.CommandContext(cmdCtx, "nm", "-g", cpu).Output()
	if err != nil {
		return fmt.Errorf("nm failed: %w", err)
	}
	if !quantRe.Match(out) {
		return fmt.Errorf("%s built without k-quants. Run scripts/setup_llama_cpp.sh --force", cpu)
	}
	if !bytes.Contains(out, []byte("ggml_backend_cpu_reg")) {
		return fmt.Errorf("%s missing ggml_backend_cpu_reg. Run scripts/setup_llama_cpp.sh --force", cpu)
	}
	defs := map[string]struct{}{}
	for _, l := range libs {
		out, err := exec.CommandContext(cmdCtx, "nm", "-g", l).Output()
		if err != nil {
			return fmt.Errorf("nm failed: %w", err)
		}
		for _, line := range bytes.Split(out, []byte{'\n'}) {
			fields := strings.Fields(string(line))
			if len(fields) == 0 {
				continue
			}
			sym := fields[len(fields)-1]
			defs[sym] = struct{}{}
		}
	}

	unresolved := make([]string, 0)
	for _, l := range libs {
		out, err := exec.CommandContext(cmdCtx, "nm", "-u", l).CombinedOutput()
		if err != nil {
			ec := 0
			if e, ok := err.(*exec.ExitError); ok {
				ec = e.ExitCode()
			}
			if ec != 0 && ec != 1 {
				return fmt.Errorf("nm failed: %w", err)
			}
		}
		for _, line := range bytes.Split(out, []byte{'\n'}) {
			sym := strings.TrimSpace(string(line))
			if sym == "" || strings.HasPrefix(sym, "U _Z") || strings.HasPrefix(sym, "U llvm") {
				continue
			}
			if !strings.Contains(sym, "ggml") && !strings.Contains(sym, "gguf") && !strings.Contains(sym, "llama") {
				continue
			}
			fields := strings.Fields(sym)
			if len(fields) == 0 {
				continue
			}
			symName := fields[len(fields)-1]
			if _, ok := defs[symName]; !ok {
				unresolved = append(unresolved, symName)
			}
		}
	}
	if len(unresolved) > 0 {
		return fmt.Errorf("archives have undefined symbols: %s", strings.Join(unresolved, " "))
	}
	if _, err := exec.LookPath(PkgConfigBin()); err != nil {
		return fmt.Errorf("%s not found in PATH", PkgConfigBin())
	}
	// Ensure pkg-config can resolve llama.pc even when PKG_CONFIG_PATH is not
	// exported in the user's shell: prefer the local install path under
	// third_party/llama.cpp/build/<arch>/install/lib/pkgconfig.
	pcArch := runtime.GOARCH
	switch pcArch {
	case "x86_64":
		pcArch = "amd64"
	case "aarch64":
		pcArch = "arm64"
	}
	pcDir := filepath.Join(root, "third_party", "llama.cpp", "build", pcArch, "install", "lib", "pkgconfig")
	env := os.Environ()
	if fi, err := os.Stat(pcDir); err == nil && fi.IsDir() {
		absPC, _ := filepath.Abs(pcDir)
		cur := GetStringWithFallback("PKG_CONFIG_PATH", GetEnvDirect("PKG_CONFIG_PATH"))
		if cur != "" {
			env = append(env, "PKG_CONFIG_PATH="+absPC+":"+cur)
		} else {
			env = append(env, "PKG_CONFIG_PATH="+absPC)
		}
	}
	cmd := exec.Command(PkgConfigBin(), "--exists", "llama")
	cmd.Env = env
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("llama.pc missing: %w", err)
	}

	expectedCFlags, expectedLDFlags, err := llamaFlags()
	if err != nil {
		return fmt.Errorf("resolve llama flags: %w", err)
	}
	normalize := func(s string) []string {
		parts := strings.Fields(strings.TrimSpace(s))
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	missingFlags := func(have, want []string) []string {
		set := make(map[string]struct{}, len(have))
		for _, flag := range have {
			set[flag] = struct{}{}
		}
		missing := make([]string, 0)
		for _, flag := range want {
			if _, ok := set[flag]; !ok {
				missing = append(missing, flag)
			}
		}
		return missing
	}
	haveC := normalize(GetStringWithFallback("CGO_CFLAGS", GetEnvDirect("CGO_CFLAGS")))
	wantC := normalize(expectedCFlags)
	if miss := missingFlags(haveC, wantC); len(miss) > 0 {
		return fmt.Errorf("CGO_CFLAGS missing expected entries: %s. Run scripts/setup_llama_cpp.sh --force", strings.Join(miss, " "))
	}
	haveCXX := normalize(GetStringWithFallback("CGO_CXXFLAGS", GetEnvDirect("CGO_CXXFLAGS")))
	if len(haveCXX) == 0 {
		return fmt.Errorf("CGO_CXXFLAGS unset; regenerate config/env/llama_env.sh via scripts/setup_llama_cpp.sh --force")
	}
	if miss := missingFlags(haveCXX, wantC); len(miss) > 0 {
		return fmt.Errorf("CGO_CXXFLAGS missing expected entries: %s. Run scripts/setup_llama_cpp.sh --force", strings.Join(miss, " "))
	}
	haveLD := normalize(GetStringWithFallback("CGO_LDFLAGS", GetEnvDirect("CGO_LDFLAGS")))
	wantLD := normalize(expectedLDFlags)
	if miss := missingFlags(haveLD, wantLD); len(miss) > 0 {
		return fmt.Errorf("CGO_LDFLAGS missing expected entries: %s. Run scripts/setup_llama_cpp.sh --force", strings.Join(miss, " "))
	}
	return nil
}

func WriteONNXEnv() error {
	home, _ := os.UserHomeDir()
	locations := []string{
		"/usr/local/lib/libonnxruntime.so",
		filepath.Join(home, ".local", "lib", "libonnxruntime.so"),
	}
	libdir := ""
	for _, p := range locations {
		if _, err := os.Stat(p); err == nil {
			libdir = filepath.Dir(p)
			break
		}
	}
	if libdir == "" {
		if out, err := exec.Command("ldconfig", "-p").Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if strings.Contains(line, "libonnxruntime.so") {
					fields := strings.Fields(line)
					if len(fields) > 0 {
						libdir = filepath.Dir(fields[len(fields)-1])
						break
					}
				}
			}
		}
	}
	ldpath := GetStringWithFallback("LD_LIBRARY_PATH", GetEnvDirect("LD_LIBRARY_PATH"))
	if libdir != "" {
		if ldpath != "" {
			ldpath = libdir + ":" + ldpath
		} else {
			ldpath = libdir
		}
	}
	out := fmt.Sprintf("export LD_LIBRARY_PATH=\"%s\"\n", ldpath)
	if err := os.MkdirAll("config/env", 0o755); err != nil {
		// Don't fail in read-only containers (e.g., Docker) - CGO env files are only needed for local builds
		logging.Logger.Sugar().Warnf("cannot create local_env directory (read-only filesystem?): %v", err)
		return nil
	}
	if err := os.WriteFile("config/env/onnx_env.sh", []byte(out), 0o644); err != nil {
		logging.Logger.Sugar().Warnf("cannot write onnx_env.sh: %v", err)
		return nil
	}
	return nil
}

// writeONNXEnv points to WriteONNXEnv for tests to override.
var writeONNXEnv = WriteONNXEnv

func WriteLocalEnv() error {
	if needsLlamaArtifacts() {
		if err := WriteLlamaEnv(); err != nil {
			// Fall back gracefully when llama env is unavailable (e.g., in
			// headless CI or minimal dev containers). Downstream code can still
			// use ONNX or network backends, and unit tests that rely on llama can
			// stub writeLocalEnv.
			logging.Logger.Sugar().Warnf("WriteLlamaEnv failed: %v (continuing with ONNX env)", err)
		}
	} else {
		logging.Logger.Sugar().Debugf("Skipping WriteLlamaEnv for backend %q", FluxibriBackend())
	}
	return writeONNXEnv()
}

// writeLocalEnv points to WriteLocalEnv and is used by tests to stub
// environment file generation.
var writeLocalEnv = WriteLocalEnv

var defaults = map[string]string{
	"REDIS_URL":                         "",
	"REDIS_HOST":                        "localhost",
	"REDIS_PORT":                        "6379",
	"REDIS_PASSWORD":                    "",
	"REDIS_CONTAINER_NAME":              "redis",
	"ORCHESTRATOR_GRPC_PORT":            "9000",
	"RETRIEVER_PORT":                    "9001",
	"CTX_STORE":                         "warp",
	"HARDWARE_FILE":                     "infra/hardware.yaml",
	"REDIS_POOL_SIZE":                   "100",
	"REDIS_POOL_TIMEOUT_MS":             "30000",
	"FFMPEG_PATH":                       "ffmpeg",
	"GRPC_KEEPALIVE_TIME_SEC":           "300",
	"GRPC_KEEPALIVE_TIMEOUT_SEC":        "20",
	"NODE_TTL_SEC":                      "90",
	"NODE_REGISTRY_BACKEND":             "file",
	"LATENT_REASONING_ENABLE":           "1",
	"LATENT_REASONER_ADDR":              "localhost:9105",
	"POWER_BUDGET":                      "0",
	"WEB_RESEARCH_ENABLED":              "0",
	"WEB_RESEARCH_PROVIDER_PRIORITY":    "brave,searxng",
	"WEB_RESEARCH_CACHE_TTL":            "5m",
	"WEB_RESEARCH_MAX_PARALLEL_FETCHES": "3",
	"WEB_RESEARCH_USER_AGENT":           "FluxibriWebResearch/1.0 (+https://fluxibri.ai)",
	"WEB_RESEARCH_ALLOW_ROBOTS_BYPASS":  "0",
	"WEB_RESEARCH_MAX_SNIPPETS":         "6",
	"WEB_RESEARCH_FRESHNESS_DEFAULT":    "",
	"WEB_RESEARCH_DEFAULT_LANGUAGE":     "",
	"WEB_RESEARCH_DEFAULT_COUNTRY":      "",
	"WEB_RESEARCH_DEFAULT_TIER":         "balanced",
	"WEB_RESEARCH_ARCHIVE_TTL":          "",
	"WEB_RESEARCH_ARCHIVE_MAX_DOCS":     "200",
	"WEB_RESEARCH_ARCHIVE_BACKENDS":     "redis,warp",
	"WEB_RESEARCH_WARP_PATH":            "",
	"WORKER_THREADS":                    "6",
	"WORKER_INSECURE":                   "0",
	"JOB_TIMEOUT_SEC":                   "180",
	"JOB_TIMEOUT_MICRO":                 "10",
	"JOB_TIMEOUT_SMALL":                 "30",
	"JOB_TIMEOUT_BIG":                   "180",
	"INACTIVITY_TIMEOUT_SIMPLE_SEC":     "210",
	"INACTIVITY_TIMEOUT_MEDIUM_SEC":     "300",
	"INACTIVITY_TIMEOUT_COMPLEX_SEC":    "420",
	"ABSOLUTE_TIMEOUT_SIMPLE_SEC":       "300",
	"ABSOLUTE_TIMEOUT_MEDIUM_SEC":       "600",
	"ABSOLUTE_TIMEOUT_COMPLEX_SEC":      "900",
	"PROMPT_QUEUE":                      "prompts",
	"MAX_NEW_TOKENS":                    "200",
	"LOG_LEVEL":                         "debug",
	"LOG_FILE":                          "logs/fluxi.log",
	"LOG_TOKEN_STREAM":                  "1",
	"FLUXIBRI_DEBUG":                    "1",
	"ENABLE_PPROF":                      "true",
	"PPROF_PORT":                        "6060",
	"PROM_PORT":                         "8000",
	"GRPC_LOGGING":                      "1",
	"EXPOSE_RETRIEVER":                  "1",
	"REDIS_AUTO_PORT":                   "0",
	"REDIS_RS_PORT":                     "6379",
	"REDIS_HEALTH_INTERVAL_SEC":         "10",
	"REDIS_CONF":                        "./redis.conf",
	"REDIS_SERVER_BIN":                  "",
	"WEB_RESEARCH_ENABLE_PII_FILTER":    "1",
	"WEB_RESEARCH_ENABLE_MODERATION":    "1",
	"WEB_RESEARCH_RERANK_PROVIDER":      "llama-server",
	"WEB_RESEARCH_RERANK_ENDPOINT":      "",
	"WEB_RESEARCH_DOMAIN_ALLOWLIST":     "",
	"WEB_RESEARCH_DOMAIN_DENYLIST":      "",
	"LATENT_REASONER_PORT":              "9105",
	"LATENT_REASONER_GRACEFUL_STOP_SEC": "10",
	"LATENT_STEERING_VECTOR":            "/models/cot_steering_vector.bin",
	"LLAMA_BATCH_SIZE":                  "2048",
	"LLAMA_CONTEXT_LEN":                 "8192",
	"LLAMA_CACHE_PROMPT":                "1",
	"LLAMA_KEEP_ALIVE":                  "-1",
	"LLAMA_N_PARALLEL":                  "4",
	"LLAMA_N_GPU_LAYERS":                "-1",
	"ENABLE_KV_CACHE":                   "1",
	"VLLM_GPU_MEMORY_UTILIZATION":       "0.85",
	"VLLM_MAX_MODEL_LEN":                "8192",
	"VLLM_TENSOR_PARALLEL":              "1",
	"PROMPT_PREPROCESSOR":               "1",
	"ENERGY_TELEMETRY_ENABLED":          "0",
	"ENERGY_TELEMETRY_INTERVAL":         "5s",
	"ENERGY_TELEMETRY_CACHE":            "5s",
	"ENERGY_TELEMETRY_HTTP_TIMEOUT":     "3s",
	"ENERGY_MODE":                       "eco",
	"ENERGY_ENDPOINT":                   "", // Set for your energy monitoring API (e.g. Home Assistant)
	"ENERGY_ENDPOINT_TOKEN":             "",
	"ENERGY_ENDPOINT_USERNAME":          "",
	"ENERGY_ENDPOINT_PASSWORD":          "",
	"ENERGY_SOLAR_KEY":                  "pv_w",
	"ENERGY_BATTERY_PERCENT_KEY":        "battery_soc",
	"ENERGY_BATTERY_AVAILABLE_KEY":      "battery_available_mwh",
	"ENERGY_PRICE_KEY":                  "price_eur_kwh",
	"ENG_ECO_THRESH":                    "20",
	"ENG_PERF_THRESH":                   "70",
	"ENG_ECO_PV":                        "30",
	"ENG_PERF_PV":                       "200",
	"ENG_PV_FORECAST_URL":               "",
	"ENG_TARIFF_URL":                    "",
	"ENG_TARIFF_CACHE_MIN":              "10",
	"ENG_ECO_PRICE":                     "",
	"ENG_PERF_PRICE":                    "",
	"WARP_MP4_ENABLED":                  "1",
	"WARP_IVF_ENABLED":                  "1",
	"WARP_CANDIDATE_MULTIPLIER":         "25",
	"WARP_CANDIDATE_INFLATE":            "16",
	"WARP_PCA_COMPONENTS":               "8",
	"WARP_Y_INDEX_MODE":                 "quantised",
	"WARP_Y_INDEX_NLIST":                "400",
	"WARP_Y_INDEX_NPROBE":               "400",
	"WARP_REFINEMENT_MODE":              "ycbr",
	"WARP_REFINE_ENABLED":               "1",
	"WARP_REFINE_THRESHOLD":             "0.7",
	"WARP_REFINEMENT_DIM":               "32",
	"WARP_REFINEMENT_MULT":              "2",
	"WARP_TAU_ADAPTIVE":                 "1",
	"WARP_TAU_ALPHA":                    "0.3",
	"WARP_ADAPT_TAU":                    "1",
	"RANKER_MODEL_NAME":                 "cross-encoder/ms-marco-MiniLM-L-6-v2",
	"CTX_TOP_K":                         "8",
	"FOCUS_MODE_SENTENCES":              "1",
	"FOCUS_MODE_MAX_SENTENCES":          "5",
	"RERANK_ENABLE":                     "1",
	"RERANK_PROVIDER":                   "rrf",
	"SUM_MAX_DOCS":                      "0",
	"SUM_CHAR_BUDGET":                   "400",
	"PYRAMID_CONTEXT":                   "0",
	"CONTEXT_SORT":                      "",
	"REASONING_HINT":                    "",
	"COT_MAX_TOKENS":                    "0",
	"PLANNER_COVERAGE_STOP":             "0.75",
	"SELF_VERIFY_SYNC_RETRY":            "0",
	"SELF_VERIFY_TOPK":                  "3",
	"SELF_VERIFY_MIN_RESULTS":           "1",
}

// envLoaded tracks whether LoadEnv has processed the .env file.
var envLoaded bool

// LoadEnv reads .env, applies defaults when values are missing and
// exports the variables. Existing environment settings take precedence.
// The function also persists CGO flags under config/env/.
func LoadEnv() error {
	// Honour NO_DOTENV in the same way as config.Load(): when set, skip reading
	// .env and .env.local entirely so tests and callsites using t.Setenv or
	// process-level overrides are not surprised by repo defaults.
	var base, overlay map[string]string
	if GetEnvDirect("NO_DOTENV") == "" {
		var err error
		base, err = godotenv.Read(".env")
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		overlay, err = godotenv.Read(".env.local")
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if base == nil {
		base = map[string]string{}
	}
	// merge base -> overlay
	vars := map[string]string{}
	for k, v := range base {
		vars[k] = v
	}
	for k, v := range overlay {
		vars[k] = v
	}

	// Prefer existing environment variables over .env/.env.local to respect
	// runtime overrides (e.g. dev-up assigning ephemeral Redis ports).
	for _, kv := range os.Environ() {
		parts := strings.SplitN(kv, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, val := parts[0], parts[1]
		if val == "" {
			continue
		}
		if _, ok := vars[key]; ok {
			vars[key] = val
			continue
		}
		if _, ok := defaults[key]; ok {
			vars[key] = val
		}
	}
	if smPath, ok := vars["SMALL_MODEL_PATH"]; ok && strings.Contains(smPath, "TinyLlama-1.1B-Chat-v1.0-GGUF") {
		if baseVal := base["SMALL_MODEL_PATH"]; baseVal != "" {
			vars["SMALL_MODEL_PATH"] = baseVal
		} else {
			delete(vars, "SMALL_MODEL_PATH")
		}
		logging.Logger.Sugar().Info("Detected legacy TinyLlama path; resetting SMALL_MODEL_PATH to current default")
	}
	if smRepo, ok := vars["SMALL_MODEL_REPO"]; ok && strings.Contains(strings.ToLower(smRepo), "tinyllama") {
		if baseVal := base["SMALL_MODEL_REPO"]; baseVal != "" {
			vars["SMALL_MODEL_REPO"] = baseVal
		} else {
			delete(vars, "SMALL_MODEL_REPO")
		}
	}
	// defaults
	for k, v := range defaults {
		if vars[k] == "" {
			vars[k] = v
		}
	}

	cleanEnvVals(vars)

	// validate and normalize
	if err := ValidateVars(vars); err != nil {
		return err
	}
	// export into process env so downstream tooling sees the resolved values
	for k, v := range vars {
		os.Setenv(k, v)
	}
	envLoaded = true
	return writeLocalEnv()
}

func cleanEnvVals(vars map[string]string) {
	if vars == nil {
		return
	}
	pathKeys := map[string]struct{}{
		"MODEL_CACHE":      {},
		"PHI3_PATH":        {},
		"MISTRAL_PATH":     {},
		"MICRO_PATH":       {},
		"SMALL_MODEL_PATH": {},
		"MICRO_MODEL_PATH": {},
		"BIG_MODEL_PATH":   {},
		"ONNX_MODEL_PATH":  {},
	}
	home := GetEnvDirect("HOME")
	for k, raw := range vars {
		val := strings.TrimSpace(raw)
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		val = os.ExpandEnv(val)
		if _, ok := pathKeys[k]; ok {
			if strings.HasPrefix(val, "/fluxibri-models") && home != "" {
				val = filepath.Join(home, strings.TrimPrefix(val, "/"))
			}
			if strings.HasPrefix(val, "~/") && home != "" {
				val = filepath.Join(home, strings.TrimPrefix(val, "~/"))
			}
		}
		vars[k] = val
	}
}

// LoadAll merges LoadEnv and Load so .env values and defaults are
// applied before Viper picks up the configuration. Use this helper
// instead of calling godotenv directly in new commands.
func LoadAll() error {
	if err := LoadEnv(); err != nil {
		return err
	}
	Load()
	EnsureWarpEnv()
	return nil
}

// validateVars ensures a few key settings are sane (KISS) and logs warnings.
// ValidateVars ensures a few key settings are sane (KISS) and logs warnings.
// It is exported so UIs and tools can validate edits before saving.
func ValidateVars(vars map[string]string) error {
	// normalize CTX_STORE
	if s := strings.ToLower(strings.TrimSpace(vars["CTX_STORE"])); s != "" {
		switch s {
		case "redissearch", "memvid", "warp", "redis", "qdrant":
			vars["CTX_STORE"] = s
		default:
			logging.Logger.Sugar().Warnf("unknown CTX_STORE=%s, falling back to warp", s)
			vars["CTX_STORE"] = "warp"
		}
	}
	// role sanity
	if r := strings.ToLower(strings.TrimSpace(vars["FLUXIBRI_ROLE"])); r != "" {
		switch r {
		case "single", "controller", "workers":
		default:
			logging.Logger.Sugar().Warnf("invalid FLUXIBRI_ROLE=%s, using single", r)
			vars["FLUXIBRI_ROLE"] = "single"
		}
	}
	// ports validation
	for _, k := range []string{"ORCHESTRATOR_GRPC_PORT", "RETRIEVER_PORT", "API_PORT", "LLAMA_SERVER_HOST_PORT", "REGISTRY_PORT", "REDIS_PORT"} {
		if p := strings.TrimSpace(vars[k]); p != "" {
			iv, err := strconv.Atoi(p)
			if err != nil || iv < 1 || iv > 65535 {
				return fmt.Errorf("invalid %s=%q (must be 1..65535)", k, p)
			}
		}
	}
	// booleans normalize to 0/1 strings
	for _, k := range []string{"EXPOSE_RETRIEVER", "FLUXIBRI_NONINTERACTIVE", "VERIFY_MODEL_HEADER", "ENABLE_PPROF", "GRPC_LOGGING"} {
		if v, ok := vars[k]; ok && v != "" {
			vv := strings.ToLower(strings.TrimSpace(v))
			switch vv {
			case "1", "true", "yes", "y", "on":
				vars[k] = "1"
			case "0", "false", "no", "n", "off":
				vars[k] = "0"
			default:
				logging.Logger.Sugar().Warnf("invalid boolean %s=%q, keeping as-is", k, v)
			}
		}
	}
	return nil
}

// CheckPrerequisites validates that llama.cpp libraries are present and
// that the Redis Stack container is ready. It delegates the heavy
// lifting to CheckLlamaEnv for the C libraries and then confirms the
// `redis-stack` container reports a healthy status.
func CheckPrerequisites(ctx context.Context) error {
	if needsLlamaArtifacts() {
		if err := CheckLlamaEnv(ctx); err != nil {
			return err
		}
	} else {
		logging.Logger.Sugar().Debugf("Skipping CheckLlamaEnv for backend %q", FluxibriBackend())
	}

	ff := viper.GetString("FFMPEG_PATH")
	if ff == "" {
		ff = "ffmpeg"
	}
	if _, err := exec.LookPath(ff); err != nil {
		return fmt.Errorf("ffmpeg not found: %w", err)
	}

	name := RedisContainerName()
	cmdCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := dockerCommand(cmdCtx, "inspect", "--format", "{{.State.Health.Status}}", name).Output()
	if err != nil {
		// try a direct ping to a locally running Redis instance
		pingCtx, cancelPing := context.WithTimeout(ctx, 3*time.Second)
		defer cancelPing()
		args := []string{"-h", RedisHost(), "-p", fmt.Sprint(RedisPort()), "PING"}
		if pw := RedisPassword(); pw != "" {
			args = append([]string{"-a", pw}, args...)
		}
		pong, pingErr := exec.CommandContext(pingCtx, "redis-cli", args...).CombinedOutput()
		if pingErr != nil || strings.TrimSpace(string(pong)) != "PONG" {
			return fmt.Errorf("%s container not running and ping to %s failed: %v - %s", name, RedisAddr(), pingErr, strings.TrimSpace(string(pong)))
		}
		return nil
	}
	status := strings.TrimSpace(string(out))
	if status != "healthy" {
		// If a local Redis is already reachable, accept it and avoid noisy
		// warnings about a not-yet-healthy container (developers often run a
		// system service instead of the container).
		if reachableRedis(ctx) {
			return nil
		}
		if err := waitForRedis(ctx, name, 60*time.Second, 2*time.Second); err != nil {
			detail, _ := dockerCommand(cmdCtx, "inspect", "--format", "{{json .State.Health}}", name).CombinedOutput()
			logs, _ := dockerCommand(cmdCtx, "logs", "--tail", "10", name).CombinedOutput()
			return fmt.Errorf("%s container unhealthy: %s\nhealth=%s\nlogs:\n%s", name, status, strings.TrimSpace(string(detail)), strings.TrimSpace(string(logs)))
		}
	}
	return nil
}

// reachableRedis returns true if a Redis server is reachable on the configured
// host:port. Prefers redis-cli when present, otherwise falls back to a simple
// TCP dial check so developers without redis-cli installed don't get noisy
// warnings during quickstart.
func reachableRedis(ctx context.Context) bool {
	host := RedisHost()
	port := fmt.Sprint(RedisPort())
	// Try redis-cli when available
	if _, err := exec.LookPath("redis-cli"); err == nil {
		pingCtx, cancelPing := context.WithTimeout(ctx, 3*time.Second)
		defer cancelPing()
		args := []string{"-h", host, "-p", port, "PING"}
		if pw := RedisPassword(); pw != "" {
			args = append([]string{"-a", pw}, args...)
		}
		if pong, pingErr := exec.CommandContext(pingCtx, "redis-cli", args...).CombinedOutput(); pingErr == nil && strings.TrimSpace(string(pong)) == "PONG" {
			return true
		}
	}
	// Fallback: plain TCP connect
	d := net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err == nil {
		_ = conn.Close()
		return true
	}
	// Try localhost fallbacks
	for _, h := range []string{"127.0.0.1", "localhost"} {
		conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(h, port))
		if err == nil {
			_ = conn.Close()
			return true
		}
	}
	return false
}

func waitForRedis(ctx context.Context, name string, timeout, interval time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out, err := dockerCommand(ctx, "inspect", "--format", "{{.State.Health.Status}}", name).Output()
		if err == nil && strings.TrimSpace(string(out)) == "healthy" {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
	return fmt.Errorf("timeout waiting for %s", name)
}

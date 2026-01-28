// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

//lint:file-ignore U1000 Experimental helpers and WIP commands not yet wired

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"

	// urlpkg "net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/mfahsold/fluxibri_core/cmd/fluxibri/commands"
	"github.com/mfahsold/fluxibri_core/cmd/fluxibri/commands/mcp"
	"github.com/mfahsold/fluxibri_core/pkg/buildtags"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/energy"

	// "github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/modelpull"
	"github.com/mfahsold/fluxibri_core/pkg/portutil"

	// "github.com/mfahsold/fluxibri_core/pkg/redisutil"
	"github.com/mfahsold/fluxibri_core/pkg/workspace"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"

	"github.com/spf13/viper"

	"golang.org/x/term"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	gnet "github.com/shirou/gopsutil/v3/net"
	"github.com/shirou/gopsutil/v3/process"

	// healthpb "google.golang.org/grpc/health/grpc_health_v1"

	// optional runtime flight recorder (Go 1.25)
	"github.com/mfahsold/fluxibri_core/pkg/flightrecorder"
)

var execCommand = exec.Command
var lookPath = exec.LookPath
var getEuid = os.Geteuid

const modulePath = "github.com/mfahsold/fluxibri_core"

const binaryMetaExt = ".meta.json"

var binaryEnvKeys = []string{
	"CGO_CFLAGS",
	"CGO_CXXFLAGS",
	"CGO_LDFLAGS",
	"CGO_LDFLAGS_ALLOW",
	"PKG_CONFIG_PATH",
	"GOAMD64",
	"GOARCH",
	"GOOS",
	"CGO_ENABLED",
	"CC",
	"CXX",
}

var (
	composeMissingHintOnce sync.Once
)

// rtFunc adapts a function to a http.RoundTripper.
type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func resolvePath(p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	expanded := os.ExpandEnv(p)
	if filepath.IsAbs(expanded) {
		return expanded
	}
	if abs, err := filepath.Abs(expanded); err == nil {
		return abs
	}
	return expanded
}

type proc struct {
	cmd     *exec.Cmd
	name    string
	pidFile string
	done    chan error
}

func pidDir() string {
	dir := filepath.Join("logs", "pids")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func pidFilePath(name string) string {
	if name == "" {
		return ""
	}
	filename := strings.ReplaceAll(name, string(os.PathSeparator), "_")
	return filepath.Join(pidDir(), fmt.Sprintf("%s.pid", filename))
}

func writePIDFile(name string, pid int) (string, error) {
	if name == "" || pid <= 0 {
		return "", fmt.Errorf("invalid pid file request")
	}
	path := pidFilePath(name)
	if err := os.WriteFile(path, []byte(strconv.Itoa(pid)), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func removePIDFile(path string) {
	if path == "" {
		return
	}
	_ = os.Remove(path)
}

func startProcess(cmd *exec.Cmd) (*proc, error) {
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if cmd.Stdin == nil {
		cmd.Stdin = os.Stdin
	}
	if len(cmd.Env) == 0 {
		cmd.Env = os.Environ()
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", cmd.Path, err)
	}
	p := &proc{cmd: cmd, name: filepath.Base(cmd.Path), done: make(chan error, 1)}
	go func() {
		err := cmd.Wait()
		removePIDFile(p.pidFile)
		p.done <- err
	}()
	return p, nil
}

// startProcessLogged starts cmd and tees stdout/stderr to on-disk service logs
// under logs/serv_<name>_YYYYMMDD-HHMMSS.log while printing to console.
func startProcessLogged(name string, cmd *exec.Cmd) (*proc, error) {
	_ = os.MkdirAll("logs", 0o755)
	ts := time.Now().Format("20060102-150405")
	path := filepath.Join("logs", fmt.Sprintf("serv_%s_%s.log", name, ts))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if cmd.Stdin == nil {
		cmd.Stdin = os.Stdin
	}
	if err != nil {
		logging.Logger.Sugar().Warnf("could not open op log %s: %v", path, err)
	}
	if f != nil {
		cmd.Stdout = io.MultiWriter(os.Stdout, f)
		cmd.Stderr = io.MultiWriter(os.Stderr, f)
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	if err := cmd.Start(); err != nil {
		if f != nil {
			_ = f.Close()
		}
		return nil, fmt.Errorf("start %s: %w", cmd.Path, err)
	}
	p := &proc{cmd: cmd, name: name, done: make(chan error, 1)}
	if pidFile, err := writePIDFile(name, cmd.Process.Pid); err != nil {
		logging.Logger.Sugar().Warnf("failed to write pid file for %s: %v", name, err)
	} else {
		p.pidFile = pidFile
	}
	go func() {
		err := cmd.Wait()
		if f != nil {
			_ = f.Close()
		}
		removePIDFile(p.pidFile)
		p.done <- err
	}()
	return p, nil
}

// resolveRetrieverAddrInteractive tries to find a reachable retriever address.
// It prefers RETRIEVER_ADDR when set. Otherwise it attempts to detect a host
// port published by docker compose for the retriever service. If the service
// is running without a published port and we're in an interactive TTY, it can
// offer to expose the port via a compose override and restart the service.
func resolveRetrieverAddrInteractive() string {
	if v := viper.GetString("RETRIEVER_ADDR"); v != "" {
		return v
	}
	// Try to detect a published host port from docker compose ps --format json
	if port, found := detectRetrieverPortFromCompose(); found && port > 0 {
		return fmt.Sprintf("localhost:%d", port)
	}
	// If compose has retriever but no port, optionally expose interactively
	if has, _ := composeHasService("retriever"); has && isTTY() {
		fmt.Fprintf(os.Stderr, "retriever not exposed on host. Expose port 9001 now? [Y/n] ")
		if askYes("") { // reuse askYes on same line
			if err := composeExposeRetriever("9001"); err == nil {
				return "localhost:9001"
			}
		}
	}
	// Fallback to default localhost:RETRIEVER_PORT
	return fmt.Sprintf("localhost:%d", config.RetrieverPortInt())
}

func isTTY() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// detectRetrieverPortFromCompose returns the published host port for
// retriever->9001 if available.
func detectComposePort(service string, internalPort int) (int, bool) {
	// Reuse the generic detector from the commands package to avoid duplicate parsing logic.
	port := commands.DetectComposePort(service, internalPort)
	return port, port > 0
}

func detectRetrieverPortFromCompose() (int, bool) {
	return detectComposePort("retriever", 9001)
}

// detectOrchestratorPortFromCompose returns the published host port for
// orchestrator->9000 if available.
func detectOrchestratorPortFromCompose() (int, bool) {
	return detectComposePort("orchestrator", 9000)
}

func composeMissingHint() {
	composeMissingHintOnce.Do(func() {
		fmt.Fprintln(os.Stderr, "docker compose is not available. Install Docker Compose or run ./scripts/quickstart.sh to manage the stack.")
	})
}

func isComposeUnavailable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, exec.ErrNotFound) {
		return true
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		msg := strings.ToLower(string(exitErr.Stderr))
		if strings.Contains(msg, "'compose' is not a docker command") || strings.Contains(msg, "unknown command \"compose\"") {
			return true
		}
	}
	return false
}

// composeHasService checks if a compose service exists (regardless of ports).
func composeHasService(name string) (bool, error) {
	ok, err := commands.ComposeServiceRunningWithError(name)
	if err != nil {
		if isComposeUnavailable(err) {
			composeMissingHint()
			return false, nil
		}
		return false, err
	}
	if ok {
		return true, nil
	}
	// Fallback to listing without filtering when not running (service may exist but be stopped)
	rows, err := commands.ComposePSListing()
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		if strings.TrimSpace(r.Service) == name {
			return true, nil
		}
	}
	return false, nil
}

// composeExposeRetriever writes an override file to publish retriever:9001 to host
// and applies it with docker compose up -d retriever.
func composeExposeRetriever(hostPort string) error {
	base := filepath.Join("deploy", "compose", "docker-compose.yml")
	override := filepath.Join("deploy", "compose", "docker-compose.override.yml")
	content := fmt.Sprintf("services:\n  retriever:\n    ports:\n      - \"%s:9001\"\n", hostPort)
	if err := os.WriteFile(override, []byte(content), 0o644); err != nil {
		return err
	}
	var stderr bytes.Buffer
	c := exec.Command("docker", "compose", "-f", base, "-f", override, "up", "-d", "retriever")
	c.Stdout = os.Stdout
	c.Stderr = io.MultiWriter(os.Stderr, &stderr)
	err := c.Run()
	if err != nil {
		// Remove the override so the next attempt does not inherit partial state.
		_ = os.Remove(override)
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("docker compose expose retriever: %w: %s", err, msg)
		}
		return fmt.Errorf("docker compose expose retriever: %w", err)
	}
	return nil
}

func killWithNetstat(port int) error {
	conns, err := gnet.Connections("tcp")
	if err != nil {
		return err
	}
	killed := false
	seen := make(map[int32]struct{})
	for _, c := range conns {
		if int(c.Laddr.Port) != port {
			continue
		}
		if c.Pid <= 0 {
			continue
		}
		if _, ok := seen[c.Pid]; ok {
			continue
		}
		seen[c.Pid] = struct{}{}
		p, err := process.NewProcess(c.Pid)
		if err != nil {
			continue
		}
		if runtime.GOOS == "windows" {
			err = p.Kill()
		} else {
			err = p.Terminate()
		}
		if err != nil {
			return err
		}
		killed = true
	}
	if !killed {
		return fmt.Errorf("no process found on port %d", port)
	}
	if err := ensureModelCache(); err != nil {
		return err
	}
	return nil
}

func freePort(port int) error {
	if portutil.IsFree(port) {
		return nil
	}
	if err := killWithNetstat(port); err == nil {
		for i := 0; i < 20; i++ {
			if portutil.IsFree(port) {
				return nil
			}
			time.Sleep(100 * time.Millisecond)
		}
		return errors.New("port still busy after kill attempt")
	}
	if _, err := exec.LookPath("fuser"); err == nil {
		c := execCommand("sudo", "fuser", "-k", fmt.Sprintf("%d/tcp", port))
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return err
		}
	} else if lp, err := exec.LookPath("lsof"); err == nil {
		cmd := fmt.Sprintf("%s -t -i:%d | xargs -r sudo kill -9", lp, port)
		c := execCommand("bash", "-c", cmd)
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return err
		}
	} else {
		return errors.New("neither gopsutil, fuser nor lsof found")
	}
	for i := 0; i < 20; i++ {
		if portutil.IsFree(port) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("port still busy after kill attempt")
}

func envBool(key string, def bool) bool {
	// Use config helper for robust bool parsing
	return config.GetBoolWithFallback(key, def)
}

func getIntEnv(key string, def int) int {
	// Use config helper for robust int parsing
	return config.GetIntWithFallback(key, def)
}

func getFloatEnv(key string, def float64) float64 {
	return config.GetFloatWithFallback(key, def)
}

// logBootBar prints a simple green boot progress bar to the console logs.
// Cosmetic aid to visualize dev-up progress.
func logBootBar(step string, idx, total int) {
	if total <= 0 {
		total = 1
	}
	if idx < 0 {
		idx = 0
	}
	if idx > total {
		idx = total
	}
	filled := idx * 20 / total
	if filled < 0 {
		filled = 0
	}
	if filled > 20 {
		filled = 20
	}
	bar := strings.Repeat("#", filled) + strings.Repeat("-", 20-filled)
	logging.Logger.Sugar().Infof("[dev-up] \x1b[32m[%s]\x1b[0m %s (%d/%d)", bar, step, idx, total)
}

func ensureModelCache() error {
	dir := config.ModelCacheDir()
	return os.MkdirAll(dir, 0o755)
}

func buildRedisArgs(bin, conf string, port int) ([]string, error) {
	args := []string{bin}
	if conf != "" {
		if _, err := os.Stat(conf); err != nil {
			return nil, fmt.Errorf("redis config '%s' not found", conf)
		}
		args = append(args, conf)
	}
	args = append(args, "--port", strconv.Itoa(port))
	// Only set --dir when no external config is provided. When using a
	// config file, the 'dir' there should be authoritative (we rewrite it
	// via ensureLocalRedisConf for bare‑metal runs).
	if conf == "" {
		dataDir := filepath.Join(".", "redis_data")
		args = append(args, "--dir", dataDir)
	}

	_ = bin // modules now baked into redis-stack image
	return args, nil
}

// ensureLocalRedisConf rewrites the provided Redis config so that the 'dir'
// points to the specified dataDir. This avoids using '/data' from the Docker
// config when running bare-metal. Returns the path to the rewritten config.
func ensureLocalRedisConf(conf, dataDir string) (string, error) {
	b, err := os.ReadFile(conf)
	if err != nil {
		return "", err
	}
	lines := strings.Split(string(b), "\n")
	out := make([]string, 0, len(lines))
	replaced := false
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "dir ") {
			out = append(out, "dir "+dataDir)
			replaced = true
			continue
		}
		out = append(out, ln)
	}
	if !replaced {
		out = append(out, "dir "+dataDir)
	}
	if err := os.MkdirAll("redis_data", 0o755); err != nil {
		return "", err
	}
	outPath := filepath.Join("redis_data", "redis_local.conf")
	if err := os.WriteFile(outPath, []byte(strings.Join(out, "\n")), 0o644); err != nil {
		return "", err
	}
	return outPath, nil
}

func buildDockerRedisArgs(port int) []string {
	name := config.RedisContainerName()
	args := []string{"docker", "run", "--name", name, "-d"}
	if runtime.GOARCH == "arm64" {
		args = append(args, "--platform", "linux/arm64")
	}
	args = append(args,
		"-p", fmt.Sprintf("%d:6379", port),
		"-v", "./deploy/configs/redis.conf:/redis.conf:ro",
		"-v", "redis_data:/data",
		"-e", "REDIS_PASSWORD",
		"--health-cmd=redis-cli ping",
		"--health-interval=10s",
		"--health-retries=10",
		"--health-start-period=30s",
		"redis/redis-stack-server:latest",
		"sh", "-c",
		"grep -v '^bind 127\\.0\\.0\\.1' /redis.conf | grep -v '^bind ::1' > /tmp/redis.conf && echo 'bind 0.0.0.0' >> /tmp/redis.conf && if [ -n \"$REDIS_PASSWORD\" ]; then echo \"requirepass $REDIS_PASSWORD\" >> /tmp/redis.conf; fi; redis-stack-server /tmp/redis.conf",
	)
	return args
}

func startRedisContainer(port int) (*proc, error) {
	name := config.RedisContainerName()
	_ = exec.Command("docker", "rm", "-f", name).Run()
	args := buildDockerRedisArgs(port)
	return startProcess(execCommand(args[0], args[1:]...))
}

func processAlive(cmd *exec.Cmd) bool {
	if cmd == nil || cmd.Process == nil {
		return false
	}
	return cmd.Process.Signal(syscall.Signal(0)) == nil
}

func shutdownGraceDuration() time.Duration {
	if v := strings.TrimSpace(viper.GetString("FLUXIBRI_SHUTDOWN_GRACE")); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			if d > 0 {
				return d
			}
		} else if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return 10 * time.Second
}

func shutdownForceDuration() time.Duration {
	if v := strings.TrimSpace(viper.GetString("FLUXIBRI_SHUTDOWN_FORCE")); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			if d > 0 {
				return d
			}
		} else if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return 5 * time.Second
}

func stopProcess(p *proc) {
	stopProcessWithTimeout(p, shutdownGraceDuration(), shutdownForceDuration())
}

func stopProcessWithTimeout(p *proc, termWait, killWait time.Duration) {
	if p == nil || !processAlive(p.cmd) {
		return
	}
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
		return
	case <-time.After(termWait):
	}

	// Last attempt before SIGKILL – let the process handle one more SIGTERM.
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
		return
	case <-time.After(killWait):
	}

	_ = p.cmd.Process.Signal(syscall.SIGKILL)
	<-p.done
}

func startGoProcess(subCmd string, extraEnv map[string]string, debug bool, args ...string) (*proc, error) {
	goBin := config.GoBinary()
	runArgs := []string{"run"}
	// Align go run tags with our build tag selection so warp_core (and others)
	// are enabled in fallback mode as well.
	tags := buildtags.Collect()
	if len(tags) > 0 {
		runArgs = append(runArgs, "-tags="+strings.Join(tags, ","))
	}
	runArgs = append(runArgs, subCmd)
	runArgs = append(runArgs, args...)
	cmd := execCommand(goBin, runArgs...)
	env := os.Environ()
	for k, v := range extraEnv {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	cmd.Env = env
	if root := config.RepoRoot(); root != "" {
		cmd.Dir = root
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if debug {
		fmt.Println("DBG PATH:", config.GetEnvDirect("PATH"))
		if lp, err := exec.LookPath(goBin); err != nil {
			fmt.Println("DBG LookPath go:", lp, err)
		} else {
			fmt.Println("DBG LookPath go:", lp)
		}
		fmt.Printf("DBG Cmd.Args: %q\n", cmd.Args)
	}
	return startProcess(cmd)
}

// buildOrRunBinary builds a sub-command into build/<name> and runs it. This
// avoids first-run compile stalls for long-lived services (retriever,
// orchestrator, worker). Falls back to `go run` when build fails to keep
// behavior compatible.
func buildOrRunBinary(subCmd string, extraEnv map[string]string, debug bool, args ...string) (*proc, error) {
	tags := buildtags.Collect()
	base := filepath.Base(subCmd)
	root := config.RepoRoot()
	outDir := filepath.Join(root, "build")
	_ = os.MkdirAll(outDir, 0o755)
	out := filepath.Join(outDir, base)
	binaryExists := false
	if fi, err := os.Stat(out); err == nil && !fi.IsDir() {
		binaryExists = true
	}

	// If on-the-fly builds are disabled, reuse existing binaries or return an error when missing.
	skipBuild := viper.GetString("NO_ON_THE_FLY_BUILD") == "1" || viper.GetString("DEVUP_SKIP_BUILD") == "1"
	if skipBuild {
		if binaryExists {
			if debug {
				fmt.Printf("DBG reuse existing binary (skip flag) %s\n", out)
			}
			return startPrebuiltBinary(base, out, extraEnv, args...)
		}
		return nil, fmt.Errorf("on-the-fly builds disabled; binary %s not found in %s. Run quickstart build or unset DEVUP_SKIP_BUILD to rebuild", subCmd, outDir)
	}

	forceRebuild := viper.GetString("DEVUP_FORCE_BUILD") == "1"
	if binaryExists && !forceRebuild {
		fresh, err := binaryFreshEnough(out, subCmd, tags, debug)
		if err != nil && debug {
			fmt.Printf("DBG binary freshness check failed for %s: %v\n", subCmd, err)
		}
		if err == nil && fresh {
			if debug {
				fmt.Printf("DBG reuse existing binary %s\n", out)
			}
			return startPrebuiltBinary(base, out, extraEnv, args...)
		}
	}

	// Build binary
	buildArgs := []string{"build", "-o", out}
	if len(tags) > 0 {
		buildArgs = append(buildArgs, "-tags="+strings.Join(tags, ","))
	}
	buildArgs = append(buildArgs, subCmd)
	goBin := config.GoBinary()
	bcmd := execCommand(goBin, buildArgs...)
	bcmd.Env = os.Environ()
	if root != "" {
		bcmd.Dir = root
	}
	if debug {
		// Surface build output to help diagnose CGO/linker issues
		bcmd.Stdout = os.Stdout
		bcmd.Stderr = os.Stderr
		fmt.Println("DBG build:", strings.Join(bcmd.Args, " "))
	}
	if err := bcmd.Run(); err != nil {
		// Fallback to go run on build error
		if debug {
			fmt.Println("DBG build failed, falling back to go run:", err)
		}
		return startGoProcess(subCmd, extraEnv, debug, args...)
	}
	if debug {
		fmt.Printf("DBG built binary %s\n", out)
	}
	if err := saveBinaryMetadata(out, tags); err != nil && debug {
		fmt.Printf("DBG failed writing build metadata for %s: %v\n", out, err)
	}
	return startPrebuiltBinary(base, out, extraEnv, args...)
}

func startPrebuiltBinary(name, path string, extraEnv map[string]string, args ...string) (*proc, error) {
	cmd := execCommand(path, args...)
	env := os.Environ()
	for k, v := range extraEnv {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	cmd.Env = env
	if root := config.RepoRoot(); root != "" {
		cmd.Dir = root
	}
	return startProcessLogged(name, cmd)
}

var errBinaryMetaMissing = errors.New("binary metadata missing")

type binaryMetadata struct {
	Tags      []string          `json:"tags"`
	Env       map[string]string `json:"env"`
	GoVersion string            `json:"go_version"`
}

type goListPackage struct {
	ImportPath      string
	Dir             string
	GoFiles         []string
	CgoFiles        []string
	CFiles          []string
	CXXFiles        []string
	MFiles          []string
	HFiles          []string
	FFiles          []string
	SFiles          []string
	SwigFiles       []string
	SwigCXXFiles    []string
	TestGoFiles     []string
	XTestGoFiles    []string
	EmbedFiles      []string
	XTestEmbedFiles []string
	OtherFiles      []string
	SysoFiles       []string
	Module          *struct{ Path string }
	Standard        bool
	DepOnly         bool
}

func binaryFreshEnough(outPath, pkg string, tags []string, debug bool) (bool, error) {
	binInfo, err := os.Stat(outPath)
	if err != nil {
		if debug {
			fmt.Printf("DBG binary %s missing: %v\n", outPath, err)
		}
		return false, nil
	}
	meta, err := loadBinaryMetadata(outPath)
	if err != nil {
		if errors.Is(err, errBinaryMetaMissing) {
			if debug {
				fmt.Printf("DBG binary metadata missing for %s\n", outPath)
			}
			return false, nil
		}
		return false, err
	}
	curTags := append([]string(nil), tags...)
	sort.Strings(curTags)
	if len(curTags) != len(meta.Tags) {
		if debug {
			fmt.Printf("DBG tag mismatch for %s (have %v want %v)\n", outPath, meta.Tags, curTags)
		}
		return false, nil
	}
	for i := range curTags {
		if curTags[i] != meta.Tags[i] {
			if debug {
				fmt.Printf("DBG tag mismatch for %s (have %v want %v)\n", outPath, meta.Tags, curTags)
			}
			return false, nil
		}
	}
	curEnv := captureBinaryEnv()
	for _, key := range binaryEnvKeys {
		if meta.Env[key] != curEnv[key] {
			if debug {
				fmt.Printf("DBG env mismatch %s=%q vs meta=%q\n", key, curEnv[key], meta.Env[key])
			}
			return false, nil
		}
	}
	if meta.GoVersion != runtime.Version() {
		if debug {
			fmt.Printf("DBG go version mismatch (%s vs %s)\n", meta.GoVersion, runtime.Version())
		}
		return false, nil
	}
	latest, err := latestSourceModTime(pkg, tags)
	if err != nil {
		return false, err
	}
	if extra := extraDependencyModTime(tags); extra.After(latest) {
		latest = extra
	}
	binMod := binInfo.ModTime()
	if binMod.Before(latest) {
		if debug {
			fmt.Printf("DBG binary %s older than sources (%s < %s)\n", outPath, binMod.Format(time.RFC3339Nano), latest.Format(time.RFC3339Nano))
		}
		return false, nil
	}
	return true, nil
}

func captureBinaryEnv() map[string]string {
	out := make(map[string]string, len(binaryEnvKeys))
	for _, key := range binaryEnvKeys {
		out[key] = os.Getenv(key)
	}
	return out
}

func saveBinaryMetadata(binaryPath string, tags []string) error {
	metaPath := binaryPath + binaryMetaExt
	meta := binaryMetadata{
		Tags:      append([]string(nil), tags...),
		Env:       captureBinaryEnv(),
		GoVersion: runtime.Version(),
	}
	sort.Strings(meta.Tags)
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(metaPath), filepath.Base(metaPath)+".")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), metaPath)
}

func loadBinaryMetadata(binaryPath string) (*binaryMetadata, error) {
	metaPath := binaryPath + binaryMetaExt
	data, err := os.ReadFile(metaPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errBinaryMetaMissing
		}
		return nil, err
	}
	var meta binaryMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	if meta.Env == nil {
		meta.Env = make(map[string]string)
	}
	for _, key := range binaryEnvKeys {
		if _, ok := meta.Env[key]; !ok {
			meta.Env[key] = ""
		}
	}
	sort.Strings(meta.Tags)
	return &meta, nil
}

func latestSourceModTime(pkg string, tags []string) (time.Time, error) {
	var latest time.Time
	seen := make(map[string]struct{})
	collect := func(includeDeps bool) error {
		args := []string{"list", "-json"}
		if includeDeps {
			args = append(args, "-deps")
		}
		if len(tags) > 0 {
			args = append(args, "-tags="+strings.Join(tags, ","))
		}
		args = append(args, pkg)
		cmd := execCommand("go", args...)
		cmd.Env = os.Environ()
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		dec := json.NewDecoder(stdout)
		for {
			var p goListPackage
			if err := dec.Decode(&p); err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				cmd.Wait()
				return err
			}
			if !shouldInspectPackage(&p) {
				continue
			}
			for _, path := range packageFileList(&p) {
				if _, ok := seen[path]; ok {
					continue
				}
				seen[path] = struct{}{}
				if fi, err := os.Stat(path); err == nil {
					if fi.ModTime().After(latest) {
						latest = fi.ModTime()
					}
				}
			}
		}
		return cmd.Wait()
	}
	if err := collect(false); err != nil {
		return time.Time{}, err
	}
	if err := collect(true); err != nil {
		return time.Time{}, err
	}
	return latest, nil
}

func shouldInspectPackage(p *goListPackage) bool {
	if p.Standard {
		return false
	}
	if p.Module == nil || p.Module.Path == "" {
		return strings.HasPrefix(p.ImportPath, modulePath) || strings.HasPrefix(p.ImportPath, "command-line-arguments")
	}
	if p.Module.Path == modulePath {
		return true
	}
	return strings.HasPrefix(p.Module.Path, modulePath+"/")
}

func packageFileList(p *goListPackage) []string {
	files := make([]string, 0, len(p.GoFiles)+len(p.CgoFiles)+len(p.CFiles)+len(p.CXXFiles)+len(p.MFiles)+len(p.HFiles)+len(p.FFiles)+len(p.SFiles)+len(p.SwigFiles)+len(p.SwigCXXFiles)+len(p.TestGoFiles)+len(p.XTestGoFiles)+len(p.OtherFiles)+len(p.EmbedFiles)+len(p.XTestEmbedFiles)+len(p.SysoFiles))
	appendFiles := func(list []string) {
		for _, f := range list {
			if f == "" || p.Dir == "" {
				continue
			}
			files = append(files, filepath.Join(p.Dir, f))
		}
	}
	appendFiles(p.GoFiles)
	appendFiles(p.CgoFiles)
	appendFiles(p.CFiles)
	appendFiles(p.CXXFiles)
	appendFiles(p.MFiles)
	appendFiles(p.HFiles)
	appendFiles(p.FFiles)
	appendFiles(p.SFiles)
	appendFiles(p.SwigFiles)
	appendFiles(p.SwigCXXFiles)
	appendFiles(p.TestGoFiles)
	appendFiles(p.XTestGoFiles)
	appendFiles(p.OtherFiles)
	appendFiles(p.EmbedFiles)
	appendFiles(p.XTestEmbedFiles)
	appendFiles(p.SysoFiles)
	return files
}

func extraDependencyModTime(tags []string) time.Time {
	var latest time.Time
	for _, path := range extraDependencyPaths(tags) {
		fi, err := os.Stat(path)
		if err != nil {
			continue
		}
		if fi.ModTime().After(latest) {
			latest = fi.ModTime()
		}
	}
	return latest
}

func extraDependencyPaths(tags []string) []string {
	var paths []string
	if containsTag(tags, "llama") {
		paths = append(paths, llamaStaticLibs()...)
		paths = append(paths, filepath.Join("config/env", "llama_env.sh"))
	}
	if containsTag(tags, "onnx") {
		paths = append(paths, filepath.Join("config/env", "onnx_env.sh"))
	}
	return paths
}

func containsTag(tags []string, target string) bool {
	for _, tag := range tags {
		if tag == target {
			return true
		}
	}
	return false
}

func llamaStaticLibs() []string {
	arch := runtime.GOARCH
	switch arch {
	case "x86_64":
		arch = "amd64"
	case "aarch64":
		arch = "arm64"
	}
	base := filepath.Join("third_party", "llama.cpp", "build", arch)
	return []string{
		filepath.Join(base, "libllama.a"),
		filepath.Join(base, "libggml.a"),
		filepath.Join(base, "libggml-base.a"),
		filepath.Join(base, "libggml-cpu.a"),
	}
}

func waitForPort(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func waitForRedis(cmd *exec.Cmd, host string, port int, timeout time.Duration) error {
	rdb := redis.NewClient(&redis.Options{
		Addr:        fmt.Sprintf("%s:%d", host, port),
		Password:    config.RedisPassword(),
		PoolSize:    config.RedisPoolSize(),
		PoolTimeout: config.RedisPoolTimeout(),
	})
	defer rdb.Close()
	deadline := time.Now().Add(timeout)
	for {
		if cmd != nil && !processAlive(cmd) {
			return errors.New("redis-server terminated unexpectedly")
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		err := rdb.Ping(ctx).Err()
		cancel()
		if err == nil {
			logging.Logger.Sugar().Info("[dev-up] Redis ready")
			_ = os.MkdirAll("redis_data", 0o755)
			return nil
		}
		if time.Now().After(deadline) {
			if cmd != nil && processAlive(cmd) {
				_ = cmd.Process.Kill()
			}
			return fmt.Errorf("redis not reachable on %s:%d", host, port)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func ternary(ok bool, a, b string) string {
	if ok {
		return a
	}
	return b
}

func applyEnergyMode(mode string) {
	profile := energy.ParseProfile(mode)
	if profile.Mode == energy.Unknown {
		profile = energy.ParseProfile("eco")
	}
	energy.SetCurrent(profile)
	persistLocalEnv(map[string]string{"ENERGY_MODE": profile.String()})
}

func persistLocalEnv(updates map[string]string) {
	if len(updates) == 0 {
		return
	}
	vars, err := godotenv.Read(".env.local")
	if err != nil {
		if os.IsNotExist(err) {
			vars = make(map[string]string, len(updates))
		} else {
			logging.Logger.Sugar().Warnf("env persist read failed: %v", err)
			return
		}
	}
	changed := false
	for k, v := range updates {
		if strings.TrimSpace(v) == "" {
			continue
		}
		if current, ok := vars[k]; ok && current == v {
			continue
		}
		vars[k] = v
		changed = true
	}
	if !changed {
		return
	}
	if err := godotenv.Write(vars, ".env.local"); err != nil {
		logging.Logger.Sugar().Warnf("env persist write failed: %v", err)
	}
}

// runQuickUp performs the legacy 'up' steps headlessly:
// strict check -> auto-install if needed -> start stack with pre-built images (docker).
// nonInteractive: if true, skip all interactive prompts.
func runQuickUp(upVerbose bool, nonInteractive bool, role, controller string, platforms string) error {
	platforms = normalizeStackPlatforms(platforms)
	if err := runCheck(true, upVerbose); err != nil {
		if ierr := runInstall(true, upVerbose); ierr != nil {
			return fmt.Errorf("install failed: %w (check: %v)", ierr, err)
		}
		if err2 := runCheck(true, upVerbose); err2 != nil {
			return err2
		}
	}
	// Doctor: bootstrap builder, submodules, registry (best-effort fixes)
	if upVerbose {
		fmt.Println("[up] Step 1: Running doctor with auto-fix …")
	}
	_ = runDoctor(true, upVerbose)
	if upVerbose {
		fmt.Println("[up] Step 2: Prerequisites OK (tools, env)")
	}
	if running, inspectErr := stackComposeContainersRunning(); inspectErr != nil {
		if upVerbose {
			fmt.Printf("[up] Warning: unable to inspect Docker containers: %v\n", inspectErr)
		} else {
			logging.Logger.Sugar().Warnf("docker ps failed: %v", inspectErr)
		}
	} else if running {
		if upVerbose {
			fmt.Println("[up] Detected running Fluxibri stack; stopping it first …")
		} else {
			logging.Logger.Sugar().Info("Stopping running Fluxibri stack before relaunch")
		}
		stdout := io.Discard
		if upVerbose {
			stdout = os.Stdout
		}
		if err := stopComposeStacks(stdout, os.Stderr); err != nil {
			return fmt.Errorf("failed to stop existing stack: %w", err)
		}
		if still, err := stackComposeContainersRunning(); err == nil && still {
			return errors.New("existing Fluxibri stack is still running; run 'fluxibri down' and retry")
		}
	}
	if !nonInteractive && viper.GetString("FLUXIBRI_NONINTERACTIVE") == "" {
		if !askYes("Start Docker stack now? [Y/n] ") {
			return nil
		}
	}
	if err := ensureStackImages(upVerbose, role, controller, platforms); err != nil {
		return err
	}
	if upVerbose {
		fmt.Printf("[up] Step 3: Starting stack with existing images (role=%s) …\n", role)
	}
	// Model ensure + compose is performed inside runInstallStack.
	if err := runInstallStack("docker", false, false, true, false, upVerbose, role, controller, platforms); err != nil {
		return err
	}
	if upVerbose {
		fmt.Println("[up] Step 4: Basic smoke tests (RAG seed + API)")
	}
	// Run post-start smoke tests handled inside runInstallStack as well.

	// Print success message with next steps
	printQuickUpSuccess(role)
	return nil
}

// printQuickUpSuccess displays a friendly success banner with stack status and next steps.
func printQuickUpSuccess(role string) {
	fmt.Println()
	fmt.Println("╔═══════════════════════════════════════════════════════════════╗")
	fmt.Println("║          ✅  Fluxibri Stack Started Successfully!  ✅          ║")
	fmt.Println("╚═══════════════════════════════════════════════════════════════╝")
	fmt.Println()

	// Show stack status
	fmt.Println("📦 Stack Status:")
	orchPort := config.OrchestratorPortInt()
	apiPort := viper.GetInt("API_PORT")
	if apiPort == 0 {
		apiPort = 8100
	}
	fmt.Printf("   • Orchestrator:  localhost:%d (gRPC)\n", orchPort)
	fmt.Printf("   • API Server:    localhost:%d (OpenAI-compatible)\n", apiPort)
	fmt.Printf("   • Role:          %s\n", role)
	fmt.Println()

	// Show next steps
	fmt.Println("🚀 Next Steps:")
	fmt.Println("   1. Ask a question:")
	fmt.Println("      ./fluxibri ask \"What is Fluxibri?\"")
	fmt.Println()
	fmt.Println("   2. Monitor services:")
	fmt.Println("      ./fluxibri up   (then select 'Monitor Services')")
	fmt.Println()
	fmt.Println("   3. View logs:")
	fmt.Println("      ./fluxibri up   (then select 'View Logs')")
	fmt.Println()
	fmt.Println("   4. Check status:")
	fmt.Println("      docker compose -f deploy/compose/docker-compose.yml ps")
	fmt.Println()
	fmt.Println("💡 Tip: Use './fluxibri down' to stop all services")
	fmt.Println()
}

// runAPIServer starts the OpenAI-compatible bridge and waits for termination.
func runAPIServer() error {
	p, err := startGoProcess("./cmd/api_server", nil, false)
	if err != nil {
		return err
	}
	port := config.GetStringWithFallback("API_PORT", "8100")
	if err := waitForPort("localhost:"+port, 10*time.Second); err != nil {
		stopProcess(p)
		return err
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	stopProcess(p)
	return nil
}

func askYes(prompt string) bool {
	fmt.Fprint(os.Stderr, prompt)
	r := bufio.NewReader(os.Stdin)
	ans, _ := r.ReadString('\n')
	ans = strings.ToLower(strings.TrimSpace(ans))
	return ans == "y" || ans == "yes"
}

// startAskHUD subscribes to status-announce:<clientID>, extracts the job_id,
// then subscribes to status:<job_id> and renders a compact HUD until ctx is
// canceled or the job completes. Returns a stop function that waits for exit.
type hudAnnounce struct {
	JobID string
	Node  string
	Queue string
}

type streamOutcome struct {
	text string
	err  error
}

func startAskHUD(ctx context.Context, clientID string) (func(), <-chan hudAnnounce) {
	metaCh := make(chan hudAnnounce, 1)
	if strings.TrimSpace(clientID) == "" {
		close(metaCh)
		return func() {}, metaCh
	}
	if err := config.LoadAll(); err != nil {
		close(metaCh)
		return func() {}, metaCh
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:        config.RedisAddr(),
		Password:    config.RedisPassword(),
		PoolSize:    config.RedisPoolSize(),
		PoolTimeout: config.RedisPoolTimeout(),
	})
	pingCtx, cancelPing := context.WithTimeout(ctx, 750*time.Millisecond)
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		cancelPing()
		fmt.Fprintf(os.Stderr, "[ask] HUD disabled — Redis %s unreachable (%v). Ensure REDIS_PORT in .env.local matches your running stack.\n", config.RedisAddr(), err)
		_ = rdb.Close()
		close(metaCh)
		return func() {}, metaCh
	}
	cancelPing()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer rdb.Close()
		defer close(metaCh)
		annCh := rdb.Subscribe(ctx, "status-announce:"+clientID)
		// wait for subscription
		if _, err := annCh.Receive(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "[ask] HUD subscription failed: %v\n", err)
			return
		}
		var jobID string
		var targetNode, targetQueue string
		for msg := range annCh.Channel() {
			payload := strings.TrimSpace(msg.Payload)
			if payload == "" {
				continue
			}
			var m map[string]any
			if json.Unmarshal([]byte(payload), &m) != nil {
				continue
			}
			if id, ok := m["job_id"].(string); ok && strings.TrimSpace(id) != "" {
				jobID = strings.TrimSpace(id)
			}
			if node, ok := m["node"].(string); ok {
				targetNode = strings.TrimSpace(node)
			}
			if q, ok := m["queue"].(string); ok {
				targetQueue = strings.TrimSpace(q)
			}
			if jobID != "" {
				break
			}
		}
		if jobID == "" || ctx.Err() != nil {
			return
		}
		select {
		case metaCh <- hudAnnounce{JobID: jobID, Node: targetNode, Queue: targetQueue}:
		default:
			return
		}
		notice := "[ask] job:" + jobID
		if targetNode != "" {
			notice += " node:" + targetNode
		}
		if targetQueue != "" {
			notice += " queue:" + targetQueue
		}
		fmt.Fprintln(os.Stderr, notice)
		hud := commands.NewStatusHUD(jobID, term.IsTerminal(int(os.Stdout.Fd())), os.Stderr)
		sub := rdb.Subscribe(ctx, "status:"+jobID)
		if _, err := sub.Receive(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "[ask] HUD stream subscription failed: %v\n", err)
			_ = sub.Close()
			return
		}
		ch := sub.Channel()
		for {
			select {
			case <-ctx.Done():
				_ = sub.Close()
				return
			case msg, ok := <-ch:
				if !ok {
					_ = sub.Close()
					return
				}
				ev, err := commands.DecodeStatusPayload(strings.TrimSpace(msg.Payload))
				if err != nil {
					continue
				}
				if !hud.HandleEvent(ev) {
					_ = sub.Close()
					return
				}
			}
		}
	}()
	return func() { <-done }, metaCh
}

func startTokenStream(ctx context.Context, metaCh <-chan hudAnnounce) <-chan streamOutcome {
	out := make(chan streamOutcome, 1)
	if metaCh == nil {
		close(out)
		return out
	}
	go func() {
		defer close(out)
		meta, ok := <-metaCh
		if !ok || strings.TrimSpace(meta.JobID) == "" {
			return
		}
		if err := config.LoadAll(); err != nil {
			out <- streamOutcome{err: err}
			return
		}
		rdb := redis.NewClient(&redis.Options{
			Addr:        config.RedisAddr(),
			Password:    config.RedisPassword(),
			PoolSize:    config.RedisPoolSize(),
			PoolTimeout: config.RedisPoolTimeout(),
		})
		defer rdb.Close()

		sub := rdb.Subscribe(ctx, "stream:"+meta.JobID)
		if _, err := sub.Receive(ctx); err != nil {
			out <- streamOutcome{err: err}
			_ = sub.Close()
			return
		}
		ch := sub.Channel()
		var builder strings.Builder
		for {
			select {
			case <-ctx.Done():
				_ = sub.Close()
				if ctx.Err() != context.Canceled {
					out <- streamOutcome{text: builder.String(), err: ctx.Err()}
				} else {
					out <- streamOutcome{text: builder.String(), err: context.Canceled}
				}
				return
			case msg, ok := <-ch:
				if !ok {
					out <- streamOutcome{text: builder.String()}
					return
				}
				payload := msg.Payload
				if payload == "" {
					continue
				}
				builder.WriteString(payload)
				fmt.Print(payload)
			}
		}
	}()
	return out
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	if _, err := os.Stat(p); err == nil {
		return true
	}
	return false
}

var errNoComposeVariants = errors.New("no compose variants available")

type composeDownVariant struct {
	envFile  string
	files    []string
	profiles []string
}

func composeDownVariants() []composeDownVariant {
	base := filepath.Join("deploy", "compose")
	envFile := filepath.Join(base, ".env.runtime")
	simple := filepath.Join(base, "simple-compose.yml")
	override := filepath.Join(base, "docker-compose.override.yml")
	defaultFile := filepath.Join(base, "docker-compose.yml")
	variants := make([]composeDownVariant, 0, 2)
	if fileExists(simple) {
		files := []string{simple}
		if fileExists(override) {
			files = append(files, override)
		}
		variants = append(variants, composeDownVariant{
			envFile:  envFile,
			files:    files,
			profiles: []string{"monitoring", "logging", "single", "controller", "workers"},
		})
	}
	if fileExists(defaultFile) {
		defVariant := composeDownVariant{files: []string{defaultFile}}
		if fileExists(envFile) {
			defVariant.envFile = envFile
		}
		variants = append(variants, defVariant)
	}
	return variants
}

func stackComposeContainersRunning() (bool, error) {
	cmd := execCommand("docker", "ps", "--filter", "name=compose-", "--format", "{{.ID}}")
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return false, err
	}
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.TrimSpace(line) != "" {
			return true, nil
		}
	}
	return false, nil
}

func stopComposeStacks(stdout, stderr io.Writer) error {
	variants := composeDownVariants()
	if len(variants) == 0 {
		return errNoComposeVariants
	}
	var errs []error
	var ran bool
	for _, variant := range variants {
		if len(variant.files) == 0 {
			continue
		}
		args := []string{"compose"}
		if variant.envFile != "" {
			args = append(args, "--env-file", variant.envFile)
		}
		for _, f := range variant.files {
			args = append(args, "-f", f)
		}
		for _, p := range variant.profiles {
			args = append(args, "--profile", p)
		}
		args = append(args, "down", "--remove-orphans", "--timeout", "45")
		ran = true
		cmd := execCommand("docker", args...)
		if stdout != nil {
			cmd.Stdout = stdout
		} else {
			cmd.Stdout = io.Discard
		}
		if stderr != nil {
			cmd.Stderr = stderr
		} else {
			cmd.Stderr = io.Discard
		}
		if err := cmd.Run(); err != nil {
			errs = append(errs, err)
		}
	}
	if !ran {
		return errNoComposeVariants
	}
	return errors.Join(errs...)
}

func ensureStackImages(upVerbose bool, role, controller, platforms string) error {
	platforms = normalizeStackPlatforms(platforms)
	githash := strings.TrimSpace(string(mustCmdOutput(exec.Command("git", "rev-parse", "--short", "HEAD"))))
	if githash == "" {
		githash = "latest"
	}

	// CRITICAL: Always derive TAG from git commit for reproducibility
	// Per AGENTS.md: TAG should never be hardcoded in .env files
	// Only respect explicit TAG override from environment (CI/CD use case)
	currentTag := strings.TrimSpace(os.Getenv("TAG"))
	tag := githash
	if currentTag != "" && currentTag != "latest" && currentTag != "auto" {
		// Explicit TAG override (e.g., TAG=v1.2.3 for releases)
		tag = currentTag
		if upVerbose {
			fmt.Printf("[up] Using explicit TAG override: %s (git hash: %s)\n", tag, githash)
		}
	} else {
		// Standard workflow: derive from git
		tag = githash
		_ = os.Setenv("TAG", githash)
	}

	registry := activeRegistry()
	missing := missingStackImages(registry, tag)
	if len(missing) == 0 {
		return nil
	}
	if upVerbose {
		fmt.Printf("[up] Missing Docker images for tag %s (%s). Building stack images first …\n", tag, strings.Join(missing, ", "))
	} else {
		logging.Logger.Sugar().Warnf("Building missing stack images for tag %s (%s)", tag, strings.Join(missing, ", "))
	}
	if err := runInstallStack("docker", true, false, false, false, upVerbose, role, controller, platforms); err != nil {
		return err
	}
	return nil
}

func mustCmdOutput(cmd *exec.Cmd) []byte {
	out, err := cmd.Output()
	if err != nil {
		return []byte{}
	}
	return out
}

func activeRegistry() string {
	reg := strings.TrimSpace(viper.GetString("REGISTRY"))
	reg = strings.TrimSuffix(reg, "/")
	if reg != "" {
		return reg
	}
	host := config.GetStringWithFallback("REGISTRY_HOST", "localhost")
	port := config.GetStringWithFallback("REGISTRY_PORT", "5000")
	return net.JoinHostPort(host, port)
}

func stackImagePresent(image string) bool {
	// Use 'docker inspect' instead of 'manifest inspect' for local registry images
	cmd := exec.Command("docker", "inspect", image)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	err := cmd.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "  ✗ Image not found: %s\n", image)
		return false
	}
	logging.Logger.Sugar().Infof("Image present: %s", image)
	return true
}

func missingStackImages(registry, tag string) []string {
	images := []string{
		"fluxibri-base",
		"fluxibri-orchestrator",
		"fluxibri-worker_small",
		"fluxibri-worker_micro",
		"fluxibri-worker_big",
		"fluxibri-context_builder",
		"fluxibri-energy_manager",
		"fluxibri-api_server",
		"fluxibri-retriever",
		"fluxibri-latentreasoner",
	}
	fmt.Fprintf(os.Stderr, "Checking stack images for tag %s in registry %s:\n", tag, registry)
	missing := []string{}
	for _, name := range images {
		image := fmt.Sprintf("%s/%s:%s", registry, name, tag)
		if !stackImagePresent(image) {
			missing = append(missing, name)
		}
	}
	return missing
}

func downloadGoModules() error {
	goBin, err := exec.LookPath(config.GoBinary())
	if err != nil {
		return fmt.Errorf("%s not found in PATH: %w", config.GoBinary(), err)
	}
	cmd := execCommand(goBin, "mod", "download")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func runInstall(autoYes, verbose bool) (err error) {
	start := time.Now()
	logger, logErr := workspace.NewOperationLoggerWithTime("cli", "install", start)
	if logErr != nil {
		fmt.Fprintf(os.Stderr, "⚠️  install log disabled: %v\n", logErr)
	}
	logger.WriteHeader("fluxibri install", versionString())
	logger.LogJSON(map[string]any{
		"type":     "cli_install_start",
		"ts":       logger.StartedAt().Format(time.RFC3339Nano),
		"auto_yes": autoYes,
		"verbose":  verbose,
		"version":  versionString(),
	})
	if path := logger.Path(); path != "" {
		logger.Errorf("Log file: %s\n", path)
	}
	defer func() {
		logger.LogJSON(map[string]any{
			"type":  "cli_install_exit",
			"ts":    time.Now().Format(time.RFC3339Nano),
			"ok":    err == nil,
			"error": errorString(err),
		})
		_ = logger.Close()
	}()

	// keep sudo credentials alive so later steps run without extra prompts
	if getEuid() != 0 {
		if _, err := lookPath("sudo"); err == nil {
			cmd := execCommand("sudo", "-v")
			cmd.Stdout = logger.Stdout()
			cmd.Stderr = logger.Stderr()
			_ = cmd.Run()
		}
	}

	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("brew"); err != nil {
			return fmt.Errorf("homebrew not found; install it from https://brew.sh first")
		}
		pkgs := []string{"git", "git-lfs", "go", "cmake", "pkg-config", "redis", "curl", "pre-commit", "ffmpeg", "qrencode", "zbar"}
		brewArgs := []string{}
		if verbose {
			brewArgs = append(brewArgs, "-v")
		}
		if autoYes || askYes("Install required packages using brew? [y/N] ") {
			c := execCommand("brew", append([]string{"update"}, brewArgs...)...)
			c.Stdout = logger.Stdout()
			c.Stderr = logger.Stderr()
			if err := c.Run(); err != nil {
				return fmt.Errorf("brew update failed: %w", err)
			}
			c = execCommand("brew", append([]string{"install"}, append(brewArgs, pkgs...)...)...)
			c.Stdout = logger.Stdout()
			c.Stderr = logger.Stderr()
			if err := c.Run(); err != nil {
				return fmt.Errorf("brew install failed: %w", err)
			}
		} else {
			return errors.New("installation aborted")
		}
	} else {
		aptBin := "apt-get"
		if _, err := exec.LookPath(aptBin); err != nil {
			return fmt.Errorf("apt-get not found: %w", err)
		}
		sudoPath := "sudo"
		if getEuid() != 0 {
			if _, err := lookPath("sudo"); err != nil {
				return fmt.Errorf("sudo not found – run as root or install sudo")
			}
		}
		aptCmd := func(args ...string) *exec.Cmd {
			if getEuid() != 0 {
				return execCommand(sudoPath, append([]string{aptBin}, args...)...)
			}
			return execCommand(aptBin, args...)
		}
		pkgs := []string{"docker.io"}
		buildxPkg := "docker-buildx-plugin"
		if err := exec.Command("apt-cache", "show", buildxPkg).Run(); err != nil {
			if err := exec.Command("apt-cache", "show", "docker-buildx").Run(); err == nil {
				buildxPkg = "docker-buildx"
			} else {
				buildxPkg = ""
			}
		}
		if buildxPkg != "" {
			pkgs = append(pkgs, buildxPkg)
		}
		pkgs = append(pkgs,
			"build-essential", "cmake", "libcurl4-openssl-dev", "pkg-config", "golang-go", "git", "git-lfs", "curl", "gh", "gnupg", "redis-stack-server", "netcat-openbsd", "file", "gcc-aarch64-linux-gnu", "python3-pip", "pre-commit", "ffmpeg", "binutils",
			// WebRTC ingest (pion+gopus) runtime/build deps
			"libopus0", "libopus-dev",
			// Memvid / Warp-Core prerequisites
			"libqrencode-dev", "libzbar-dev",
		)
		if err := exec.Command("apt-cache", "show", "docker-compose-plugin").Run(); err == nil {
			pkgs = append(pkgs, "docker-compose-plugin")
		} else if err := exec.Command("apt-cache", "show", "docker-compose-v2").Run(); err == nil {
			pkgs = append(pkgs, "docker-compose-v2")
		}
		updateArgs := []string{"update"}
		installArgs := []string{"install", "-y"}
		if verbose {
			updateArgs = append(updateArgs, "-o", "Debug::pkgProblemResolver=yes")
			installArgs = append(installArgs, "-o", "Debug::pkgProblemResolver=yes")
		}
		var c *exec.Cmd
		if autoYes || askYes("Install required packages using apt? [y/N] ") {

			if err := exec.Command("apt-cache", "show", "redis-stack-server").Run(); err != nil {
				codename := ""
				if out, err := exec.Command("lsb_release", "-cs").Output(); err == nil {
					codename = strings.TrimSpace(string(out))
				}
				if codename == "" {
					codename = "jammy"
				}
				supported := map[string]struct{}{
					"bookworm": {},
					"bullseye": {},
					"buster":   {},
					"focal":    {},
					"jammy":    {},
					"noble":    {},
				}
				if _, ok := supported[codename]; !ok {
					logger.Printf("⚠️  Redis packages not published for '%s'; using 'jammy' repository\n", codename)
					codename = "jammy"
				} else if codename == "noble" {
					logger.Println("⚠️  Redis packages for 'noble' not yet available; using 'jammy' repository")
					codename = "jammy"
				}
				logger.Printf("▶ Adding packages.redis.io repository for Redis (%s)\n", codename)
				keyring := "/usr/share/keyrings/redis-archive-keyring.gpg"
				if _, err := os.Stat(keyring); os.IsNotExist(err) {
					c = exec.Command("bash", "-c", fmt.Sprintf("curl -fsSL https://packages.redis.io/gpg | sudo gpg --dearmor -o %s", keyring))
					c.Stdout = logger.Stdout()
					c.Stderr = logger.Stderr()
					if err := c.Run(); err != nil {
						return err
					}
				}
				listFile := "/etc/apt/sources.list.d/redis.list"
				if _, err := os.Stat(listFile); os.IsNotExist(err) {
					echoLine := fmt.Sprintf("deb [signed-by=%s] https://packages.redis.io/deb %s main", keyring, codename)
					c = exec.Command("sudo", "tee", listFile)
					c.Stdin = strings.NewReader(echoLine)
					c.Stdout = logger.Stdout()
					c.Stderr = logger.Stderr()
					if err := c.Run(); err != nil {
						return err
					}
				}
				c = aptCmd("update", "-y")
				c.Stdout = logger.Stdout()
				c.Stderr = logger.Stderr()
				if err := c.Run(); err != nil {
					return fmt.Errorf("apt update failed: %w", err)
				}
			}
			c = aptCmd(updateArgs...)
			c.Stdout = logger.Stdout()
			c.Stderr = logger.Stderr()
			if err := c.Run(); err != nil {
				return fmt.Errorf("apt update failed: %w", err)
			}
			check := execCommand("apt-cache", "show", "redis-stack-server")
			if err := check.Run(); err != nil {
				logger.Println("⚠️  redis-stack-server package not available from apt repository")
				if err := exec.Command("apt-cache", "show", "redis-server").Run(); err != nil {
					return fmt.Errorf("redis-stack-server package missing and redis-server fallback unavailable: %w", err)
				}
				logger.Println("ℹ️  Falling back to redis-server")
				for i, pkg := range pkgs {
					if pkg == "redis-stack-server" {
						pkgs[i] = "redis-server"
					}
				}
				if err := exec.Command("dpkg", "-s", "redis-server").Run(); err == nil {
					logger.Println("ℹ️  redis-server already installed")
				}
			}
			args := append(installArgs, pkgs...)
			c = aptCmd(args...)
			c.Stdout = logger.Stdout()
			c.Stderr = logger.Stderr()
			c.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
			if err := c.Run(); err != nil {
				return fmt.Errorf("apt install failed: %w", err)
			}
			if _, err := lookPath("docker"); err == nil {
				user := config.GetEnvDirect("SUDO_USER")
				if user == "" {
					user = config.GetEnvDirect("USER")
				}
				groupOut, err := exec.Command("id", "-nG", user).Output()
				if err == nil && !strings.Contains(string(groupOut), "docker") {
					logger.Printf("▶ Adding %s to docker group\n", user)
					_ = exec.Command("sudo", "usermod", "-aG", "docker", user).Run()
					logger.Println("ℹ️  Please log out and back in for group changes to take effect")
					infoCmd := exec.Command("docker", "info")
					if out, err := infoCmd.CombinedOutput(); err != nil && bytes.Contains(out, []byte("permission denied")) {
						logger.Println("ℹ️  Docker still denies access. Run `newgrp docker` or re-login.")
						if _, err := exec.LookPath("newgrp"); err == nil {
							_ = exec.Command("newgrp", "docker", "-c", "docker info >/dev/null").Run()
						}
					}
				}
				if runtime.GOOS == "linux" {
					if _, err := lookPath("systemctl"); err == nil {
						if err := exec.Command("sudo", "systemctl", "is-active", "--quiet", "docker").Run(); err != nil {
							logger.Println("▶ Starting Docker")
							_ = exec.Command("sudo", "systemctl", "start", "docker").Run()
						}
					} else {
						logger.Println("⚠️  systemctl not found; ensure Docker is running")
					}
				} else {
					logger.Printf("ℹ️  Please start Docker manually - systemctl not available on %s\n", runtime.GOOS)
				}
			}
		} else {
			return errors.New("installation aborted")
		}
	}
	reqGo := requiredGoVersion()
	goBin, err := lookPath("go")
	needInstall := true
	if err == nil {
		out, err := execCommand(goBin, "version").Output()
		if err == nil {
			fields := strings.Fields(string(out))
			if len(fields) >= 3 {
				v := strings.TrimPrefix(fields[2], "go")
				if versionCmp(v, reqGo) >= 0 {
					needInstall = false
				}
			}
		}
	}
	if needInstall {
		tar := viper.GetString("GO_TAR")
		if tar == "" {
			tar = fmt.Sprintf("go%s.%s-%s.tar.gz", reqGo, runtime.GOOS, runtime.GOARCH)
		}
		sc := execCommand("bash", "scripts/install_go_local.sh", tar)
		sc.Stdout = logger.Stdout()
		sc.Stderr = logger.Stderr()
		if err := sc.Run(); err != nil {
			return err
		}
	}
	return nil
}

func RunE() error {
	var debug bool
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	skipEnv := map[string]bool{
		"env-info":   true,
		"completion": true,
		"logs":       true,
		"help":       true,
		"--help":     true,
		"-h":         true,
	}

	if cmd != "" && !skipEnv[cmd] {
		if err := config.LoadAll(); err != nil {
			return err
		}
		config.ApplyCGOEnv()
	}

	level := config.GetStringWithFallback("LOG_LEVEL", "info")
	file := config.GetStringWithFallback("LOG_FILE", "")
	fmt.Fprintf(os.Stderr, "DEBUG: LOG_FILE='%s'\n", file) // Temporary debug
	if file != "" {
		if dir := filepath.Dir(file); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf("create log directory %s: %w", dir, err)
			}
		}
	}
	format := config.GetStringWithFallback("LOG_FORMAT", logging.DefaultFormat())
	if err := logging.InitWithFileFormat(level, file, format); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Logger.Sync()

	// Enable runtime flight recorder when requested (Go 1.25+ build tag)
	flightrecorder.Start()
	// Cobra CLI-Setup
	var rootCmd = &cobra.Command{Use: "fluxibri", Short: "Fluxibri CLI utilities"}
	rootCmd.CompletionOptions.DisableDefaultCmd = true
	var quiet bool
	rootCmd.PersistentFlags().BoolVarP(&quiet, "quiet", "q", false, "suppress progress output")
	// Global --version flag for UX parity with other CLIs
	var versionFlag bool
	rootCmd.PersistentFlags().BoolVarP(&versionFlag, "version", "V", false, "print CLI version and exit")
	rootCmd.PersistentPreRun = func(cmd *cobra.Command, args []string) {
		commands.SetQuiet(quiet)
	}
	rootCmd.RunE = func(cmd *cobra.Command, args []string) error {
		if versionFlag {
			sha := "dev"
			if out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
				if s := strings.TrimSpace(string(out)); s != "" {
					sha = s
				}
			}
			fmt.Printf("fluxibri %s\n", sha)
			return nil
		}
		return cmd.Help()
	}

	completionCmd := &cobra.Command{Use: "completion", Short: "Generate shell completion scripts"}
	completionCmd.AddCommand(&cobra.Command{
		Use:   "bash",
		Short: "Generate bash completion",
		RunE: func(cmd *cobra.Command, args []string) error {
			return rootCmd.GenBashCompletion(os.Stdout)
		},
	})
	completionCmd.AddCommand(&cobra.Command{
		Use:   "zsh",
		Short: "Generate zsh completion",
		RunE: func(cmd *cobra.Command, args []string) error {
			return rootCmd.GenZshCompletion(os.Stdout)
		},
	})
	completionCmd.AddCommand(&cobra.Command{
		Use:   "fish",
		Short: "Generate fish completion",
		RunE: func(cmd *cobra.Command, args []string) error {
			return rootCmd.GenFishCompletion(os.Stdout, true)
		},
	})
	completionCmd.AddCommand(&cobra.Command{
		Use:   "powershell",
		Short: "Generate PowerShell completion",
		RunE: func(cmd *cobra.Command, args []string) error {
			return rootCmd.GenPowerShellCompletionWithDesc(os.Stdout)
		},
	})

	// env inspector: shows context/warp flags and effective defaults
	envShowCmd := &cobra.Command{Use: "show", Short: "Show context/warp env and effective defaults",
		RunE: func(cmd *cobra.Command, args []string) error {
			// Effective addresses and paths
			docDir := config.CTXDocDir()
			persist := config.CTXPersistPath()
			warpMeta := config.WarpMetadataPath()
			fmt.Println("Context")
			fmt.Printf("  CTX_STORE = %s\n", viper.GetString("CTX_STORE"))
			fmt.Printf("  CTX_DOC_DIR = %s\n", docDir)
			fmt.Printf("  CTX_PERSIST_PATH = %s\n", persist)
			fmt.Printf("  WARP_PATH = %s\n", warpMeta)
			fmt.Println()

			// Warp flags
			refine := envBool("WARP_REFINE", false) || envBool("WARP_REFINE_ENABLED", false)
			useTree := envBool("WARP_USE_TREE", !refine) || envBool("WARP_TREE_ENABLED", !refine) || envBool("WARP_USE_SUMMARIES", !refine)
			inflate := getIntEnv("WARP_REFINE_INFLATE", 3)
			margin := getFloatEnv("WARP_REFINE_MARGIN", 0.12)
			threshold := getFloatEnv("WARP_REFINE_THRESHOLD", 0)
			adaptTau := envBool("WARP_ADAPT_TAU", false)
			profile := energy.Current()
			energyMode := profile.String()
			if threshold == 0 && adaptTau {
				switch profile.Mode {
				case energy.Performance:
					threshold = 0.08
				case energy.Eco:
					threshold = 0.18
				default:
					threshold = 0.12
				}
			}
			fmt.Println("Warp")
			fmt.Printf("  refine_enabled = %v\n", refine)
			fmt.Printf("  use_tree = %v\n", useTree)
			fmt.Printf("  refine_inflate = %d\n", inflate)
			fmt.Printf("  refine_margin = %.3f\n", margin)
			fmt.Printf("  refine_threshold_tau = %.3f\n", threshold)
			fmt.Printf("  energy_mode = %s\n", energyMode)
			fmt.Println()

			// Fallback and cache
			fallback := envBool("WARP_FALLBACK_REDIS", false)
			maxLatency := getIntEnv("WARP_MAX_LATENCY_MS", 0)
			minResults := getIntEnv("WARP_MIN_RESULTS", 0)
			topK := getIntEnv("FLUXIBRI_RETRIEVER_TOPK", 5)
			cacheRedis := envBool("CTX_CACHE_REDIS", false)
			cacheTTL := strings.TrimSpace(viper.GetString("CTX_CACHE_TTL"))
			cacheWarm := envBool("CTX_CACHE_WARM", false)
			fmt.Println("Retriever & Cache")
			fmt.Printf("  default_top_k = %d\n", topK)
			fmt.Printf("  warp_fallback_redis = %v (max_latency_ms=%d, min_results=%d)\n", fallback, maxLatency, minResults)
			fmt.Printf("  ctx_cache_redis = %v (ttl=%s warm=%v)\n", cacheRedis, cacheTTL, cacheWarm)
			return nil
		}}
	// will be attached to the existing env helpers group below
	rootCmd.AddCommand(completionCmd)

	// NOTE: newToolsCmd (web-research) moved to external Docker services (Firecrawl, SearxNG)

	// Flight recorder utilities (Go 1.25+). Gated by ENABLE_FLIGHT_RECORDER.
	flightCmd := &cobra.Command{Use: "flight", Short: "Runtime flight recorder tools (Go 1.25+)"}
	flightDump := &cobra.Command{Use: "dump", Short: "Write flight recorder trace to file",
		RunE: func(cmd *cobra.Command, args []string) error {
			out, _ := cmd.Flags().GetString("out")
			if out == "" || out == "-" {
				flightrecorder.Dump(os.Stdout)
				return nil
			}
			f, err := os.Create(out)
			if err != nil {
				return err
			}
			defer f.Close()
			flightrecorder.Dump(f)
			fmt.Fprintln(os.Stderr, "wrote:", out)
			return nil
		},
	}
	flightDump.Flags().String("out", "trace.out", "output file (use '-' for stdout)")
	flightCmd.AddCommand(flightDump)
	rootCmd.AddCommand(flightCmd)

	// TLS Doctor — inspects env, files and effective arguments; optional runtime check
	tlsCmd := &cobra.Command{Use: "tls", Short: "TLS helpers"}
	var tlsJSON bool
	var tlsCheck bool
	var tlsAddr string
	var tlsServerName string
	var tlsDoctorCmd = &cobra.Command{Use: "doctor", Short: "Inspect TLS configuration and connectivity",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil {
				return err
			}
			// Gather orchestrator settings
			ocert := strings.TrimSpace(viper.GetString("GRPC_CERT_FILE"))
			okey := strings.TrimSpace(viper.GetString("GRPC_KEY_FILE"))
			oclientCA := strings.TrimSpace(viper.GetString("GRPC_CLIENT_CA"))
			// Worker expected settings
			winsecure := strings.TrimSpace(viper.GetString("WORKER_INSECURE")) == "1"
			wca := strings.TrimSpace(viper.GetString("GRPC_CA_FILE"))
			if wca == "" {
				wca = strings.TrimSpace(viper.GetString("CA_CERT"))
			}
			wcert := strings.TrimSpace(viper.GetString("TLS_CERT"))
			wkey := strings.TrimSpace(viper.GetString("TLS_KEY"))
			if wcert == "" && wkey == "" {
				// fall back to GRPC_* pair when users reuse same cert for client auth
				wcert = ocert
				wkey = okey
			}

			abs := func(p string) string {
				if p == "" {
					return ""
				}
				if a, err := filepath.Abs(os.ExpandEnv(p)); err == nil {
					return a
				}
				return os.ExpandEnv(p)
			}
			type fcheck struct {
				Path   string `json:"path"`
				Exists bool   `json:"exists"`
			}
			checkFile := func(p string) fcheck {
				if p == "" {
					return fcheck{Path: "", Exists: false}
				}
				pp := abs(p)
				_, err := os.Stat(pp)
				return fcheck{Path: pp, Exists: err == nil}
			}

			// Effective args as runDevUp would generate
			orchArgs := []string{}
			if ocert != "" && okey != "" {
				orchArgs = append(orchArgs, "--tls-cert", abs(ocert), "--tls-key", abs(okey))
				if oclientCA != "" {
					orchArgs = append(orchArgs, "--client-ca", abs(oclientCA))
				}
			}
			workerArgs := []string{}
			if winsecure {
				workerArgs = append(workerArgs, "--insecure")
			} else {
				if wca != "" {
					workerArgs = append(workerArgs, "--ca-cert", abs(wca))
				}
				if wcert != "" && wkey != "" {
					workerArgs = append(workerArgs, "--tls-cert", abs(wcert), "--tls-key", abs(wkey))
				}
			}

			orchMode := "disabled"
			if ocert != "" && okey != "" {
				if oclientCA != "" {
					orchMode = "mtls"
				} else {
					orchMode = "tls"
				}
			}
			wMode := "insecure"
			if !winsecure {
				if wca != "" || (wcert != "" && wkey != "") {
					wMode = "tls"
				} else {
					wMode = "plaintext"
				}
			}

			report := map[string]any{
				"orchestrator": map[string]any{
					"mode":      orchMode,
					"cert":      checkFile(ocert),
					"key":       checkFile(okey),
					"client_ca": checkFile(oclientCA),
					"args":      orchArgs,
				},
				"worker": map[string]any{
					"mode":     wMode,
					"insecure": winsecure,
					"ca":       checkFile(wca),
					"cert":     checkFile(wcert),
					"key":      checkFile(wkey),
					"args":     workerArgs,
				},
			}

			var mismatches []string
			if orchMode == "disabled" && (wMode == "tls") {
				mismatches = append(mismatches, "Worker expects TLS, orchestrator disabled")
			}
			if orchMode != "disabled" && wMode == "plaintext" && !winsecure {
				mismatches = append(mismatches, "Orchestrator TLS enabled, worker not configured with CA/cert")
			}
			if len(mismatches) > 0 {
				report["mismatch"] = mismatches
			}

			// Runtime probe (optional)
			if tlsCheck {
				addr := tlsAddr
				if addr == "" {
					host := config.GetStringWithFallback("ORCHESTRATOR_HOST", "localhost")
					addr = net.JoinHostPort(host, config.OrchestratorPort())
				}
				probe := map[string]any{"addr": addr}
				// Include dev-up state (PIDs/ports)

				// TCP listener check
				if c, err := net.DialTimeout("tcp", addr, 800*time.Millisecond); err != nil {
					probe["listener"] = false
					probe["tcp_error"] = err.Error()
					report["probe"] = probe
					if tlsJSON {
						enc := json.NewEncoder(os.Stdout)
						enc.SetIndent("", "  ")
						return enc.Encode(report)
					}
					fmt.Println("Orchestrator:", report["orchestrator"])
					fmt.Println("Worker:", report["worker"])
					fmt.Println("Probe:", report["probe"])
					return nil
				} else {
					_ = c.Close()
					probe["listener"] = true
				}

				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				var dialErr error
				var conn *grpc.ClientConn
				modeDetected := ""
				if orchMode == "disabled" {
					conn, dialErr = grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock())
					if dialErr == nil {
						modeDetected = "plaintext"
					}
				} else {
					// prefer CA when available, else allow insecure verify for diagnostics
					var creds credentials.TransportCredentials
					if wca != "" { // use worker CA as trust store for probe
						c, err := credentials.NewClientTLSFromFile(abs(wca), tlsServerName)
						if err != nil {
							dialErr = err
						}
						creds = c
					} else {
						creds = credentials.NewTLS(&tls.Config{InsecureSkipVerify: true, ServerName: tlsServerName})
					}
					if dialErr == nil {
						conn, dialErr = grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(creds), grpc.WithBlock(), grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout()}))
						if dialErr == nil {
							modeDetected = "tls"
						}
					}
					// If TLS failed quickly, try plaintext to detect wrong-mode server
					if dialErr != nil && !errors.Is(dialErr, context.DeadlineExceeded) {
						if c2, err2 := grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock()); err2 == nil {
							_ = c2.Close()
							probe["server_mode"] = "plaintext"
						}
					}
				}
				if dialErr != nil {
					probe["dial_ok"] = false
					probe["error"] = dialErr.Error()
					if modeDetected != "" {
						probe["server_mode"] = modeDetected
					}
					report["probe"] = probe
				} else {
					defer conn.Close()
					client := pb.NewOrchestratorClient(conn)
					_, perr := client.Ask(ctx, &pb.QueryRequest{QueryText: "test"})
					probe["dial_ok"] = true
					probe["rpc_ok"] = perr == nil
					if perr != nil {
						probe["error"] = perr.Error()
					}
					if modeDetected != "" {
						probe["server_mode"] = modeDetected
					}
					report["probe"] = probe
				}
			}

			if tlsJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(report)
			}
			// Human readable
			fmt.Println("Orchestrator:", report["orchestrator"])
			fmt.Println("Worker:", report["worker"])
			if v, ok := report["mismatch"]; ok {
				fmt.Println("Mismatch:", v)
			}
			if v, ok := report["probe"]; ok {
				fmt.Println("Probe:", v)
			}
			return nil
		},
	}
	tlsDoctorCmd.Flags().BoolVar(&tlsJSON, "json", false, "print JSON")
	tlsDoctorCmd.Flags().BoolVar(&tlsCheck, "check", false, "run live connectivity probe")
	tlsDoctorCmd.Flags().StringVar(&tlsAddr, "addr", "", "override orchestrator addr (host:port)")
	tlsDoctorCmd.Flags().StringVar(&tlsServerName, "servername", "localhost", "TLS server name (SNI)")
	tlsCmd.AddCommand(tlsDoctorCmd)
	rootCmd.AddCommand(tlsCmd)

	var autoYes bool
	var verbose bool
	var installCmd = &cobra.Command{
		Use:   "install",
		Short: "Install required packages",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInstall(autoYes, verbose)
		},
	}
	installCmd.Flags().BoolVar(&autoYes, "yes", false, "install without prompting")
	installCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	rootCmd.AddCommand(installCmd)

	// install stack (consolidated build+run for docker or k3s)
	installCmd.AddCommand(newInstallStackCmd())

	var checkStrict bool
	var checkVerbose bool
	var checkCmd = &cobra.Command{
		Use:   "check",
		Short: "Verify required tools and settings",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCheck(checkStrict, checkVerbose)
		},
	}
	checkCmd.Flags().BoolVar(&checkStrict, "strict", false, "fail when prerequisites are missing")
	checkCmd.Flags().BoolVarP(&checkVerbose, "verbose", "v", false, "verbose output")
	rootCmd.AddCommand(checkCmd)

	voiceDeps := commands.VoiceDeps{
		RunStatusTUI: runVoiceStatusTUI,
	}
	modelDeps := commands.ModelDeps{
		ModelDir: config.ModelCacheDir(),
		Debug:    debug,
		StartProcess: func(subCmd string, extraEnv map[string]string, dbg bool, args ...string) (commands.WaitFunc, error) {
			proc, err := startGoProcess(subCmd, extraEnv, dbg, args...)
			if err != nil {
				return nil, err
			}
			return func() error { return <-proc.done }, nil
		},
	}

	rootCmd.AddCommand(commands.NewInferenceCommand(voiceDeps, modelDeps))
	rootCmd.AddCommand(commands.NewHardwareCommand(runMonitorTUI))
	rootCmd.AddCommand(commands.NewDeploymentCommand())
	rootCmd.AddCommand(commands.NewClusterCommand())

	// doctor: diagnostics and optional auto-fix
	rootCmd.AddCommand(doctorCmd())

	// config: configuration validation and management
	rootCmd.AddCommand(configCmd())

	// build wraps scripts/build_everything.sh for a Go-native entrypoint
	buildCmd := buildCmd()
	rootCmd.AddCommand(buildCmd)

	rootCmd.AddCommand(builderCmd())

	// env-info prints environment details like go version and Docker install
	rootCmd.AddCommand(commands.NewEnvInfoCommand(execCommand, nil))

	// version command prints short git SHA and build info
	rootCmd.AddCommand(commands.NewVersionCommand(execCommand))

	// bootstrap-worker replicates scripts/bootstrap_worker_node.sh
	rootCmd.AddCommand(bootstrapWorkerCmd())

	rootCmd.AddCommand(commands.NewLogsCommand(commands.LogsDeps{
		Viewer:   runLogsViewerTUI,
		Follower: runLogsFollower,
	}))

	rootCmd.AddCommand(commands.NewCleanupCommand(commands.CleanupDeps{
		ExecCommand: execCommand,
		LookPath:    lookPath,
	}))

	rootCmd.AddCommand(mcp.NewMCPCommand())

	// cline-bridge command
	var clineSession string
	var clineShowHistory bool = true
	var clineShowDocs bool = true
	clineCmd := &cobra.Command{Use: "cline", Short: "Integrations helpers", SilenceUsage: true}
	clineBridgeCmd := &cobra.Command{Use: "bridge", Short: "Read prompt from stdin/args and answer via orchestrator", Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			prompt := strings.Join(args, " ")
			if strings.TrimSpace(prompt) == "" {
				if !term.IsTerminal(int(os.Stdin.Fd())) {
					bytes, err := io.ReadAll(os.Stdin)
					if err != nil {
						return err
					}
					prompt = string(bytes)
				}
			}
			prompt = strings.TrimSpace(prompt)
			if prompt == "" {
				return fmt.Errorf("no prompt provided; pass as argument or via stdin")
			}

			addr := commands.ResolveOrchestratorAddr()
			conn, err := commands.DialOrchestrator(addr)
			if err != nil {
				return err
			}
			defer func() {
				_ = conn.Close()
			}()

			ctx := context.Background()
			orchClient := pb.NewOrchestratorClient(conn)
			req := &pb.QueryRequest{QueryText: prompt}
			sessionID := strings.TrimSpace(clineSession)
			if sessionID == "" {
				sessionID = "cline-default"
			}
			req.SessionId = sessionID
			if clineShowHistory {
				if err := commands.PrintChatHistory(os.Stderr, sessionID); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			resp, err := orchClient.Ask(ctx, req)
			if err != nil {
				return err
			}
			answer := strings.TrimSpace(resp.GetAnswerText())
			fmt.Fprintln(os.Stdout, answer)
			if clineShowDocs {
				for idx, doc := range resp.GetRetrievedDocs() {
					fmt.Fprintf(os.Stderr, "[%d] %s\n", idx+1, strings.TrimSpace(doc.GetContent()))
				}
			}
			if sessionID != "" {
				if err := commands.AppendChatLog(sessionID, prompt, answer, resp.GetRetrievedDocs()); err != nil && !quiet {
					fmt.Fprintf(os.Stderr, "chat log: %v\n", err)
				}
			}
			return nil
		}}
	clineBridgeCmd.Flags().StringVar(&clineSession, "session", "cline-default", "session identifier shared with Cline")
	clineBridgeCmd.Flags().BoolVar(&clineShowHistory, "history", true, "print stored JSONL history to stderr before answering")
	clineBridgeCmd.Flags().BoolVar(&clineShowDocs, "docs", true, "stream retrieved snippets to stderr")
	clineCmd.AddCommand(clineBridgeCmd)
	rootCmd.AddCommand(clineCmd)

	// Wake-on-LAN helper
	var wolMAC, wolIP string
	wolCmd := &cobra.Command{Use: "wol", Short: "Wake a worker via orchestrator (magic packet)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if wolMAC == "" || wolIP == "" {
				return fmt.Errorf("--mac and --ip required")
			}
			addr := commands.ResolveOrchestratorAddr()
			conn, err := commands.DialOrchestrator(addr)
			if err != nil {
				return err
			}
			defer func() {
				_ = conn.Close()
			}()
			// DEPRECATED: WakeWorker removed from proto
			// client := pb.NewLLMServiceClient(conn)
			// ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			// defer cancel()
			// resp, err := client.WakeWorker(ctx, &pb.WakeWorkerRequest{Mac: wolMAC, Ip: wolIP})
			// if err != nil {
			// 	return err
			// }
			return fmt.Errorf("WakeWorker command deprecated (proto API removed)")
			// if resp.GetAwake() {
			// 	fmt.Println("Wake-on-LAN sent successfully")
			// } else {
			// 	fmt.Println("Wake-on-LAN may have failed")
			// }
			// return nil
		}}
	wolCmd.Flags().StringVar(&wolMAC, "mac", "", "worker MAC address")
	wolCmd.Flags().StringVar(&wolIP, "ip", "", "worker IP address")
	rootCmd.AddCommand(wolCmd)

	var stream bool
	var translateQuery bool = envBool("AUTO_TRANSLATE", true)
	var timeout time.Duration
	var promptCmd = &cobra.Command{
		Use:   "prompt <text>",
		Short: "Send a prompt to the orchestrator",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_ = args[0] // prompt
			addr := commands.ResolveOrchestratorAddr()
			keep := keepalive.ClientParameters{Time: 5 * time.Minute, Timeout: 20 * time.Second, PermitWithoutStream: true}
			opts, err := commands.GRPCDialOptionsWithKeepalive(addr, keep)
			if err != nil {
				return err
			}
			conn, err := grpc.NewClient(addr, opts...)
			if err != nil {
				return err
			}
			defer func() {
				_ = conn.Close()
			}()
			// DEPRECATED: GenerateStream removed, use streaming llmpb.LLMService.Generate
			// client := pb.NewLLMServiceClient(conn)
			// ctx, cancel := context.WithTimeout(context.Background(), timeout)
			// defer cancel()
			// req := &pb.GenerateRequest{Prompt: prompt, Translate: translateQuery, Role: "user"}
			// s, err := client.GenerateStream(ctx, req)
			// if err != nil {
			// 	return err
			// }
			return fmt.Errorf("GenerateStream command deprecated (use 'ask' instead)")
			// headers, err := s.Header()
			// var stopStatus func()
			// stopStatus = func() {}
			// if err == nil {
			// 	if vals := headers.Get("fluxibri-job-id"); len(vals) > 0 {
			// 		jobID := vals[0]
			// 		if jobID != "" && !quiet {
			// 			fmt.Fprintf(os.Stderr, "Job ID: %s\n", jobID)
			// 		}
			// 		if cancelWatch, werr := commands.StartStatusPrinter(jobID, quiet); werr != nil {
			// 			if !quiet {
			// 				fmt.Fprintf(os.Stderr, "status watcher disabled: %v\n", werr)
			// 			}
			// 		} else {
			// 			stopStatus = cancelWatch
			// 		}
			// 	}
			// } else if !quiet {
			// 	fmt.Fprintf(os.Stderr, "could not read job metadata: %v\n", err)
			// }
			// var builder strings.Builder
			// for {
			// 	res, err := s.Recv()
			// 	if errors.Is(err, io.EOF) {
			// 		break
			// 	}
			// 	if err != nil {
			// 		stopStatus()
			// 		return err
			// 	}
			// 	chunk := res.GetOutputText()
			// 	if stream {
			// 		if chunk != "" {
			// 			fmt.Print(chunk)
			// 		}
			// 	} else {
			// 		builder.WriteString(chunk)
			// 	}
			// 	if res.GetEos() {
			// 		break
			// 	}
			// }
			// stopStatus()
			// if stream {
			// 	fmt.Println()
			// } else {
			// 	fmt.Println(builder.String())
			// }
			// return nil
		},
	}
	promptCmd.Flags().BoolVar(&stream, "stream", false, "stream tokens as they arrive")
	promptCmd.Flags().BoolVar(&translateQuery, "translate", translateQuery, "translate query before retrieval")
	promptCmd.Flags().DurationVar(&timeout, "timeout", config.ClientTimeout(), "request timeout")
	rootCmd.AddCommand(promptCmd)

	var registry string
	var checkHeader bool
	var pullCmd = &cobra.Command{
		Use:    "pull <source> [dest]",
		Short:  "Download a GGUF model via HTTP (experimental)",
		Hidden: true,
		Args:   cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			src := args[0]
			dest := filepath.Base(src)
			if len(args) > 1 {
				dest = args[1]
			}
			want, _ := cmd.Flags().GetString("sha256")
			var progressFn func(float64)
			if !quiet {
				progressFn = func(pct float64) {
					_, _ = fmt.Fprintf(os.Stdout, "\r%3.0f%%", pct)
					if pct >= 100 {
						fmt.Println()
					}
				}
			}
			digest, err := modelpull.Pull(src, dest, registry, want, checkHeader, progressFn)
			if err != nil {
				return err
			}
			fmt.Println("saved to", dest)
			fmt.Println("sha256", digest)
			return nil
		},
	}
	pullCmd.Flags().String("sha256", "", "expected SHA256 of the file")
	pullCmd.Flags().StringVar(&registry, "registry", viper.GetString("MODEL_REGISTRY"), "model registry base URL")
	pullCmd.Flags().BoolVar(&checkHeader, "verify-header", false, "validate GGUF header")
	rootCmd.AddCommand(pullCmd)

	// env helpers
	envCmd := &cobra.Command{Use: "env", Short: "Environment helpers"}
	envCmd.AddCommand(envShowCmd)
	envExampleCmd := &cobra.Command{Use: "example", Short: "Write/update .env.local.example",
		RunE: func(cmd *cobra.Command, args []string) error {
			content := `# Local overrides for Fluxibri (.env.local)
# This file overlays .env when present. Copy to .env.local and edit.

# Roles & topology
FLUXIBRI_ROLE=single              # single|controller|workers
FLUXIBRI_CONTROLLER=              # controller host (workers only), e.g., 100.64.0.10

# Ports
LLAMA_SERVER_HOST_PORT=8081       # host port for llama_server (mapped to container 8080)
API_PORT=8100
ORCHESTRATOR_GRPC_PORT=9000
RETRIEVER_HOST_PORT=9001          # used when EXPOSE_RETRIEVER=1

# Retriever backend
CTX_STORE=warp                    # warp|memvid|redissearch

# Model cache
MODEL_CACHE="$HOME/fluxibri-models"

# Redis auth (optional)
REDIS_PASSWORD=

# Expose retriever to host (compose override)
EXPOSE_RETRIEVER=0                # 1 to expose retriever on host

# Up behavior
FLUXIBRI_NONINTERACTIVE=0         # 1 to skip prompts in 'up'
`
			return os.WriteFile(".env.local.example", []byte(content), 0o644)
		}}
	envCmd.AddCommand(envExampleCmd)
	var envExportAll bool
	var envExportRedact bool
	envExportCmd := &cobra.Command{Use: "export", Short: "Print merged environment as shell exports",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil {
				return err
			}
			keys, fallbacks, err := envExportSnapshot()
			if err != nil {
				return err
			}
			lines := formatEnvExports(keys, fallbacks, envExportAll, envExportRedact)
			for _, line := range lines {
				fmt.Println(line)
			}
			return nil
		},
	}
	envExportCmd.Flags().BoolVar(&envExportAll, "all", false, "include empty values (by default they are omitted)")
	envExportCmd.Flags().BoolVar(&envExportRedact, "redact", false, "redact secrets like tokens/passwords in values")
	envCmd.AddCommand(envExportCmd)
	var outJSON bool
	var fixDryRun bool
	envFixCmd := &cobra.Command{Use: "fix", Short: "Normalize and persist env to .env.local",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil {
				return err
			}
			keys := []string{"FLUXIBRI_ROLE", "FLUXIBRI_CONTROLLER", "CTX_STORE", "MODEL_CACHE", "LLAMA_SERVER_HOST_PORT", "API_PORT", "ORCHESTRATOR_GRPC_PORT", "RETRIEVER_HOST_PORT", "REGISTRY_PORT", "REDIS_PORT", "EXPOSE_RETRIEVER", "FLUXIBRI_NONINTERACTIVE"}
			vars := map[string]string{}
			for _, k := range keys {
				vars[k] = viper.GetString(k)
			}
			// Keep a copy for diff
			orig := map[string]string{}
			for k, v := range vars {
				orig[k] = v
			}
			if err := config.ValidateVars(vars); err != nil {
				if outJSON {
					b, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
					fmt.Println(string(b))
					return nil
				}
				return err
			}
			changes := map[string][2]string{}
			for k, v := range vars {
				if v != orig[k] {
					changes[k] = [2]string{orig[k], v}
				}
			}
			if outJSON {
				res := map[string]any{"ok": true, "changes": changes}
				fmt.Println(string(mustJSON(res)))
				if fixDryRun {
					return nil
				}
			} else {
				if len(changes) == 0 {
					fmt.Println("No changes needed.")
					return nil
				}
				fmt.Println("Planned changes:")
				for k, ch := range changes {
					fmt.Printf("  %s: %q -> %q\n", k, ch[0], ch[1])
				}
				if fixDryRun {
					fmt.Println("Dry-run: no changes written.")
					return nil
				}
			}
			// write to .env.local
			varsLocal, err := godotenv.Read(".env.local")
			if err != nil {
				if !os.IsNotExist(err) {
					return err
				}
				varsLocal = map[string]string{}
			}
			for k, ch := range changes {
				varsLocal[k] = ch[1]
			}
			if err := godotenv.Write(varsLocal, ".env.local"); err != nil {
				return err
			}
			if !outJSON {
				fmt.Println("Wrote changes to .env.local")
			}
			return nil
		}}
	envFixCmd.Flags().BoolVar(&fixDryRun, "dry-run", false, "only print changes, do not write")
	envFixCmd.Flags().BoolVar(&outJSON, "json", false, "output JSON result")
	envCmd.AddCommand(envFixCmd)
	envValidateCmd := &cobra.Command{Use: "validate", Short: "Validate merged .env/.env.local",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil {
				return err
			}
			// collect a snapshot of known keys
			keys := []string{"FLUXIBRI_ROLE", "FLUXIBRI_CONTROLLER", "CTX_STORE", "MODEL_CACHE", "LLAMA_SERVER_HOST_PORT", "API_PORT", "ORCHESTRATOR_GRPC_PORT", "RETRIEVER_HOST_PORT", "REGISTRY_PORT", "REDIS_PORT", "EXPOSE_RETRIEVER", "FLUXIBRI_NONINTERACTIVE"}
			vars := map[string]string{}
			for _, k := range keys {
				vars[k] = viper.GetString(k)
			}
			// Keep a copy for diff
			orig := map[string]string{}
			for k, v := range vars {
				orig[k] = v
			}
			if err := config.ValidateVars(vars); err != nil {
				if outJSON {
					b, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
					fmt.Println(string(b))
					return nil
				}
				return err
			}
			if outJSON {
				changes := map[string][2]string{}
				for k, v := range vars {
					if v != orig[k] {
						changes[k] = [2]string{orig[k], v}
					}
				}
				b, _ := json.Marshal(map[string]any{"ok": true, "normalized": vars, "changes": changes})
				fmt.Println(string(b))
			} else {
				fmt.Println("Environment OK")
			}
			return nil
		}}
	envValidateCmd.Flags().BoolVar(&outJSON, "json", false, "output JSON result")
	envCmd.AddCommand(envValidateCmd)
	rootCmd.AddCommand(envCmd)

	// up command: TUI picker by default; optional preflight/quick modes streamline startup
	var upVerbose bool
	var upNonInteractive bool
	var upQuick bool
	var upPreflight bool
	var upPreflightOnly bool
	var upBuild bool
	var upRole string
	var upController string
	var upPlatforms string
	upCmd := &cobra.Command{Use: "up", Short: "Launch the Fluxibri TUI for managing the dev stack",
		RunE: func(cmd *cobra.Command, args []string) error {
			roleState := strings.TrimSpace(upRole)
			controllerState := strings.TrimSpace(upController)
			platformsState := strings.TrimSpace(upPlatforms)
			if upPreflightOnly {
				upPreflight = true
			}
			// Build images first if requested
			if upBuild {
				if upVerbose {
					fmt.Println("[up] Building stack images...")
				}
				if err := ensureStackImages(upVerbose, roleState, controllerState, platformsState); err != nil {
					return fmt.Errorf("build failed: %w", err)
				}
			}
			if upPreflight {
				if err := runTUIPreflight(); err != nil {
					return err
				}
				if upPreflightOnly {
					return nil
				}
			}
			if upQuick {
				_, _, _, err := runQuickUpAction(true, upVerbose, roleState, controllerState, platformsState)
				return err
			}
			if upNonInteractive {
				_, _, _, err := runQuickUpAction(true, upVerbose, roleState, controllerState, platformsState)
				return err
			}
			for {
				choice, err := runUpTUI()
				if err != nil {
					return err
				}
				switch choice {
				case actionStartStack:
					nRole, nCtl, nPlats, qErr := runQuickUpAction(false, upVerbose, roleState, controllerState, platformsState)
					if qErr != nil {
						return qErr
					}
					roleState, controllerState, platformsState = nRole, nCtl, nPlats
					continue
				case actionRunUnitTests:
					if err := runUnitTestsTUI(); err != nil {
						return err
					}
					continue
				case actionMonitor:
					if err := runMonitorTUI(); err != nil {
						return err
					}
					continue
				case actionLogs:
					if err := runLogsViewerTUI("all"); err != nil {
						return err
					}
					continue
				case actionDoctor:
					if err := runDoctorInteractiveTUI(); err != nil {
						return err
					}
					continue
				case actionWarpIngest:
					if err := runWarpIngestTUI(); err != nil {
						return err
					}
					continue
				case actionMultiNode:
					if err := runMultiNodeOpsTUI(); err != nil {
						return err
					}
					continue
				case actionConfigure:
					if err := runConfigTUI(); err != nil {
						return err
					}
					continue
				case actionExit, actionNone:
					return nil
				}
			}
		},
	}
	upCmd.Flags().BoolVarP(&upVerbose, "verbose", "v", false, "verbose output")
	upCmd.Flags().BoolVar(&upNonInteractive, "non-interactive", false, "disable TUI and run headless")
	upCmd.Flags().BoolVar(&upQuick, "quick", false, "run Quick Up directly without showing the menu")
	upCmd.Flags().BoolVar(&upPreflight, "preflight", false, "run TUI preflight before launching the menu")
	upCmd.Flags().BoolVar(&upPreflightOnly, "preflight-only", false, "run TUI preflight and exit")
	upCmd.Flags().BoolVar(&upBuild, "build", false, "build Docker images before starting the stack")
	upCmd.Flags().StringVar(&upRole, "role", "", "node role: single|controller|workers")
	upCmd.Flags().StringVar(&upController, "controller", "", "controller host or Tailscale IP (workers role)")
	upCmd.Flags().StringVar(&upPlatforms, "platform", "", "build platforms, comma-separated (host platform is always included)")
	// Optional developer convenience flags (removed: auto-create/fix for env - handled by quickstart.sh)
	rootCmd.AddCommand(upCmd)

	// API bridge commands
	apiCmd := &cobra.Command{Use: "api", Short: "Interact with OpenAI bridge"}
	apiServerCmd := &cobra.Command{
		Use:   "server",
		Short: "Run the OpenAI-compatible API server",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := startGoProcess("./cmd/api_server", nil, debug)
			if err != nil {
				return err
			}
			port := config.GetStringWithFallback("API_PORT", "8100")
			if err := waitForPort("localhost:"+port, 10*time.Second); err != nil {
				stopProcess(p)
				return err
			}
			sig := make(chan os.Signal, 1)
			signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
			<-sig
			stopProcess(p)
			return nil
		},
	}

	var chatStream bool
	apiChatCmd := &cobra.Command{
		Use:   "chat <text>",
		Short: "Send a chat prompt via the API server",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			port := config.GetStringWithFallback("API_PORT", "8100")
			url := "http://localhost:" + port + "/v1/chat/completions"
			body := map[string]any{"messages": []map[string]string{{"role": "user", "content": args[0]}}, "stream": chatStream}
			data, _ := json.Marshal(body)
			req, err := http.NewRequest("POST", url, bytes.NewReader(data))
			if err != nil {
				return err
			}
			req.Header.Set("Content-Type", "application/json")
			client := &http.Client{}
			resp, err := client.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if chatStream {
				// surface HTTP errors in stream mode instead of failing silently
				if resp.StatusCode != http.StatusOK {
					b, _ := io.ReadAll(resp.Body)
					if len(b) == 0 {
						return fmt.Errorf("stream request failed: %s", resp.Status)
					}
					return fmt.Errorf("stream request failed: %s: %s", resp.Status, strings.TrimSpace(string(b)))
				}
				scanner := bufio.NewScanner(resp.Body)
				// increase max token size to handle larger SSE payloads safely
				buf := make([]byte, 0, 64*1024)
				scanner.Buffer(buf, 2*1024*1024)
				for scanner.Scan() {
					line := strings.TrimPrefix(scanner.Text(), "data: ")
					if line == "[DONE]" {
						fmt.Println()
						break
					}
					if line == "" {
						continue
					}
					var m struct {
						Choices []struct {
							Delta struct {
								Content string `json:"content"`
							} `json:"delta"`
						} `json:"choices"`
					}
					if err := json.Unmarshal([]byte(line), &m); err == nil && len(m.Choices) > 0 {
						fmt.Print(m.Choices[0].Delta.Content)
					}
				}
				return scanner.Err()
			}
			var m struct {
				Choices []struct {
					Message struct {
						Content string `json:"content"`
					} `json:"message"`
				} `json:"choices"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
				return err
			}
			if len(m.Choices) > 0 {
				fmt.Println(m.Choices[0].Message.Content)
			}
			return nil
		},
	}
	apiChatCmd.Flags().BoolVar(&chatStream, "stream", false, "stream tokens as they arrive")
	apiCmd.AddCommand(apiServerCmd, apiChatCmd)
	rootCmd.AddCommand(apiCmd)

	if err := rootCmd.Execute(); err != nil {
		return err
	}
	return nil
}

func envExportSnapshot() ([]string, map[string]string, error) {
	keys := make(map[string]struct{})
	fallbacks := make(map[string]string)
	for _, k := range binaryEnvKeys {
		keys[k] = struct{}{}
	}
	for _, path := range []string{".env", ".env.local", ".env.dev"} {
		envMap, err := godotenv.Read(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, nil, err
		}
		for k, v := range envMap {
			keys[k] = struct{}{}
			fallbacks[k] = v
		}
	}
	ordered := make([]string, 0, len(keys))
	for k := range keys {
		ordered = append(ordered, k)
	}
	sort.Strings(ordered)
	return ordered, fallbacks, nil
}

func formatEnvExports(keys []string, fallbacks map[string]string, includeEmpty, redact bool) []string {
	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok {
			if !includeEmpty && strings.TrimSpace(v) == "" {
				continue
			}
			lines = append(lines, fmt.Sprintf("export %s=%s", k, shellQuote(maybeRedact(k, v, redact))))
			continue
		}
		if v, ok := fallbacks[k]; ok {
			// Skip placeholder comment-like values from .env files
			if strings.TrimSpace(v) == "" || strings.HasPrefix(strings.TrimSpace(v), "#") {
				continue
			}
			if !includeEmpty && strings.TrimSpace(v) == "" {
				continue
			}
			lines = append(lines, fmt.Sprintf("export %s=%s", k, shellQuote(maybeRedact(k, v, redact))))
		}
	}
	return lines
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func maybeRedact(key, value string, redact bool) string {
	if !redact {
		return value
	}
	// Redact common secret-like keys but keep file paths (CERT_FILE/KEY_FILE) visible
	upper := strings.ToUpper(key)
	if strings.Contains(upper, "TOKEN") || strings.Contains(upper, "PASSWORD") || (strings.Contains(upper, "KEY") && !strings.Contains(upper, "_KEY_FILE")) || strings.Contains(upper, "SECRET") {
		if value == "" {
			return value
		}
		return "********"
	}
	return value
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		logging.Logger.Sugar().Fatal(err)
	}
}
func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// devUpState persists PIDs/ports so 'dev-down' can stop a previous run.

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/pkg/logging"
    "github.com/mfahsold/llm_local/pkg/modelpull"
    "github.com/mfahsold/llm_local/pkg/modelupdate"
	"github.com/mfahsold/llm_local/pkg/portutil"
	"github.com/mfahsold/llm_local/pkg/redisutil"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"

	"github.com/spf13/viper"

	"github.com/mfahsold/llm_local/pkg/model"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	gnet "github.com/shirou/gopsutil/v3/net"
	"github.com/shirou/gopsutil/v3/process"
)

var execCommand = exec.Command
var lookPath = exec.LookPath
var getEuid = os.Geteuid

type proc struct {
	cmd  *exec.Cmd
	done chan error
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
	p := &proc{cmd: cmd, done: make(chan error, 1)}
	go func() { p.done <- cmd.Wait() }()
	return p, nil
}

func killWithNetstat(port int) error {
	conns, err := gnet.Connections("tcp")
	if err != nil {
		return err
	}
	killed := false
	for _, c := range conns {
		if int(c.Laddr.Port) != port {
			continue
		}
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
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	logBootBar("redis ready", 3, 6)
	return def
}

// logBootBar prints a simple green boot progress bar to the console logs.
// Cosmetic aid to visualize dev-up progress.
func logBootBar(step string, idx, total int) {
    if total <= 0 { total = 1 }
    if idx < 0 { idx = 0 }
    if idx > total { idx = total }
    filled := idx * 20 / total
    if filled < 0 { filled = 0 }
    if filled > 20 { filled = 20 }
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
	dataDir := filepath.Join(".", "redis_data")
	args = append(args, "--dir", dataDir)

	_ = bin // modules now baked into redis-stack image
	return args, nil
}

func buildDockerRedisArgs(port int) []string {
	name := config.RedisContainerName()
		args := []string{"docker", "run", "--name", name, "-d"}
	if runtime.GOARCH == "arm64" {
		args = append(args, "--platform", "linux/arm64")
	}
	args = append(args,
		"-p", fmt.Sprintf("%d:6379", port),
		"-v", "./redis.conf:/redis.conf:ro",
		"-v", "redis_data:/data",
		"--health-cmd=redis-cli ping", "--health-interval=10s",
		"redis/redis-stack-server:latest",
		"redis-stack-server", "/redis.conf",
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

func stopProcess(p *proc) {
	if p == nil || !processAlive(p.cmd) {
		return
	}
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}

func startGoProcess(subCmd string, extraEnv map[string]string, debug bool, args ...string) (*proc, error) {
	goBin := "go"
	runArgs := []string{"run"}
	backend := strings.ToLower(os.Getenv("FLUXIBRI_BACKEND"))
	switch backend {
	case "onnx":
		runArgs = append(runArgs, "-tags=onnx")
	case "", "llama.cpp", "llama":
		runArgs = append(runArgs, "-tags=llama")
	case "bitnet":
		// Experimental: enable bitnet build tag when available
		runArgs = append(runArgs, "-tags=bitnet")
	}
	runArgs = append(runArgs, subCmd)
	runArgs = append(runArgs, args...)
	cmd := execCommand(goBin, runArgs...)
	env := os.Environ()
	for k, v := range extraEnv {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if debug {
		fmt.Println("DBG PATH:", os.Getenv("PATH"))
		if lp, err := exec.LookPath(goBin); err != nil {
			fmt.Println("DBG LookPath go:", lp, err)
		} else {
			fmt.Println("DBG LookPath go:", lp)
		}
		fmt.Printf("DBG Cmd.Args: %q\n", cmd.Args)
	}
	return startProcess(cmd)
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
		Password:    os.Getenv("REDIS_PASSWORD"),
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
			return errors.New("redis not reachable on localhost")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func runDevUp(debug bool) {
	config.ApplyCGOEnv()
	if config.DevUpTest() == "init" {
		return
	}
	// set the Prometheus port
	promPort := config.PrometheusPortInt()
	if !portutil.IsFree(promPort) {
		promPort = portutil.FindFree()
	}
	viper.Set("PROM_PORT", promPort)
	os.Setenv("PROM_PORT", strconv.Itoa(promPort))
	logging.Logger.Sugar().Infof("[dev-up] Prometheus exporter on port %d", promPort)
	logBootBar("metrics configured", 1, 6)
	orchProm := portutil.FindFree()
	retrProm := portutil.FindFree()
	workerProm := portutil.FindFree()
	logging.Logger.Sugar().Infof("[dev-up] orchestrator metrics on port %d", orchProm)
	logging.Logger.Sugar().Infof("[dev-up] retriever metrics on port %d", retrProm)
	logging.Logger.Sugar().Infof("[dev-up] worker metrics on port %d", workerProm)

	orchPort := config.OrchestratorPortInt()
	if !portutil.IsFree(orchPort) {
		orchPort = portutil.FindFree()
	}
	viper.Set("ORCHESTRATOR_GRPC_PORT", orchPort)
	os.Setenv("ORCHESTRATOR_GRPC_PORT", strconv.Itoa(orchPort))
	logging.Logger.Sugar().Infof("[dev-up] orchestrator gRPC on port %d", orchPort)

	retrPort := config.RetrieverPortInt()
	if !portutil.IsFree(retrPort) {
		retrPort = portutil.FindFree()
	}
	viper.Set("RETRIEVER_PORT", retrPort)
	os.Setenv("RETRIEVER_PORT", strconv.Itoa(retrPort))
	os.Setenv("RETRIEVER_ADDR", fmt.Sprintf("localhost:%d", retrPort))
	logging.Logger.Sugar().Infof("[dev-up] retriever on port %d", retrPort)
	logBootBar("service ports assigned", 2, 6)

	// Ensure that Go is available
	goBin, err := exec.LookPath(config.GoBinary())
	if err != nil {
		logging.Logger.Sugar().Fatalf("[dev-up] %s not found in PATH; install Go or adjust your PATH", config.GoBinary())
	}
	logging.Logger.Sugar().Infof("[dev-up] using go binary at %s", goBin)

	var redisProc *proc
	skipRedis := config.RedisSkipStart()
	host := config.RedisHost()
	rport := config.RedisPort()
	useFreePort := config.RedisAutoPort()
	forceFree := config.RedisForceFree()
	if !skipRedis && !portutil.IsFree(rport) {
		if useFreePort {
			old := rport
			rport = portutil.FindFree()
			viper.Set("REDIS_PORT", rport)
			os.Setenv("REDIS_PORT", strconv.Itoa(rport))
			logging.Logger.Sugar().Infof("[dev-up] redis port %d busy, using %d", old, rport)
		} else if forceFree {
			logging.Logger.Sugar().Infof("[dev-up] freeing busy redis port %d", rport)
			if err := freePort(rport); err != nil {
				logging.Logger.Sugar().Errorf("[dev-up] unable to free redis port %d: %v", rport, err)
				skipRedis = true
			}
		} else {
			logging.Logger.Sugar().Infof("[dev-up] port %d already in use; assuming external Redis", rport)
			skipRedis = true
		}
	}
	if skipRedis {
		logging.Logger.Sugar().Infof("[dev-up] skipping redis-server startup; waiting for %s:%d", host, rport)
		   if err := waitForRedis(nil, host, rport, 60*time.Second); err != nil {
			   logging.Logger.Sugar().Fatalf("[dev-up] Redis not reachable after extended timeout: %v", err)
		   }
	} else {
		redisBin := config.RedisServerBin()
		useDocker := redisBin == ""
		if !useDocker {
			if _, err := os.Stat(redisBin); err != nil {
				useDocker = true
			}
		}
		   if useDocker {
			   // Ensure Redis image is present before running container
			   logging.Logger.Sugar().Info("[dev-up] pulling redis image redis/redis-stack-server:latest")
			   pullCmd := execCommand("docker", "pull", "redis/redis-stack-server:latest")
			   pullCmd.Stdout = os.Stdout
			   pullCmd.Stderr = os.Stderr
			   if err := pullCmd.Run(); err != nil {
				   logging.Logger.Sugar().Fatalf("[dev-up] unable to pull redis image: %v", err)
			   }
			   logging.Logger.Sugar().Infof("[dev-up] starting %s container", config.RedisContainerName())
			if err := os.MkdirAll("redis_data", 0o755); err != nil {
				logging.Logger.Sugar().Fatalf("unable to create redis_data: %v", err)
			}
			   redisProc, err = startRedisContainer(rport)
			if err != nil {
				logging.Logger.Sugar().Fatal(err)
			}
			   // Wait for Redis, ignoring docker run process exit (extended timeout)
			   if err := waitForRedis(nil, host, rport, 60*time.Second); err != nil {
				   logging.Logger.Sugar().Fatalf("[dev-up] Redis not reachable after timeout: %v", err)
			   }
		} else {
			conf := config.RedisConf()
			if conf != "" {
				logging.Logger.Sugar().Infof("[dev-up] using redis config %s", conf)
			}
			redisArgs, err := buildRedisArgs(redisBin, conf, rport)
			if err != nil {
				logging.Logger.Sugar().Fatal(err)
			}
			if err := os.MkdirAll("redis_data", 0o755); err != nil {
				logging.Logger.Sugar().Fatalf("unable to create redis_data: %v", err)
			}
			redisProc, err = startProcess(execCommand(redisArgs[0], redisArgs[1:]...))
			if err != nil {
				logging.Logger.Sugar().Fatal(err)
			}
			   // Wait for Redis server startup (extended timeout)
			   if err := waitForRedis(redisProc.cmd, host, rport, 60*time.Second); err != nil {
				   logging.Logger.Sugar().Fatalf("[dev-up] Redis not reachable after timeout: %v", err)
			}
		}
	}
	// CTX_STORE currently supports "memvid" or "redissearch".
	// Planned hybrid and parallel modes will also depend on RediSearch.
	store := config.CTXStore()
	if store == "redissearch" {
		rdb := redis.NewClient(&redis.Options{
			Addr:        fmt.Sprintf("%s:%d", host, rport),
			Password:    os.Getenv("REDIS_PASSWORD"),
			PoolSize:    config.RedisPoolSize(),
			PoolTimeout: config.RedisPoolTimeout(),
		})
		if err := redisutil.EnsureIndex(context.Background(), rdb, "emb_idx"); err != nil {
			logging.Logger.Sugar().Errorf("[dev-up] ensure RediSearch index: %v", err)
		}
	} else {
		logging.Logger.Sugar().Infof("[dev-up] skip RediSearch check for CTX_STORE=%s", store)
	}

	// helper to start Go processes with debug enabled
	startGo := func(subCmd string, extraEnv map[string]string, args ...string) (*proc, error) {
		return startGoProcess(subCmd, extraEnv, debug, args...)
	}

	llamaLib := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH, "libllama.a")
	if _, err := os.Stat(llamaLib); err != nil {
		logging.Logger.Sugar().Fatalf("[dev-up] %s missing; run scripts/setup_llama_cpp.sh --force", llamaLib)
	}

	retrProc, err := startGo("./cmd/retriever", map[string]string{"PROM_PORT": strconv.Itoa(retrProm)})
	if err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
	if err := waitForPort(fmt.Sprintf("localhost:%d", retrPort), 15*time.Second); err != nil {
		stopProcess(retrProc)
		logging.Logger.Sugar().Fatal(err)
	}
	orchProc, err := startGo("./cmd/orchestrator", map[string]string{"PROM_PORT": strconv.Itoa(orchProm)})
	if err != nil {
		stopProcess(retrProc)
		logging.Logger.Sugar().Fatal(err)
	}
	if err := waitForPort(fmt.Sprintf("localhost:%d", orchPort), 15*time.Second); err != nil {
		stopProcess(orchProc)
		stopProcess(retrProc)
		logging.Logger.Sugar().Fatal(err)
	}
	workerProc, err := startGo("./cmd/worker_small", map[string]string{"PROM_PORT": strconv.Itoa(workerProm)})
	if err != nil {
		stopProcess(orchProc)
		stopProcess(retrProc)
		logging.Logger.Sugar().Fatal(err)
	}

	procs := []*proc{orchProc, retrProc, workerProc}
	if redisProc != nil {
		procs = append([]*proc{redisProc}, procs...)
	}
    logging.Logger.Info("[dev-up] running. Press Ctrl‑C to stop.")
    // Run a self-check once to show green status after boot
    if err := runSelfCheck(); err != nil {
        logging.Logger.Sugar().Warnf("[dev-up] self-check failed: %v", err)
    } else {
        logging.Logger.Sugar().Info("[dev-up] self-check OK: Redis, Retriever, Orchestrator reachable")
    }
	sig := make(chan os.Signal, 1)
	// Catch both Ctrl-C and SIGTERM so all child processes shut down
	// cleanly even when fluxibri is terminated via `kill` or system
	// shutdown.
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	if config.DevUpTest() != "" {
		for _, p := range procs {
			stopProcess(p)
		}
		return
	}
	<-sig
	for _, p := range procs {
		stopProcess(p)
	}
}

// runSelfCheck verifies Redis, Retriever health and Orchestrator ping.
func runSelfCheck() error {
    // Redis
    rdb := redis.NewClient(&redis.Options{Addr: config.RedisAddr(), Password: os.Getenv("REDIS_PASSWORD"), PoolSize: config.RedisPoolSize(), PoolTimeout: config.RedisPoolTimeout()})
    ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
    defer cancel()
    if err := rdb.Ping(ctx).Err(); err != nil {
        return fmt.Errorf("redis ping: %w", err)
    }
    // Retriever health
    retrAddr := os.Getenv("RETRIEVER_ADDR")
    if retrAddr == "" {
        retrAddr = fmt.Sprintf("localhost:%d", config.RetrieverPortInt())
    }
    rc, err := grpc.Dial(retrAddr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout()}))
    if err != nil {
        return fmt.Errorf("retriever dial: %w", err)
    }
    defer rc.Close()
    h := healthpb.NewHealthClient(rc)
    hc, cancelH := context.WithTimeout(context.Background(), 2*time.Second)
    resp, err := h.Check(hc, &healthpb.HealthCheckRequest{})
    cancelH()
    if err != nil || resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
        return fmt.Errorf("retriever health: %v status=%v", err, resp.GetStatus())
    }
    // Orchestrator ping
    orchAddr := fmt.Sprintf("%s:%d", viper.GetString("ORCHESTRATOR_HOST"), config.OrchestratorPortInt())
    if strings.HasPrefix(orchAddr, ":") || viper.GetString("ORCHESTRATOR_HOST") == "" {
        orchAddr = fmt.Sprintf("localhost:%d", config.OrchestratorPortInt())
    }
    oc, err := grpc.Dial(orchAddr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout()}))
    if err != nil {
        return fmt.Errorf("orchestrator dial: %w", err)
    }
    defer oc.Close()
    cl := pb.NewLLMServiceClient(oc)
    pc, cancelP := context.WithTimeout(context.Background(), 2*time.Second)
    _, err = cl.Ping(pc, &pb.PingRequest{})
    cancelP()
    if err != nil {
        return fmt.Errorf("orchestrator ping: %w", err)
    }
    fmt.Println("Self‑check OK: Redis, Retriever, Orchestrator reachable.")
    return nil
}

// runQuickUp performs the legacy 'up' steps headlessly:
// strict check -> auto-install if needed -> build & start stack (docker).
func runQuickUp(upVerbose bool) error {
    if err := runCheck(true, upVerbose); err != nil {
        if ierr := runInstall(true, upVerbose); ierr != nil {
            return fmt.Errorf("install failed: %w (check: %v)", ierr, err)
        }
        if err2 := runCheck(true, upVerbose); err2 != nil {
            return err2
        }
    }
    if !askYes("Build images and start Docker stack now? [Y/n] ") { return nil }
    // Model ensure is performed inside runInstallStack
    return runInstallStack("docker", true, false, true, false, upVerbose)
}

// runAPIServer starts the OpenAI-compatible bridge and waits for termination.
func runAPIServer() error {
    p, err := startGoProcess("./cmd/api_server", nil, false)
    if err != nil {
        return err
    }
    port := os.Getenv("API_PORT")
    if port == "" { port = "8100" }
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

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	if _, err := os.Stat(p); err == nil {
		return true
	}
	return false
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

func runDevStack(debug, dry, autoDownload, buildImages, webui, rebuildBinding bool) error {
	config.ApplyCGOEnv()
	if os.Getenv("RUN_SMOKE_TESTS") == "1" {
		env := os.Environ()
		filtered := make([]string, 0, len(env))
		for _, e := range env {
			if strings.HasPrefix(e, "RUN_SMOKE_TESTS=") {
				continue
			}
			filtered = append(filtered, e)
		}
		c := execCommand("bash", "scripts/run_smoke_tests.sh")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		c.Env = filtered
		return c.Run()
	}
	if err := config.WriteLocalEnv(); err != nil {
		return err
	}

	strict := !dry
	if err := runCheck(strict, false); err != nil {
		return err
	}

	for _, host := range []string{"https://gcr.io", "https://registry-1.docker.io"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		req, _ := http.NewRequestWithContext(ctx, http.MethodHead, host, nil)
		if _, err := http.DefaultClient.Do(req); err != nil {
			cancel()
			return fmt.Errorf("network unreachable (%s): %v", host, err)
		}
		cancel()
	}

	needEnv := func(key string) bool { return viper.GetString(key) == "" }
	envMissing := needEnv("SMALL_MODEL_PATH") || needEnv("MICRO_MODEL_PATH") || needEnv("BIG_MODEL_PATH")
	if config.FluxibriBackend() == "onnx" {
		envMissing = envMissing || needEnv("ONNX_MODEL_PATH")
	}
	if envMissing {
		c := execCommand(os.Args[0], "model", "env")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		c.Stdin = os.Stdin
		if err := c.Run(); err != nil {
			return err
		}
		if err := config.LoadAll(); err != nil {
			return err
		}
	}

	if rebuildBinding {
		cmd := execCommand("bash", "scripts/setup_llama_cpp.sh", "--arch", runtime.GOARCH, "--verbose")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}

	if buildImages {
		if _, err := exec.LookPath("docker"); err != nil {
			return fmt.Errorf("docker not found")
		}
		if err := execCommand("docker", "info").Run(); err != nil {
			return fmt.Errorf("docker daemon not running")
		}
		args := []string{"scripts/build_everything.sh"}
		if debug {
			args = append(args, "-v")
		}
		cmd := execCommand("bash", args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		env := os.Environ()
		if rebuildBinding {
			env = append(env, "REBUILD_BINDING=1")
		}
		cmd.Env = env
		if err := cmd.Run(); err != nil {
			return err
		}
	}

	if webui {
		if _, err := exec.LookPath("docker"); err == nil {
			if err := execCommand("docker", "compose", "version").Run(); err == nil {
				c := execCommand("docker", "compose", "--profile", "webui", "up", "webui")
				c.Stdout = os.Stdout
				c.Stderr = os.Stderr
				_ = c.Run()
			} else {
				goWeb := execCommand("go", "run", "./cmd/webui")
				goWeb.Stdout = os.Stdout
				goWeb.Stderr = os.Stderr
				goWeb.Env = os.Environ()
				_ = goWeb.Start()
			}
		} else {
			goWeb := execCommand("go", "run", "./cmd/webui")
			goWeb.Stdout = os.Stdout
			goWeb.Stderr = os.Stderr
			goWeb.Env = os.Environ()
			_ = goWeb.Start()
		}
	}

	if config.ModelCacheServer() {
		mc := execCommand("bash", "scripts/mount_model_cache.sh")
		mc.Stdout = os.Stdout
		mc.Stderr = os.Stderr
		_ = mc.Run()
	}

	needDownload := false
	check := func(repoVar, pathVar string) {
		if viper.GetString(repoVar) != "" && !fileExists(viper.GetString(pathVar)) {
			needDownload = true
		}
	}
	check("SMALL_MODEL_REPO", "SMALL_MODEL_PATH")
	check("MICRO_MODEL_REPO", "MICRO_MODEL_PATH")
	check("BIG_MODEL_REPO", "BIG_MODEL_PATH")
	if config.FluxibriBackend() == "onnx" {
		check("ONNX_MODEL_REPO", "ONNX_MODEL_PATH")
	}

	if needDownload {
		if autoDownload || askYes("Download models now? [y/N] ") {
			c := execCommand(os.Args[0], "model", "setup", "--download")
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			c.Stdin = os.Stdin
			if err := c.Run(); err != nil {
				return err
			}
		}
	}

	if dry {
		fmt.Println("dry run complete")
		return nil
	}

	vcmd := execCommand("go", "run", "./cmd/verify_models", "--check-architecture")
	vcmd.Stdout = os.Stdout
	vcmd.Stderr = os.Stderr
	if err := vcmd.Run(); err != nil {
		return err
	}
	logBootBar("models verified", 4, 6)

	if err := downloadGoModules(); err != nil {
		return err
	}

	docDir := config.CTXDocDir()
	needDocs := true
	if entries, err := os.ReadDir(docDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".txt") {
				needDocs = false
				break
			}
		}
	}
	if needDocs {
		_ = os.MkdirAll(docDir, 0o755)
		os.WriteFile(filepath.Join(docDir, "Intro_Fluxibri.txt"), []byte("Fluxibri flutters with local power."), 0o644)
		os.WriteFile(filepath.Join(docDir, "Usage_Tips.txt"), []byte("Keep your hummingbird's wings warm."), 0o644)
		os.WriteFile(filepath.Join(docDir, "Energy_Manifest.txt"), []byte("Fluxibri thrives on efficient energy."), 0o644)
	}

	cbuild := execCommand("go", "run", "./cmd/context_builder")
	cbuild.Env = append(os.Environ(), "CTX_ONESHOT=1")
	cbuild.Stdout = os.Stdout
	cbuild.Stderr = os.Stderr
	_ = cbuild.Run()
	logBootBar("context ready", 5, 6)

	runDevUp(debug)
	return nil
}

func runInstall(autoYes, verbose bool) error {
	// keep sudo credentials alive so later steps run without extra prompts
	if getEuid() != 0 {
		if _, err := lookPath("sudo"); err == nil {
			_ = execCommand("sudo", "-v").Run()
		}
	}

	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("brew"); err != nil {
			return fmt.Errorf("homebrew not found; install it from https://brew.sh first")
		}
		pkgs := []string{"git", "git-lfs", "go", "cmake", "pkg-config", "redis", "curl", "pre-commit"}
		brewArgs := []string{}
		if verbose {
			brewArgs = append(brewArgs, "-v")
		}
		if autoYes || askYes("Install required packages using brew? [y/N] ") {
			c := execCommand("brew", append([]string{"update"}, brewArgs...)...)
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			if err := c.Run(); err != nil {
				return fmt.Errorf("brew update failed: %w", err)
			}
			c = execCommand("brew", append([]string{"install"}, append(brewArgs, pkgs...)...)...)
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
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
			"build-essential", "cmake", "libcurl4-openssl-dev", "pkg-config", "golang-go", "git", "git-lfs", "curl", "gh", "gnupg", "redis-stack-server", "netcat-openbsd", "file", "gcc-aarch64-linux-gnu", "python3-pip", "pre-commit",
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
				fmt.Printf("▶ Adding packages.redis.io repository for Redis (%s)\n", codename)
				keyring := "/usr/share/keyrings/redis-archive-keyring.gpg"
				if _, err := os.Stat(keyring); os.IsNotExist(err) {
					c = exec.Command("bash", "-c", fmt.Sprintf("curl -fsSL https://packages.redis.io/gpg | sudo gpg --dearmor -o %s", keyring))
					c.Stdout = os.Stdout
					c.Stderr = os.Stderr
					if err := c.Run(); err != nil {
						return err
					}
				}
				listFile := "/etc/apt/sources.list.d/redis.list"
				if _, err := os.Stat(listFile); os.IsNotExist(err) {
					echoLine := fmt.Sprintf("deb [signed-by=%s] https://packages.redis.io/deb %s main", keyring, codename)
					c = exec.Command("sudo", "tee", listFile)
					c.Stdin = strings.NewReader(echoLine)
					c.Stdout = os.Stdout
					c.Stderr = os.Stderr
					if err := c.Run(); err != nil {
						return err
					}
				}
				c = aptCmd("update", "-y")
				c.Stdout = os.Stdout
				c.Stderr = os.Stderr
				if err := c.Run(); err != nil {
					return fmt.Errorf("apt update failed: %w", err)
				}
			}
			c = aptCmd(updateArgs...)

			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			if err := c.Run(); err != nil {
				return fmt.Errorf("apt update failed: %w", err)
			}
			check := execCommand("apt-cache", "show", "redis-stack-server")
			if err := check.Run(); err != nil {
				return fmt.Errorf("redis-stack-server package missing: %w", err)
			}
			args := append(installArgs, pkgs...)
			c = aptCmd(args...)
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			c.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
			if err := c.Run(); err != nil {
				return fmt.Errorf("apt install failed: %w", err)
			}
			if _, err := lookPath("docker"); err == nil {
				user := os.Getenv("SUDO_USER")
				if user == "" {
					user = os.Getenv("USER")
				}
				groupOut, err := exec.Command("id", "-nG", user).Output()
				if err == nil && !strings.Contains(string(groupOut), "docker") {
					fmt.Printf("▶ Adding %s to docker group\n", user)
					_ = exec.Command("sudo", "usermod", "-aG", "docker", user).Run()
					fmt.Println("ℹ️  Please log out and back in for group changes to take effect")
					infoCmd := exec.Command("docker", "info")
					if out, err := infoCmd.CombinedOutput(); err != nil && bytes.Contains(out, []byte("permission denied")) {
						fmt.Println("ℹ️  Docker still denies access. Run `newgrp docker` or re-login.")
						if _, err := exec.LookPath("newgrp"); err == nil {
							_ = exec.Command("newgrp", "docker", "-c", "docker info >/dev/null").Run()
						}
					}
				}
				if runtime.GOOS == "linux" {
					if _, err := lookPath("systemctl"); err == nil {
						if err := exec.Command("sudo", "systemctl", "is-active", "--quiet", "docker").Run(); err != nil {
							fmt.Println("▶ Starting Docker")
							_ = exec.Command("sudo", "systemctl", "start", "docker").Run()
						}
					} else {
						fmt.Println("⚠️  systemctl not found; ensure Docker is running")
					}
				} else {
					fmt.Println("ℹ️  Please start Docker manually - systemctl not available on", runtime.GOOS)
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
		tar := os.Getenv("GO_TAR")
		if tar == "" {
			tar = fmt.Sprintf("go%s.%s-%s.tar.gz", reqGo, runtime.GOOS, runtime.GOARCH)
		}
		sc := execCommand("bash", "scripts/install_go_local.sh", tar)
		sc.Stdout = os.Stdout
		sc.Stderr = os.Stderr
		if err := sc.Run(); err != nil {
			return err
		}
	}
	return nil
}

func RunE() error {
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	needsEnv := map[string]bool{
		"devstack":       true,
		"dev-up":         true,
		"worker":         true,
		"runner":         true,
		"worker_small":   true,
		"worker_micro":   true,
		"worker_big":     true,
		"worker_batcher": true,
	}
	skipEnv := map[string]bool{
		"env-info":   true,
		"completion": true,
		"logs":       true,
	}

	if needsEnv[cmd] {
		if err := config.LoadAll(); err != nil {
			return err
		}
		config.ApplyCGOEnv()
	} else if skipEnv[cmd] {
		// skip environment loading completely
	}

	level := os.Getenv("LOG_LEVEL")
	if level == "" {
		level = "info"
	}
	file := os.Getenv("LOG_FILE")
	if file == "" {
		file = "logs/fluxi.log"
	}
	format := os.Getenv("LOG_FORMAT")
	if format == "" {
		format = "console"
	}
	if err := logging.InitWithFileFormat(level, file, format); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Logger.Sync()
	// Cobra CLI-Setup
	var rootCmd = &cobra.Command{Use: "fluxibri", Short: "Fluxibri CLI utilities"}
	rootCmd.CompletionOptions.DisableDefaultCmd = true
	var quiet bool
	rootCmd.PersistentFlags().BoolVarP(&quiet, "quiet", "q", false, "suppress progress output")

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
	rootCmd.AddCommand(completionCmd)
	debugEnv := os.Getenv("FLUXIBRI_DEBUG") != ""
	var debug bool
    var devUpBackend string
    var devUpCmd = &cobra.Command{
        Use:   "dev-up",
        Short: "Start Redis and worker processes",
        Run: func(cmd *cobra.Command, args []string) {
            if devUpBackend != "" {
                os.Setenv("FLUXIBRI_BACKEND", devUpBackend)
            }
            runDevUp(debug)
        },
    }
    devUpCmd.Flags().BoolVar(&debug, "debug", debugEnv, "enable debug output")
    devUpCmd.Flags().StringVar(&devUpBackend, "backend", "", "override backend for workers (e.g., bitnet, llama)")
    rootCmd.AddCommand(devUpCmd)

    var devstackDebug bool
    var devstackBackend string
	var dryRun bool
	var autoDownload bool
	var buildImages bool
	var webui bool
	var rebuildBinding bool
    var devStackCmd = &cobra.Command{
        Use:   "devstack",
        Short: "Run prerequisite checks and start the dev stack",
        RunE: func(cmd *cobra.Command, args []string) error {
            if devstackBackend != "" {
                os.Setenv("FLUXIBRI_BACKEND", devstackBackend)
            }
            return runDevStack(devstackDebug, dryRun, autoDownload, buildImages, webui, rebuildBinding)
        },
    }
	devStackCmd.Flags().BoolVar(&devstackDebug, "debug", debugEnv, "enable debug output")
	devStackCmd.Flags().BoolVar(&dryRun, "dry-run", false, "verify without starting")
	devStackCmd.Flags().BoolVar(&autoDownload, "auto-download", false, "download missing models without prompting")
	devStackCmd.Flags().BoolVar(&buildImages, "build-images", false, "build container images before startup")
	devStackCmd.Flags().BoolVar(&buildImages, "build", false, "build container images before startup")
    devStackCmd.Flags().BoolVar(&webui, "webui", false, "start web UI service")
    devStackCmd.Flags().BoolVar(&rebuildBinding, "rebuild-binding", false, "force rebuild of libllama.a")
    devStackCmd.Flags().StringVar(&devstackBackend, "backend", "", "override backend for workers (e.g., bitnet, llama)")
    rootCmd.AddCommand(devStackCmd)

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

	// build wraps scripts/build_everything.sh for a Go-native entrypoint
	buildCmd := buildCmd()
	rootCmd.AddCommand(buildCmd)

	rootCmd.AddCommand(builderCmd())

	var envInfoCmd = &cobra.Command{
		Use:   "env-info",
		Short: "Print environment details",
		Run:   runEnvInfo,
	}
	rootCmd.AddCommand(envInfoCmd)

	// bootstrap-worker replicates scripts/bootstrap_worker_node.sh
	rootCmd.AddCommand(bootstrapWorkerCmd())

	var logsCmd = &cobra.Command{
		Use:   "logs",
		Short: "Stream orchestrator, worker and retriever logs",
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := exec.LookPath("docker"); err == nil {
				c := execCommand("docker", "compose", "-f", "deploy/compose/docker-compose.yml", "logs", "-f", "orchestrator", "worker_small", "retriever")
				c.Stdout = os.Stdout
				c.Stderr = os.Stderr
				return c.Run()
			}
			if _, err := exec.LookPath("journalctl"); err == nil {
				c := execCommand("journalctl", "-f", "-u", "orchestrator.service", "-u", "worker_small.service", "-u", "retriever.service")
				c.Stdout = os.Stdout
				c.Stderr = os.Stderr
				return c.Run()
			}
			return fmt.Errorf("neither docker compose nor systemd available")
		},
	}
	rootCmd.AddCommand(logsCmd)

	var cleanupCmd = &cobra.Command{
		Use:   "cleanup",
		Short: "Clean up Docker resources",
		RunE:  runCleanup,
	}
	cleanupCmd.Flags().BoolVarP(&cleanForce, "force", "f", false, "skip confirmation prompts")
	cleanupCmd.Flags().BoolVar(&cleanPruneVol, "prune-volumes", false, "remove unused volumes")
	cleanupCmd.Flags().StringSliceVar(&cleanProfiles, "profile", nil, "docker compose profile to clean")
	cleanupCmd.Flags().BoolVar(&cleanPruneBuild, "prune-builder", false, "remove BuildKit cache")
	cleanupCmd.Flags().BoolVar(&cleanSkipPrune, "skip-prune", false, "skip docker system prune")
	cleanupCmd.Flags().BoolVar(&cleanResetDaemon, "reset-daemon", false, "wipe Docker data dir and restart")
	cleanupCmd.Flags().BoolVarP(&cleanVerbose, "verbose", "v", false, "print docker commands")
	rootCmd.AddCommand(cleanupCmd)

	// ask command
    var askTranslate bool
    var askTimeout int
    askCmd := &cobra.Command{Use: "ask", Short: "Ask the orchestrator a question", Args: cobra.ExactArgs(1),
        RunE: func(cmd *cobra.Command, args []string) error {
            addr := fmt.Sprintf("%s:%d", viper.GetString("ORCHESTRATOR_HOST"), config.OrchestratorPortInt())
            if viper.GetString("ORCHESTRATOR_HOST") == "" {
                addr = fmt.Sprintf("localhost:%d", config.OrchestratorPortInt())
            }
            conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout()}))
            if err != nil {
                return err
            }
            defer conn.Close()
            client := pb.NewLLMServiceClient(conn)
            ctx := context.Background()
            if askTimeout > 0 {
                var cancel context.CancelFunc
                ctx, cancel = context.WithTimeout(ctx, time.Duration(askTimeout)*time.Second)
                defer cancel()
            }
            resp, err := client.Generate(ctx, &pb.GenerateRequest{Prompt: args[0], Translate: askTranslate})
            if err != nil {
                return err
            }
            fmt.Println(strings.TrimSpace(resp.GetOutputText()))
            return nil
        }}
    askCmd.Flags().BoolVar(&askTranslate, "translate", false, "translate prompt to English as fallback")
    askCmd.Flags().IntVar(&askTimeout, "timeout", 60, "timeout in seconds")
    rootCmd.AddCommand(askCmd)

    // self-check command
    selfCheckCmd := &cobra.Command{Use: "self-check", Short: "Verify Redis, Retriever and Orchestrator health",
        RunE: func(cmd *cobra.Command, args []string) error { return runSelfCheck() }}
	rootCmd.AddCommand(selfCheckCmd)

	// energy set-mode command
	var energyMode string
	energyCmd := &cobra.Command{Use: "energy", Short: "Energy policy helpers"}
	setModeCmd := &cobra.Command{Use: "mode", Short: "Set orchestrator energy mode (eco|balanced|performance)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if energyMode == "" {
				return fmt.Errorf("--mode required (eco|balanced|performance)")
			}
			addr := fmt.Sprintf("%s:%d", viper.GetString("ORCHESTRATOR_HOST"), config.OrchestratorPortInt())
			if viper.GetString("ORCHESTRATOR_HOST") == "" {
				addr = fmt.Sprintf("localhost:%d", config.OrchestratorPortInt())
			}
			conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout()}))
			if err != nil {
				return err
			}
			defer conn.Close()
			client := pb.NewLLMServiceClient(conn)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, err = client.SetEnergyMode(ctx, &pb.SetEnergyModeRequest{Mode: energyMode})
			if err != nil {
				return err
			}
			fmt.Println("Energy mode set to:", energyMode)
			return nil
		}}
	setModeCmd.Flags().StringVar(&energyMode, "mode", "", "eco|balanced|performance")
	energyCmd.AddCommand(setModeCmd)
	rootCmd.AddCommand(energyCmd)

	// Wake-on-LAN helper
	var wolMAC, wolIP string
	wolCmd := &cobra.Command{Use: "wol", Short: "Wake a worker via orchestrator (magic packet)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if wolMAC == "" || wolIP == "" {
				return fmt.Errorf("--mac and --ip required")
			}
			addr := fmt.Sprintf("%s:%d", viper.GetString("ORCHESTRATOR_HOST"), config.OrchestratorPortInt())
			if viper.GetString("ORCHESTRATOR_HOST") == "" {
				addr = fmt.Sprintf("localhost:%d", config.OrchestratorPortInt())
			}
			conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout()}))
			if err != nil {
				return err
			}
			defer conn.Close()
			client := pb.NewLLMServiceClient(conn)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			resp, err := client.WakeWorker(ctx, &pb.WakeWorkerRequest{Mac: wolMAC, Ip: wolIP})
			if err != nil {
				return err
			}
			if resp.GetAwake() {
				fmt.Println("Wake-on-LAN sent successfully")
			} else {
				fmt.Println("Wake-on-LAN may have failed")
			}
			return nil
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
			prompt := args[0]
			addr := os.Getenv("ORCHESTRATOR_ADDR")
			if addr == "" {
				host := os.Getenv("ORCHESTRATOR_HOST")
				if host == "" {
					host = "localhost"
				}
				port := os.Getenv("ORCHESTRATOR_GRPC_PORT")
				if port == "" {
					port = "9000"
				}
				addr = host + ":" + port
			}
			keep := keepalive.ClientParameters{Time: 5 * time.Minute, Timeout: 20 * time.Second}
			opts := []grpc.DialOption{
				grpc.WithTransportCredentials(insecure.NewCredentials()),
				grpc.WithKeepaliveParams(keep),
			}
			if logging.GRPCEnabled() {
				opts = append(opts,
					grpc.WithUnaryInterceptor(logging.UnaryClientInterceptor),
					grpc.WithStreamInterceptor(logging.StreamClientInterceptor),
				)
			}
			conn, err := grpc.Dial(addr, opts...)
			if err != nil {
				return err
			}
			defer conn.Close()
			client := pb.NewLLMServiceClient(conn)
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			req := &pb.GenerateRequest{Prompt: prompt, Translate: translateQuery}
			if stream {
				s, err := client.GenerateStream(ctx, req)
				if err != nil {
					return err
				}
				for {
					res, err := s.Recv()
					if err != nil {
						return err
					}
					fmt.Print(res.GetOutputText())
					if res.GetEos() {
						fmt.Println()
						break
					}
				}
				return nil
			}
			res, err := client.Generate(ctx, req)
			if err != nil {
				return err
			}
			fmt.Println(res.GetOutputText())
			return nil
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
			var progressFn func(int64, int64)
			if !quiet {
				progressFn = func(n, total int64) {
					if total > 0 {
						pct := int(float64(n) * 100 / float64(total))
						_, _ = fmt.Fprintf(os.Stdout, "\r%3d%%", pct)
						if n >= total {
							fmt.Println()
						}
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
	pullCmd.Flags().StringVar(&registry, "registry", os.Getenv("MODEL_REGISTRY"), "model registry base URL")
	pullCmd.Flags().BoolVar(&checkHeader, "verify-header", false, "validate GGUF header")
	rootCmd.AddCommand(pullCmd)

	modelCmd := &cobra.Command{Use: "model", Short: "Manage GGUF models"}
	modelDir := config.ModelCacheDir()
	modelPull := &cobra.Command{
		Use:   "pull [id]",
		Short: "Download model from HuggingFace or URL",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			info, err := model.Pull(cmd.Context(), args[0], modelDir)
			if err != nil {
				return err
			}
			fmt.Printf("%s %s\n", info.File, info.SHA256)
			return nil
		},
	}
	modelList := &cobra.Command{
		Use:   "list",
		Short: "List downloaded models",
		RunE: func(cmd *cobra.Command, args []string) error {
			infos, err := model.List(modelDir)
			if err != nil {
				return err
			}
			for _, i := range infos {
				fmt.Printf("%s %s\n", i.File, i.SHA256)
			}
			return nil
		},
	}
	modelRemove := &cobra.Command{
		Use:   "remove [file]",
		Short: "Remove model file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return model.Remove(modelDir, args[0])
		},
	}

	// model ensure: ensure env-configured models exist locally (download if needed)
	var ensureVerify bool
	modelEnsure := &cobra.Command{
		Use:   "ensure",
		Short: "Ensure models from .env or MODELS_FILE exist locally",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil { return err }
			mods, err := modelupdate.Load()
			if err != nil { return err }
			if len(mods) == 0 { return fmt.Errorf("no models configured; set SMALL_MODEL_REPO/BIG_MODEL_REPO or MODELS_FILE") }
			sts := modelupdate.EnsureAll(mods, viper.GetString("MODEL_REGISTRY"), ensureVerify || viper.GetBool("VERIFY_MODEL_HEADER"))
			failed := []string{}
			for p, st := range sts {
				if st.Error != "" { failed = append(failed, fmt.Sprintf("%s: %s", p, st.Error)) }
			}
			if len(failed) > 0 { return fmt.Errorf("model ensure failed:\n%s", strings.Join(failed, "\n")) }
			return nil
		},
	}
	modelEnsure.Flags().BoolVar(&ensureVerify, "verify-header", false, "validate GGUF headers of existing/downloaded models")
	var envDownload bool
	modelEnv := &cobra.Command{
		Use:   "env",
		Short: "Manage models defined in .env (use --download to fetch)",
		RunE: func(cmd *cobra.Command, args []string) error {
			extraArgs := []string{}
			if envDownload {
				extraArgs = append(extraArgs, "--download")
			}
			p, err := startGoProcess("./cmd/download_models_env", nil, debug, extraArgs...)
			if err != nil {
				return err
			}
			return <-p.done
		},
	}
	modelEnv.Flags().BoolVar(&envDownload, "download", false, "download configured weights")
	var setupDownload bool
	modelSetup := &cobra.Command{
		Use:   "setup",
		Short: "Run interactive setup and optionally fetch weights",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := startGoProcess("./cmd/model_setup", nil, debug)
			if err != nil {
				return err
			}
			if err := <-p.done; err != nil {
				return err
			}
			if !setupDownload {
				return nil
			}
			p, err = startGoProcess("./cmd/download_models_env", nil, debug)
			if err != nil {
				return err
			}
			return <-p.done
		},
	}
	modelSetup.Flags().BoolVar(&setupDownload, "download", false, "download models after setup")
	modelCmd.AddCommand(modelPull, modelList, modelRemove, modelEnv, modelSetup, modelEnsure)
	rootCmd.AddCommand(modelCmd)

    // up command: TUI picker by default; non-interactive fallback keeps old behavior
    var upVerbose bool
    var upNonInteractive bool
    upCmd := &cobra.Command{Use: "up", Short: "Install prerequisites, ensure models, build & start stack (TUI)",
        RunE: func(cmd *cobra.Command, args []string) error {
            if !upNonInteractive {
                if choice, err := runUpTUI(); err != nil {
                    return err
                } else if choice != actionNone {
                    switch choice {
                    case actionQuickUp:
                        return runQuickUp(upVerbose)
                    case actionDevStack:
                        // defaults: debug=false, dry=false, autoDownload=false, buildImages=false, webui=false, rebuildBinding=false
                        return runDevStack(false, false, false, false, false, false)
                    case actionAPIServer:
                        return runAPIServer()
                    case actionSelfCheck:
                        return runSelfCheck()
                    case actionExit:
                        return nil
                    }
                }
            }
            // Non-interactive fallback performs the previous up logic
            return runQuickUp(upVerbose)
        },
    }
    upCmd.Flags().BoolVarP(&upVerbose, "verbose", "v", false, "verbose output")
    upCmd.Flags().BoolVar(&upNonInteractive, "non-interactive", false, "disable TUI and run headless")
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
			port := os.Getenv("API_PORT")
			if port == "" {
				port = "8100"
			}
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
			port := os.Getenv("API_PORT")
			if port == "" {
				port = "8100"
			}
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
				scanner := bufio.NewScanner(resp.Body)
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

func main() {
	if err := RunE(); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}

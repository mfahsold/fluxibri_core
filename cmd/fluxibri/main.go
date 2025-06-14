package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/spf13/cobra"
)

type proc struct {
	cmd  *exec.Cmd
	done chan error
}

func runPython(args ...string) {
	py := "python3"
	if _, err := exec.LookPath(py); err != nil {
		py = "python"
	}
	cmd := exec.Command(py, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		log.Fatalf("%s: %v", py, err)
	}
}

func startProcess(cmd *exec.Cmd) (*proc, error) {

	// startProcess runs cmd and waits for its completion. runDevUp may
	// supply a custom environment via cmd.Env, so we only set a default
	// when no variables are configured.

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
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

func isPortFree(port int) bool {
	l, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func findFreePort() int {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		return 0
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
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

func waitForRedis(cmd *exec.Cmd, host string, port int, timeout time.Duration) error {
	rdb := redis.NewClient(&redis.Options{Addr: fmt.Sprintf("%s:%d", host, port)})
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
			log.Printf("[dev-up] Redis ready")
			if mkErr := os.MkdirAll("redis_data", 0o755); mkErr != nil {
				log.Printf("[dev-up] could not create redis_data: %v", mkErr)
			}
			return nil
		}
		if time.Now().After(deadline) {
			if cmd != nil && processAlive(cmd) {
				_ = cmd.Process.Kill()
			}
			return errors.New("Redis not reachable on localhost")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func runDevUp(skipTests bool) {
	promPort := 8000
	if v := os.Getenv("PROM_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			promPort = p
		}
	}
	if !isPortFree(promPort) {
		promPort = findFreePort()
	}
	os.Setenv("PROM_PORT", strconv.Itoa(promPort))

	log.Printf("[dev-up] Prometheus exporter on port %d", promPort)

	if _, err := exec.LookPath("go"); err != nil {
		log.Fatal("'go' not found in PATH; install Go or adjust your PATH")
	}

	if !skipTests {
		python := "python3"
		if _, err := exec.LookPath(python); err != nil {
			python = "python"
		}
		tcmd := exec.Command(python, "-m", "pytest", "-q")
		tcmd.Env = os.Environ()
		out, err := tcmd.CombinedOutput()
		os.WriteFile("logs/tests.log", out, 0o644)
		if err == nil && len(out) > 0 {
			lines := bytes.Split(bytes.TrimSpace(out), []byte("\n"))
			log.Printf("[dev-up] tests: %s", string(lines[len(lines)-1]))
		}
	}

	var redisProc *proc
	skipRedis, _ := strconv.ParseBool(os.Getenv("REDIS_SKIP_START"))
	host := os.Getenv("REDIS_HOST")
	if host == "" {
		host = "localhost"
	}
	rport, err := strconv.Atoi(os.Getenv("REDIS_PORT"))
	if err != nil || rport == 0 {
		rport = 6379
	}
	useFreePort := os.Getenv("REDIS_AUTO_PORT") != ""
	if !skipRedis && !isPortFree(rport) {
		if useFreePort {
			old := rport
			rport = findFreePort()
			os.Setenv("REDIS_PORT", strconv.Itoa(rport))
			log.Printf("[dev-up] redis port %d busy, using %d", old, rport)
		} else {
			log.Printf("[dev-up] port %d already in use; assuming external Redis", rport)
			skipRedis = true
		}
	}
	if skipRedis {
		log.Printf("[dev-up] skipping redis-server startup; waiting for %s:%d", host, rport)
		if err := waitForRedis(nil, host, rport, 5*time.Second); err != nil {
			log.Fatal(err)
		}
	} else {
		redisBin := os.Getenv("REDIS_SERVER_BIN")
		if redisBin == "" {
			redisBin = "redis-server"
		}
		redisArgs := []string{redisBin}
		if conf := os.Getenv("REDIS_CONF"); conf != "" {
			if _, err := os.Stat(conf); err != nil {
				log.Fatalf("Redis config '%s' not found", conf)
			}
			log.Printf("[dev-up] using redis config %s", conf)
			redisArgs = append(redisArgs, conf)
		}

		var err error
		redisProc, err = startProcess(exec.Command(redisArgs[0], redisArgs[1:]...))
		if err != nil {
			log.Fatal(err)
		}
		if err := waitForRedis(redisProc.cmd, host, rport, 5*time.Second); err != nil {
			log.Fatal(err)
		}
	}

	env := os.Environ()
	env = append(env, fmt.Sprintf("RETRIEVER_ADDR=%s", "localhost:9001"))

	stopAll := func(procs ...*proc) {
		for _, p := range procs {
			stopProcess(p)
		}
	}

	orchProc, err := startProcess(&exec.Cmd{Path: "go", Args: []string{"go", "run", "./cmd/orchestrator"}, Env: env})
	if err != nil {
		stopAll(redisProc)
		log.Fatal(err)
	}
	retrProc, err := startProcess(&exec.Cmd{Path: "go", Args: []string{"go", "run", "./cmd/retriever"}, Env: env})
	if err != nil {
		stopAll(redisProc, orchProc)
		log.Fatal(err)
	}
	workerProc, err := startProcess(&exec.Cmd{Path: "go", Args: []string{"go", "run", "./cmd/worker_small"}, Env: env})
	if err != nil {
		stopAll(redisProc, orchProc, retrProc)
		log.Fatal(err)
	}

	procs := []*proc{orchProc, retrProc, workerProc}
	if redisProc != nil {
		procs = append([]*proc{redisProc}, procs...)
	}
	log.Println("[dev-up] running. Press Ctrl-C to stop.")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	for {
		select {
		case <-sig:
			for _, p := range procs {
				if processAlive(p.cmd) {
					_ = p.cmd.Process.Signal(syscall.SIGTERM)
				}
			}
			return
		case <-func() <-chan error {
			if redisProc != nil {
				return redisProc.done
			}
			return nil
		}():
			if redisProc != nil {
				log.Println("redis exited")
				for _, p := range procs {
					if processAlive(p.cmd) {
						_ = p.cmd.Process.Kill()
					}
				}
				return
			}
		case <-orchProc.done:
			for _, p := range procs {
				if processAlive(p.cmd) {
					_ = p.cmd.Process.Kill()
				}
			}
			return
		case <-retrProc.done:
			for _, p := range procs {
				if processAlive(p.cmd) {
					_ = p.cmd.Process.Kill()
				}
			}
			return
		case <-workerProc.done:
			for _, p := range procs {
				if processAlive(p.cmd) {
					_ = p.cmd.Process.Kill()
				}
			}
			return
		}
	}
}

func main() {
	var rootCmd = &cobra.Command{Use: "fluxibri", Short: "Fluxibri CLI utilities"}

	var skipTests bool
	var devUpCmd = &cobra.Command{
		Use:   "dev-up",
		Short: "Start Redis and worker processes",
		Run: func(cmd *cobra.Command, args []string) {
			runDevUp(skipTests)
		},
	}
	devUpCmd.Flags().BoolVar(&skipTests, "skip-tests", false, "skip running pytest on startup")

	var (
		force        bool
		pruneVolume  bool
		pruneBuilder bool
		resetDaemon  bool
		profiles     []string
	)
	var cleanupCmd = &cobra.Command{
		Use:   "cleanup",
		Short: "Remove containers and prune Docker resources",
		Run: func(cmd *cobra.Command, args []string) {
			execArgs := []string{"scripts/cleanup_env.py"}
			if force {
				execArgs = append(execArgs, "--force")
			}
			if pruneVolume {
				execArgs = append(execArgs, "--prune-volumes")
			}
			if pruneBuilder {
				execArgs = append(execArgs, "--prune-builder")
			}
			if resetDaemon {
				execArgs = append(execArgs, "--reset-daemon")
			}
			for _, p := range profiles {
				execArgs = append(execArgs, "--profile", p)
			}
			runPython(execArgs...)
		},
	}
	cleanupCmd.Flags().BoolVarP(&force, "force", "f", false, "skip confirmation prompts")
	cleanupCmd.Flags().BoolVar(&pruneVolume, "prune-volumes", false, "also prune unused volumes")
	cleanupCmd.Flags().BoolVar(&pruneBuilder, "prune-builder", false, "remove BuildKit cache too")
	cleanupCmd.Flags().BoolVar(&resetDaemon, "reset-daemon", false, "wipe Docker data directory")
	cleanupCmd.Flags().StringSliceVar(&profiles, "profile", nil, "docker compose profile to clean")

	var stream bool
	var workshopCmd = &cobra.Command{
		Use:   "workshop",
		Short: "Run naming workshop demo",
		Run: func(cmd *cobra.Command, args []string) {
			execArgs := []string{"-m", "fluxibri.workshop"}
			if stream {
				execArgs = append(execArgs, "--stream")
			}
			runPython(execArgs...)
		},
	}
	workshopCmd.Flags().BoolVar(&stream, "stream", false, "stream token output")

	rootCmd.AddCommand(devUpCmd, cleanupCmd, workshopCmd)

	if err := rootCmd.Execute(); err != nil {
		log.Fatal(err)
	}
}

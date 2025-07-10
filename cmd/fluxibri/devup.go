package main

import (
	"fmt"
	"log"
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
	"github.com/spf13/cobra"
)

func runDevUp(debug bool) {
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
	orchProm := findFreePort()
	retrProm := findFreePort()
	workerProm := findFreePort()
	log.Printf("[dev-up] orchestrator metrics on port %d", orchProm)
	log.Printf("[dev-up] retriever metrics on port %d", retrProm)
	log.Printf("[dev-up] worker metrics on port %d", workerProm)

	orchPort := 9000
	if v := os.Getenv("ORCHESTRATOR_GRPC_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			orchPort = p
		}
	}
	if !isPortFree(orchPort) {
		orchPort = findFreePort()
	}
	os.Setenv("ORCHESTRATOR_GRPC_PORT", strconv.Itoa(orchPort))
	log.Printf("[dev-up] orchestrator gRPC on port %d", orchPort)

	retrPort := 9001
	if v := os.Getenv("RETRIEVER_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			retrPort = p
		}
	}
	if !isPortFree(retrPort) {
		retrPort = findFreePort()
	}
	os.Setenv("RETRIEVER_PORT", strconv.Itoa(retrPort))
	os.Setenv("RETRIEVER_ADDR", fmt.Sprintf("localhost:%d", retrPort))
	log.Printf("[dev-up] retriever on port %d", retrPort)

	goBin, err := exec.LookPath("go")
	if err != nil {
		log.Fatal("'go' not found in PATH; install Go or adjust your PATH")
	}
	log.Printf("[dev-up] using go binary at %s", goBin)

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
	forceFree := os.Getenv("REDIS_FORCE_FREE") != ""
	if !skipRedis && !isPortFree(rport) {
		if useFreePort {
			old := rport
			rport = findFreePort()
			os.Setenv("REDIS_PORT", strconv.Itoa(rport))
			log.Printf("[dev-up] redis port %d busy, using %d", old, rport)
		} else if forceFree {
			log.Printf("[dev-up] freeing busy redis port %d", rport)
			if err := freePort(rport); err != nil {
				log.Printf("[dev-up] unable to free redis port %d: %v", rport, err)
				skipRedis = true
			}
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
			if _, err := exec.LookPath("redis-stack-server"); err == nil {
				redisBin = "redis-stack-server"
			} else {
				redisBin = "redis-server"
			}
		}
		conf := os.Getenv("REDIS_CONF")
		if conf != "" {
			log.Printf("[dev-up] using redis config %s", conf)
		}
		redisArgs, err := buildRedisArgs(redisBin, conf, rport)
		if err != nil {
			log.Fatal(err)
		}

		if err := os.MkdirAll("redis_data", 0o755); err != nil {
			log.Fatalf("unable to create redis_data: %v", err)
		}

		redisProc, err = startProcess(execCommand(redisArgs[0], redisArgs[1:]...))
		if err != nil {
			log.Fatal(err)
		}
		if err := waitForRedis(redisProc.cmd, host, rport, 5*time.Second); err != nil {
			log.Fatal(err)
		}
	}
	store := strings.ToLower(os.Getenv("CTX_STORE"))
	needsRS := store == "redissearch"
	if needsRS {
		if err := waitForRediSearch(host, rport, 3*time.Second); err != nil {
			log.Printf("[dev-up] %v", err)
		} else {
			if p, err := startGoProcess("./cmd/setup_rs_index", map[string]string{
				"REDIS_RS_HOST": host,
				"REDIS_RS_PORT": strconv.Itoa(rport),
			}, debug); err == nil {
				if err := <-p.done; err != nil {
					log.Printf("[dev-up] ensure RediSearch index: %v", err)
				}
			} else {
				log.Printf("[dev-up] setup_rs_index: %v", err)
			}
		}
	} else {
		log.Printf("[dev-up] skip RediSearch check for CTX_STORE=%s", store)
	}

	startGo := func(subCmd string, extraEnv map[string]string, args ...string) (*proc, error) {
		return startGoProcess(subCmd, extraEnv, debug, args...)
	}

	retrProc, err := startGo("./cmd/retriever", map[string]string{"PROM_PORT": strconv.Itoa(retrProm)})
	if err != nil {
		log.Fatal(err)
	}
	if err := waitForPort(fmt.Sprintf("localhost:%d", retrPort), 15*time.Second); err != nil {
		stopProcess(retrProc)
		log.Fatal(err)
	}
	orchProc, err := startGo("./cmd/orchestrator", map[string]string{"PROM_PORT": strconv.Itoa(orchProm)})
	if err != nil {
		stopProcess(retrProc)
		log.Fatal(err)
	}
	if err := waitForPort(fmt.Sprintf("localhost:%d", orchPort), 15*time.Second); err != nil {
		stopProcess(orchProc)
		stopProcess(retrProc)
		log.Fatal(err)
	}
	workerProc, err := startGo("./cmd/worker_small", map[string]string{"PROM_PORT": strconv.Itoa(workerProm)})
	if err != nil {
		stopProcess(orchProc)
		stopProcess(retrProc)
		log.Fatal(err)
	}

	procs := []*proc{orchProc, retrProc, workerProc}
	if redisProc != nil {
		procs = append([]*proc{redisProc}, procs...)
	}
	log.Println("[dev-up] running. Press Ctrl‑C to stop.")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	if os.Getenv("DEVUP_TEST") != "" {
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

func runDevStack(debug, dry, autoDownload, buildImages, webui, rebuildBinding bool) error {
	if err := config.LoadAll(); err != nil {
		return err
	}
	config.ApplyCGOEnv()
	if err := config.WriteLocalEnv(); err != nil {
		return err
	}

	if err := runCheck(true, false); err != nil {
		return err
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

	if os.Getenv("MODEL_CACHE_SERVER") != "" {
		mc := execCommand("bash", "scripts/mount_model_cache.sh")
		mc.Stdout = os.Stdout
		mc.Stderr = os.Stderr
		_ = mc.Run()
	}

	needDownload := false
	check := func(repoVar, pathVar string) {
		if os.Getenv(repoVar) != "" && !fileExists(os.Getenv(pathVar)) {
			needDownload = true
		}
	}
	check("SMALL_MODEL_REPO", "SMALL_MODEL_PATH")
	check("MICRO_MODEL_REPO", "MICRO_MODEL_PATH")
	check("BIG_MODEL_REPO", "BIG_MODEL_PATH")
	if os.Getenv("FLUXIBRI_BACKEND") == "onnx" {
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

	vcmd := execCommand("go", "run", "./cmd/verify_models", "--check-architecture")
	vcmd.Stdout = os.Stdout
	vcmd.Stderr = os.Stderr
	if err := vcmd.Run(); err != nil {
		return err
	}

	modDir := modulesDirectory()
	if _, err := os.Stat(filepath.Join(modDir, "redisearch.so")); err != nil {
		scmd := execCommand("bash", "scripts/setup_redisearch.sh")
		scmd.Stdout = os.Stdout
		scmd.Stderr = os.Stderr
		_ = scmd.Run()
	}

	docDir := os.Getenv("CTX_DOC_DIR")
	if docDir == "" {
		docDir = "context_builder/documents"
	}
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

	if dry {
		fmt.Println("dry run complete")
		return nil
	}

	runDevUp(debug)
	return nil
}

func newDevUpCmd(debug *bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dev-up",
		Short: "Start Redis and worker processes",
		Run: func(cmd *cobra.Command, args []string) {
			runDevUp(*debug)
		},
	}
	cmd.Flags().BoolVar(debug, "debug", envBool("FLUXIBRI_DEBUG", false), "enable debug output")
	return cmd
}

func newDevStackCmd(debug *bool) *cobra.Command {
	var devstackDebug bool
	var dryRun bool
	var autoDownload bool
	var buildImages bool
	var webui bool
	var rebuildBinding bool
	cmd := &cobra.Command{
		Use:   "devstack",
		Short: "Run prerequisite checks and start the dev stack",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevStack(devstackDebug, dryRun, autoDownload, buildImages, webui, rebuildBinding)
		},
	}
	cmd.Flags().BoolVar(&devstackDebug, "debug", envBool("FLUXIBRI_DEBUG", false), "enable debug output")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "verify without starting")
	cmd.Flags().BoolVar(&autoDownload, "auto-download", false, "download missing models without prompting")
	cmd.Flags().BoolVar(&buildImages, "build-images", false, "build container images before startup")
	cmd.Flags().BoolVar(&buildImages, "build", false, "build container images before startup")
	cmd.Flags().BoolVar(&webui, "webui", false, "start web UI service")
	cmd.Flags().BoolVar(&rebuildBinding, "rebuild-binding", false, "force rebuild of libllama.a")
	return cmd
}

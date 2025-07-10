package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
)

var execCommand = exec.Command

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

func freePort(port int) error {
	if isPortFree(port) {
		return nil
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
		return errors.New("neither fuser nor lsof found")
	}
	for i := 0; i < 20; i++ {
		if isPortFree(port) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("port still busy after kill attempt")
}

func modulesDirectory() string {
	dir := os.Getenv("REDIS_MODULES_DIR")
	if dir == "" {
		dir = "/usr/lib/redis/modules"
	}
	if !filepath.IsAbs(dir) {
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
	}
	return dir
}

func envBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func buildRedisArgs(bin, conf string, port int) ([]string, error) {
	args := []string{bin}
	if conf != "" {
		if _, err := os.Stat(conf); err != nil {
			return nil, fmt.Errorf("Redis config '%s' not found", conf)
		}
		args = append(args, conf)
	}
	args = append(args, "--port", strconv.Itoa(port))

	if !strings.Contains(filepath.Base(bin), "redis-stack-server") {
		modulesDir := modulesDirectory()
		if entries, err := os.ReadDir(modulesDir); err == nil {
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".so") {
					continue
				}
				modPath := filepath.Join(modulesDir, e.Name())
				if !filepath.IsAbs(modPath) {
					if abs, err := filepath.Abs(modPath); err == nil {
						modPath = abs
					}
				}
				log.Printf("[dev-up] loading redis module %s", modPath)
				args = append(args, "--loadmodule", modPath)
			}
		}
	}
	return args, nil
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
	goBin, err := exec.LookPath("go")
	if err != nil {
		return nil, fmt.Errorf("'go' not found in PATH; install Go or adjust your PATH")
	}
	runArgs := []string{"run"}
	if os.Getenv("FLUXIBRI_BACKEND") == "onnx" {
		runArgs = append(runArgs, "-tags=onnx")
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
			_ = os.MkdirAll("redis_data", 0o755)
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

func waitForRediSearch(host string, port int, timeout time.Duration) error {
	rdb := redis.NewClient(&redis.Options{Addr: fmt.Sprintf("%s:%d", host, port)})
	defer rdb.Close()
	deadline := time.Now().Add(timeout)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		modules, err := rdb.Do(ctx, "MODULE", "LIST").Slice()
		cancel()
		if err == nil {
			for _, m := range modules {
				switch v := m.(type) {
				case []interface{}:
					for i := 0; i+1 < len(v); i += 2 {
						if name, ok := v[i].(string); ok && name == "name" {
							if modName, _ := v[i+1].(string); modName == "ft" {
								return nil
							}
						}
					}
				case map[interface{}]interface{}:
					if modName, ok := v["name"].(string); ok && modName == "ft" {
						return nil
					}
				}
			}
			return errors.New("RediSearch module not loaded")
		}
		if strings.Contains(err.Error(), "unknown command") {
			return fmt.Errorf("RediSearch module missing: %w", err)
		}
		if time.Now().After(deadline) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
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

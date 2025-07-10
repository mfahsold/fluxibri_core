package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
)

func goBinary() string {
	if g := os.Getenv("GOTOOLCHAIN"); g != "" {
		return g
	}
	return "go"
}

func goEnv() []string {
	env := os.Environ()
	if _, err := os.Stat("third_party/llama.cpp"); err != nil {
		env = append(env, "GOWORK=off")
	}
	return env
}

func runCmd(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, goBinary(), args...)
	cmd.Env = goEnv()
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func startServer(ctx context.Context, args []string) (*exec.Cmd, error) {
	cmdArgs := append([]string{"run", "./cmd/internal_doc_server"}, args...)
	cmd := exec.CommandContext(ctx, goBinary(), cmdArgs...)
	cmd.Env = goEnv()
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

func watchDocs(root string, changed chan<- struct{}) (*fsnotify.Watcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	add := func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if err := w.Add(path); err != nil {
				log.Printf("watch add %s: %v", path, err)
			}
		}
		return nil
	}
	if err := filepath.WalkDir(root, add); err != nil {
		return nil, err
	}
	go func() {
		for {
			select {
			case evt, ok := <-w.Events:
				if !ok {
					return
				}
				if evt.Op&(fsnotify.Create) != 0 {
					if info, err := os.Stat(evt.Name); err == nil && info.IsDir() {
						w.Add(evt.Name)
					}
				}
				if evt.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) != 0 {
					select {
					case changed <- struct{}{}:
					default:
					}
				}
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				log.Printf("watch error: %v", err)
			}
		}
	}()
	return w, nil
}

func RunE() error {
	args := os.Args[1:]
	changed := make(chan struct{}, 1)
	watcher, err := watchDocs("docs", changed)
	if err != nil {
		return fmt.Errorf("setup watcher: %w", err)
	}
	defer watcher.Close()

	for {
		if err := runCmd(context.Background(), "run", "./cmd/gen_doc_index"); err != nil {
			return fmt.Errorf("gen_doc_index: %w", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		srv, err := startServer(ctx, args)
		if err != nil {
			return fmt.Errorf("start server: %w", err)
		}
		done := make(chan error, 1)
		go func() { done <- srv.Wait() }()

		select {
		case err := <-done:
			if err != nil {
				return fmt.Errorf("server error: %w", err)
			}
			return nil
		case <-changed:
			cancel()
			<-done
			for len(changed) > 0 {
				<-changed
			}
			log.Println("🔄 Docs changed, rebuilding...")
			continue
		}
	}
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

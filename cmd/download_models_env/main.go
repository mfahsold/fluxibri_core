package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
)

var noDotenv bool
var verbose bool

var alias = map[string]string{"SMALL_MODEL_PATH": "PHI3_PATH", "MICRO_MODEL_PATH": "MICRO_PATH", "BIG_MODEL_PATH": "MISTRAL_PATH"}

type pair struct {
	repoVar string
	pathVar string
	pattern string
}

var pairs = []pair{
	{"SMALL_MODEL_REPO", "SMALL_MODEL_PATH", "*.gguf"},
	{"MICRO_MODEL_REPO", "MICRO_MODEL_PATH", "*.gguf"},
	{"BIG_MODEL_REPO", "BIG_MODEL_PATH", "*.gguf"},
	{"ONNX_MODEL_REPO", "ONNX_MODEL_PATH", "*.onnx"},
}

func gitCmd(args ...string) *exec.Cmd {
	c := exec.Command("git", args...)
	if verbose {
		fmt.Printf("+ %s\n", strings.Join(c.Args, " "))
	}
	return c
}

func normalizeRepo(repo string) string {
	if strings.Contains(repo, "://") || strings.HasPrefix(repo, "git@") {
		return repo
	}
	return "https://huggingface.co/" + strings.TrimPrefix(repo, "/")
}

func hfToken() string {
	token := os.Getenv("HF_TOKEN")
	if token == "" {
		token = os.Getenv("HUGGINGFACE_TOKEN")
	}
	if token != "" {
		return token
	}
	tokenPath := os.Getenv("HF_TOKEN_PATH")
	if tokenPath == "" {
		hfHome := os.Getenv("HF_HOME")
		if hfHome == "" {
			xdg := os.Getenv("XDG_CACHE_HOME")
			if xdg == "" {
				if home, err := os.UserHomeDir(); err == nil {
					xdg = filepath.Join(home, ".cache")
				}
			}
			hfHome = filepath.Join(xdg, "huggingface")
		}
		tokenPath = filepath.Join(hfHome, "token")
	}
	data, err := os.ReadFile(tokenPath)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func authRepoURL(repoURL string) string {
	token := hfToken()
	if token == "" {
		return repoURL
	}
	if strings.Contains(repoURL, "huggingface.co/") && !strings.Contains(repoURL, "@") {
		// use the token as password to avoid interactive prompts
		// username can be anything, we use "user" for clarity
		return strings.Replace(repoURL, "https://", fmt.Sprintf("https://user:%s@", token), 1)
	}
	return repoURL
}

func sanitizeURL(url string) string {
	if i := strings.Index(url, "huggingface.co"); i != -1 {
		return "https://" + url[i:]
	}
	return url
}

func envPath(key string) string {
	val := os.Getenv(key)
	if val == "" {
		return ""
	}
	return os.ExpandEnv(val)
}

func targetPath(varName, repo string) string {
	if val := envPath(alias[varName]); val != "" {
		if filepath.Ext(val) != "" {
			return filepath.Dir(val)
		}
		return val
	}
	if val := envPath(varName); val != "" {
		if filepath.Ext(val) != "" {
			return filepath.Dir(val)
		}
		return val
	}
	cache := envPath("MODEL_CACHE")
	if cache == "" {
		cache = "/mnt/fluxibri-models"
	}
	return filepath.Join(cache, filepath.Base(normalizeRepo(repo)))
}

func findFiles(dest, pattern string) []string {
	var matches []string
	filepath.WalkDir(dest, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if ok, _ := filepath.Match(pattern, filepath.Base(path)); ok {
			matches = append(matches, path)
		}
		return nil
	})
	return matches
}

func missingFile(dest, pattern string) bool {
	if pattern == "" {
		return false
	}
	return len(findFiles(dest, pattern)) == 0
}

func isGitRepo(dest string) bool {
	_, err := os.Stat(filepath.Join(dest, ".git"))
	return err == nil
}

func repoOrigin(dest string) (string, error) {
	out, err := gitCmd("-C", dest, "config", "--get", "remote.origin.url").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

var errNotGitRepo = errors.New("not a git repository")

func resume(repo, dest, pattern string) error {
	run := func(cmd *exec.Cmd) error {
		out, err := cmd.CombinedOutput()
		if err != nil {
			if bytes.Contains(out, []byte("Not in a Git repository")) ||
				bytes.Contains(out, []byte("not a git repository")) {
				return errNotGitRepo
			}
		}
		if len(out) > 0 {
			os.Stdout.Write(out)
		}
		return err
	}
	if _, err := exec.LookPath("git-lfs"); err == nil {
		_ = gitCmd("lfs", "install", "--skip-repo").Run()
		if pattern != "" {
			if err := run(gitCmd("-C", dest, "lfs", "fetch", "-I", pattern)); err != nil {
				return err
			}
			return run(gitCmd("-C", dest, "lfs", "checkout"))
		}
		return run(gitCmd("-C", dest, "lfs", "pull"))
	}
	return run(gitCmd("-C", dest, "pull", "--depth=1"))
}

func download(repo, dest, pattern string) error {
	if _, err := os.Stat(dest); err == nil {
		fmt.Println("already exists:", dest)
		if isGitRepo(dest) {
			if origin, err := repoOrigin(dest); err == nil {
				if sanitizeURL(origin) != sanitizeURL(normalizeRepo(repo)) {
					fmt.Println(dest, "points to", sanitizeURL(origin), "; recloning")
					if err := os.RemoveAll(dest); err != nil {
						return err
					}
				}
			}
		}
		if missingFile(dest, pattern) {
			if isGitRepo(dest) {
				fmt.Println("resuming download in", dest)
				if err := resume(repo, dest, pattern); err != nil {
					if errors.Is(err, errNotGitRepo) {
						fmt.Println(dest, "is not a git repository; recloning")
						if err := os.RemoveAll(dest); err != nil {
							return err
						}
					} else {
						return err
					}
				}
			} else {
				fmt.Println(dest, "is not a git repository; recloning")
				if err := os.RemoveAll(dest); err != nil {
					return err
				}
			}
		}
		if _, err := os.Stat(dest); err == nil {
			return nil
		}
	}
	repoURL := authRepoURL(normalizeRepo(repo))
	fmt.Println("cloning", sanitizeURL(repoURL), "to", dest)
	if _, err := exec.LookPath("git-lfs"); err == nil {
		_ = gitCmd("lfs", "install", "--skip-repo").Run()
		cmd := gitCmd("clone", "--depth=1", repoURL, dest)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
		if pattern != "" {
			if err := gitCmd("-C", dest, "lfs", "fetch", "-I", pattern).Run(); err != nil {
				return err
			}
			return gitCmd("-C", dest, "lfs", "checkout").Run()
		}
		cmd = gitCmd("-C", dest, "lfs", "pull")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	cmd := gitCmd("clone", "--depth=1", repoURL, dest)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func linkONNXData(p, target string) {
	data := target + ".data"
	if _, err := os.Stat(data); err == nil {
		link := p + ".data"
		if _, err := os.Lstat(link); err == nil {
			_ = os.Remove(link)
		}
		if err := os.Symlink(data, link); err != nil {
			fmt.Fprintln(os.Stderr, "cannot link", data, "to", link, ":", err)
		}
	}
}

func linkModel(varName, repo, dest, pattern string) error {
	p := envPath(varName)
	if p == "" {
		p = envPath(alias[varName])
	}
	if p == "" || filepath.Ext(p) == "" {
		return nil
	}
	var target string
	info, err := os.Stat(p)
	if err == nil {
		target = p
		if info.Mode()&os.ModeSymlink != 0 {
			t, err := os.Readlink(p)
			if err == nil {
				if filepath.IsAbs(t) {
					target = t
				} else {
					target = filepath.Join(filepath.Dir(p), t)
				}
			}
		}
	} else {
		if _, err := os.Lstat(p); err == nil {
			_ = os.Remove(p)
		}
		search := "*.gguf"
		if pattern != "" {
			search = pattern
		}
		files := findFiles(dest, search)
		if len(files) == 0 {
			repoName := sanitizeURL(repo)
			searchHint := pattern
			if searchHint == "" {
				searchHint = "*.gguf"
			}
			return fmt.Errorf("no %s file found in %s for repository %s - check for restricted access or missing HF_TOKEN", searchHint, dest, repoName)
		}
		target = files[0]
		if abs, err := filepath.Abs(target); err == nil {
			target = abs
		}
		if err := os.Symlink(target, p); err != nil {
			fmt.Fprintln(os.Stderr, "cannot link", target, "to", p, ":", err)
		}
	}
	if strings.HasSuffix(p, ".onnx") {
		linkONNXData(p, target)
	}
	return nil
}

func run(cmd *cobra.Command, args []string) error {
	if !noDotenv {
		_ = godotenv.Load()
	}
	found := false
	for _, p := range pairs {
		repo := envPath(p.repoVar)
		if repo == "" {
			continue
		}
		found = true
		dest := targetPath(p.pathVar, repo)
		if err := download(repo, dest, p.pattern); err != nil {
			return err
		}
		if err := linkModel(p.pathVar, repo, dest, p.pattern); err != nil {
			return err
		}
	}
	if !found {
		return fmt.Errorf("SMALL_MODEL_REPO or BIG_MODEL_REPO required")
	}
	return nil
}

func main() {
	root := &cobra.Command{Use: "download_models_env", Short: "Download HF models", RunE: run}
	root.Flags().BoolVar(&noDotenv, "no-dotenv", false, "skip loading .env file")
	root.Flags().BoolVarP(&verbose, "verbose", "v", false, "print git commands")
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

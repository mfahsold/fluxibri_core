package main

import (
	"fmt"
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
		if home, err := os.UserHomeDir(); err == nil {
			cache = filepath.Join(home, "Fluxibri_local")
		} else {
			cache = "models"
		}
	}
	return filepath.Join(cache, filepath.Base(normalizeRepo(repo)))
}

func missingGGUF(dest string) bool {
	files, _ := filepath.Glob(filepath.Join(dest, "*.gguf"))
	return len(files) == 0
}

func resume(repo, dest string) error {
	if _, err := exec.LookPath("git-lfs"); err == nil {
		_ = gitCmd("lfs", "install", "--skip-repo").Run()
		cmd := gitCmd("-C", dest, "lfs", "pull")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	cmd := gitCmd("-C", dest, "pull", "--depth=1")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func download(repo, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		fmt.Println("already exists:", dest)
		if missingGGUF(dest) {
			fmt.Println("resuming download in", dest)
			if err := resume(repo, dest); err != nil {
				return err
			}
		}
		return nil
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

func linkModel(varName, dest string) {
	p := envPath(varName)
	if p == "" {
		p = envPath(alias[varName])
	}
	if p == "" || filepath.Ext(p) == "" {
		return
	}
	if _, err := os.Stat(p); err == nil {
		return
	}
	if _, err := os.Lstat(p); err == nil {
		_ = os.Remove(p)
	}
	files, _ := filepath.Glob(filepath.Join(dest, "*.gguf"))
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "no GGUF found in", dest)
		return
	}
	target := files[0]
	if abs, err := filepath.Abs(target); err == nil {
		target = abs
	}
	if err := os.Symlink(target, p); err != nil {
		fmt.Fprintln(os.Stderr, "cannot link", target, "to", p, ":", err)
	}
}

func run(cmd *cobra.Command, args []string) error {
	if !noDotenv {
		_ = godotenv.Load()
	}
	pairs := [][2]string{{"SMALL_MODEL_REPO", "SMALL_MODEL_PATH"}, {"MICRO_MODEL_REPO", "MICRO_MODEL_PATH"}, {"BIG_MODEL_REPO", "BIG_MODEL_PATH"}}
	found := false
	for _, p := range pairs {
		repo := envPath(p[0])
		if repo == "" {
			continue
		}
		found = true
		dest := targetPath(p[1], repo)
		if err := download(repo, dest); err != nil {
			return err
		}
		linkModel(p[1], dest)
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

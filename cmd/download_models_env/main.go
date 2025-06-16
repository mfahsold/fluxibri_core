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

var alias = map[string]string{"SMALL_MODEL_PATH": "PHI3_PATH", "BIG_MODEL_PATH": "MISTRAL_PATH"}

func normalizeRepo(repo string) string {
	if strings.Contains(repo, "://") || strings.HasPrefix(repo, "git@") {
		return repo
	}
	return "https://huggingface.co/" + strings.TrimPrefix(repo, "/")
}

func authRepoURL(repoURL string) string {
	token := os.Getenv("HF_TOKEN")
	if token == "" {
		token = os.Getenv("HUGGINGFACE_TOKEN")
	}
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

func targetPath(varName, repo string) string {
	if val := os.Getenv(alias[varName]); val != "" {
		if filepath.Ext(val) != "" {
			return filepath.Dir(val)
		}
		return val
	}
	if val := os.Getenv(varName); val != "" {
		if filepath.Ext(val) != "" {
			return filepath.Dir(val)
		}
		return val
	}
	cache := os.Getenv("MODEL_CACHE")
	if cache == "" {
		cache = "models"
	}
	return filepath.Join(cache, filepath.Base(normalizeRepo(repo)))
}

func missingGGUF(dest string) bool {
	files, _ := filepath.Glob(filepath.Join(dest, "*.gguf"))
	return len(files) == 0
}

func resume(repo, dest string) error {
	if _, err := exec.LookPath("git-lfs"); err == nil {
		_ = exec.Command("git", "lfs", "install", "--skip-repo").Run()
		cmd := exec.Command("git", "-C", dest, "lfs", "pull")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	cmd := exec.Command("git", "-C", dest, "pull", "--depth=1")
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
		_ = exec.Command("git", "lfs", "install", "--skip-repo").Run()
		cmd := exec.Command("git", "lfs", "clone", repoURL, dest)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	cmd := exec.Command("git", "clone", "--depth=1", repoURL, dest)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func linkModel(varName, dest string) {
	p := os.Getenv(varName)
	if p == "" {
		p = os.Getenv(alias[varName])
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
	repos := []string{}
	if r := os.Getenv("SMALL_MODEL_REPO"); r != "" {
		repos = append(repos, r)
	}
	if r := os.Getenv("BIG_MODEL_REPO"); r != "" {
		repos = append(repos, r)
	}
	if len(repos) == 0 {
		return fmt.Errorf("SMALL_MODEL_REPO or BIG_MODEL_REPO required")
	}
	for _, repo := range repos {
		dest := targetPath("SMALL_MODEL_PATH", repo)
		varName := "SMALL_MODEL_PATH"
		if strings.Contains(repo, "mistral") {
			dest = targetPath("BIG_MODEL_PATH", repo)
			varName = "BIG_MODEL_PATH"
		}
		if err := download(repo, dest); err != nil {
			return err
		}
		linkModel(varName, dest)
	}
	return nil
}

func main() {
	root := &cobra.Command{Use: "download_models_env", Short: "Download HF models", RunE: run}
	root.Flags().BoolVar(&noDotenv, "no-dotenv", false, "skip loading .env file")
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

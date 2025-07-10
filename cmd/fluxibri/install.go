package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
)

func runInstall(autoYes, verbose bool) error {
	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("brew"); err != nil {
			return fmt.Errorf("Homebrew not found. Install it from https://brew.sh first")
		}
		pkgs := []string{"git", "git-lfs", "go", "cmake", "pkg-config", "redis", "curl"}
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
		if os.Geteuid() != 0 {
			aptBin = "sudo apt-get"
		}
		pkgs := []string{"docker.io", "docker-buildx-plugin", "build-essential", "cmake", "libcurl4-openssl-dev", "pkg-config", "golang-go", "git", "git-lfs", "curl", "gh", "gnupg", "redis-stack-server", "netcat-openbsd", "file", "gcc-aarch64-linux-gnu"}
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
		if autoYes || askYes("Install required packages using apt? [y/N] ") {
			c := execCommand(aptBin, updateArgs...)
			if err := exec.Command("apt-cache", "show", "redis-stack-server").Run(); err != nil {
				codename := ""
				if out, err := exec.Command("lsb_release", "-cs").Output(); err == nil {
					codename = strings.TrimSpace(string(out))
				}
				if codename == "" {
					codename = "jammy"
				}
				fmt.Printf("▶ Adding packages.redis.io repository for Redis (%s)\n", codename)
				c := exec.Command("bash", "-c", "curl -fsSL https://packages.redis.io/gpg | sudo gpg --dearmor -o /usr/share/keyrings/redis-archive-keyring.gpg")
				c.Stdout = os.Stdout
				c.Stderr = os.Stderr
				if err := c.Run(); err != nil {
					return err
				}
				echoLine := fmt.Sprintf("deb [signed-by=/usr/share/keyrings/redis-archive-keyring.gpg] https://packages.redis.io/deb %s main", codename)
				c = exec.Command("sudo", "tee", "/etc/apt/sources.list.d/redis.list")
				c.Stdin = strings.NewReader(echoLine)
				c.Stdout = os.Stdout
				c.Stderr = os.Stderr
				if err := c.Run(); err != nil {
					return err
				}
				c = exec.Command(aptBin, "update", "-y")
				c.Stdout = os.Stdout
				c.Stderr = os.Stderr
				if err := c.Run(); err != nil {
					return fmt.Errorf("apt update failed: %w", err)
				}
			}
			c = exec.Command(aptBin, updateArgs...)
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			if err := c.Run(); err != nil {
				return fmt.Errorf("apt update failed: %w", err)
			}
			check := execCommand("apt-cache", "show", "redis-stack-server")
			if err := check.Run(); err != nil {
				fmt.Fprintln(os.Stderr, "⚠ redis-stack-server not found. Falling back to redis-server.")
				fmt.Fprintln(os.Stderr, "   Install RediSearch manually via scripts/setup_redisearch.sh")
				for i, p := range pkgs {
					if p == "redis-stack-server" {
						pkgs[i] = "redis-server"
					}
				}
			}
			args := append(installArgs, pkgs...)
			c = execCommand(aptBin, args...)
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			c.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
			if err := c.Run(); err != nil {
				return fmt.Errorf("apt install failed: %w", err)
			}
			if _, err := exec.LookPath("docker"); err == nil {
				user := os.Getenv("SUDO_USER")
				if user == "" {
					user = os.Getenv("USER")
				}
				groupOut, err := exec.Command("id", "-nG", user).Output()
				if err == nil && !strings.Contains(string(groupOut), "docker") {
					fmt.Printf("▶ Adding %s to docker group\n", user)
					_ = exec.Command("sudo", "usermod", "-aG", "docker", user).Run()
					fmt.Println("ℹ️  Please log out and back in for group changes to take effect")
				}
				if err := exec.Command("sudo", "systemctl", "is-active", "--quiet", "docker").Run(); err != nil {
					fmt.Println("▶ Starting Docker")
					_ = exec.Command("sudo", "systemctl", "start", "docker").Run()
				}
			}
		} else {
			return errors.New("installation aborted")
		}
	}
	return nil
}

func newInstallCmd() *cobra.Command {
	var autoYes bool
	var verbose bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install required packages",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInstall(autoYes, verbose)
		},
	}
	cmd.Flags().BoolVar(&autoYes, "yes", false, "install without prompting")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	return cmd
}

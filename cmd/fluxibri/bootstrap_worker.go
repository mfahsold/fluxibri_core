// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	builderpkg "github.com/mfahsold/fluxibri_core/pkg/builder"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func runBootstrapWorker(noNetwork, noBuildx, allow2375 bool, tlsCert, tlsKey, tlsCA string) error {
	if getEuid() != 0 {
		c := execCommand("sudo", os.Args...)
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		c.Stdin = os.Stdin
		return c.Run()
	}

	buildUser := viper.GetString("BUILD_USER")
	if buildUser == "" {
		buildUser = "build"
	}
	repoURL := viper.GetString("REPO_URL")
	if repoURL == "" {
		repoURL = "https://github.com/mfahsold/fluxibri_core.git"
	}
	if u, err := url.Parse(repoURL); err != nil || u.Scheme == "" || u.Host == "" || strings.ContainsAny(repoURL, ";&|$`") {
		if err == nil {
			err = fmt.Errorf("missing scheme or host or illegal chars")
		}
		return fmt.Errorf("invalid repo url: %w", err)
	}
	repoDir := "/home/" + buildUser + "/fluxibri_core"

	aptCmd := func(args ...string) *exec.Cmd {
		return execCommand("apt-get", args...)
	}

	c := aptCmd("update", "-y")
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("apt-get update: %w", err)
	}

	installPkgs := []string{
		"docker.io", "docker-buildx-plugin", "docker-compose-plugin",
		"build-essential", "cmake", "golang-go", "git", "gh",
		"redis-stack-server", "netcat-openbsd", "gcc-aarch64-linux-gnu",
		"curl", "python3",
	}
	c = aptCmd(append([]string{"install", "-y"}, installPkgs...)...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
	if err := c.Run(); err != nil {
		return fmt.Errorf("apt-get install: %w", err)
	}

	if err := execCommand("id", "-u", buildUser).Run(); err != nil {
		c = execCommand("adduser", "--disabled-password", "--gecos", "", buildUser)
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("adduser: %w", err)
		}
	}
	_ = execCommand("usermod", "-aG", "docker", buildUser).Run()

	if _, err := os.Stat(repoDir); os.IsNotExist(err) {
		c = execCommand("su", "-", buildUser, "-c", "git", "clone", "--depth", "1", repoURL, repoDir)
	} else {
		c = execCommand("su", "-", buildUser, "-c", "git", "-C", repoDir, "pull", "--ff-only")
	}
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("git clone: %w", err)
	}

	os.MkdirAll("/etc/docker", 0755)
	hosts := []string{"unix:///var/run/docker.sock"}
	tcpPort := config.GetStringWithFallback("DOCKER_TCP_PORT", "2375")
	tlsPort := config.GetStringWithFallback("DOCKER_TLS_PORT", "2376")
	if allow2375 {
		hosts = append(hosts, "tcp://0.0.0.0:"+tcpPort)
	}
	tlsEnabled := tlsCert != "" && tlsKey != "" && tlsCA != ""
	if tlsEnabled {
		hosts = append(hosts, "tcp://0.0.0.0:"+tlsPort)
	}
	conf := struct {
		Hosts     []string `json:"hosts"`
		TLSVerify bool     `json:"tlsverify,omitempty"`
		TLSCACert string   `json:"tlscacert,omitempty"`
		TLSCert   string   `json:"tlscert,omitempty"`
		TLSKey    string   `json:"tlskey,omitempty"`
	}{Hosts: hosts}
	if tlsEnabled {
		conf.TLSVerify = true
		conf.TLSCACert = tlsCA
		conf.TLSCert = tlsCert
		conf.TLSKey = tlsKey
	}
	buf, _ := json.MarshalIndent(conf, "", "  ")
	if err := os.WriteFile("/etc/docker/daemon.json", append(buf, '\n'), 0644); err != nil {
		return err
	}
	if _, err := lookPath("systemctl"); err == nil {
		c = execCommand("systemctl", "restart", "docker")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		_ = c.Run()
	}

	if _, err := lookPath("ko"); err == nil {
		if out, err := exec.Command("ko", "version").Output(); err == nil {
			fmt.Printf("ko version: %s\n", strings.SplitN(string(out), "\n", 2)[0])
		}
	} else {
		fmt.Fprintln(os.Stderr, "warning: ko not found in PATH")
	}
	if _, err := lookPath("k3s"); err == nil {
		if out, err := exec.Command("k3s", "--version").Output(); err == nil {
			fmt.Printf("k3s version: %s\n", strings.SplitN(string(out), "\n", 2)[0])
		}
	} else {
		fmt.Fprintln(os.Stderr, "warning: k3s not found in PATH")
	}

	if out, err := exec.Command("docker", "--version").Output(); err == nil {
		fmt.Printf("Installed %s\n", strings.TrimSpace(strings.SplitN(string(out), ",", 2)[0]))
	}
	fmt.Printf("Repository at %s\n", repoDir)
	fmt.Println("Bootstrap complete")

	if !noNetwork {
		c = execCommand("su", "-", buildUser, "-c", "bash", "-c", fmt.Sprintf("cd %s && go run ./cmd/network_setup --detect", repoDir))
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return err
		}
	} else {
		fmt.Println("Skipping network setup")
	}

	if !noBuildx {
		fmt.Println("Joining Buildx builder")
		home := config.GetEnvDirect("HOME")
		os.Setenv("HOME", filepath.Join("/home", buildUser))
		err := builderpkg.Setup(builderpkg.SetupOptions{NodesFile: filepath.Join(repoDir, "infra", "nodes.yaml")})
		os.Setenv("HOME", home)
		if err != nil {
			return err
		}
	} else {
		fmt.Println("Skipping Buildx builder setup")
	}

	fmt.Println("All done")
	return nil
}

func bootstrapWorkerCmd() *cobra.Command {
	var noNetwork bool
	var noBuildx bool
	var allow2375 bool
	var tlsCert string
	var tlsKey string
	var tlsCA string
	cmd := &cobra.Command{
		Use:   "bootstrap-worker",
		Short: "Bootstrap a worker node",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runBootstrapWorker(noNetwork, noBuildx, allow2375, tlsCert, tlsKey, tlsCA)
		},
	}
	cmd.Flags().BoolVar(&noNetwork, "no-network-setup", false, "skip network setup")
	cmd.Flags().BoolVar(&noBuildx, "no-buildx", false, "skip buildx builder join")
	cmd.Flags().BoolVar(&allow2375, "allow-2375", false, "expose insecure Docker port 2375")
	cmd.Flags().StringVar(&tlsCert, "tls-cert", "", "enable Docker TLS with the given certificate")
	cmd.Flags().StringVar(&tlsKey, "tls-key", "", "path to the TLS key")
	cmd.Flags().StringVar(&tlsCA, "tls-ca", "", "path to the TLS CA certificate")
	return cmd
}

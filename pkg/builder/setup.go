// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package build

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

const nodeDialTimeout = 3 * time.Second

// SetupOptions configures the Buildx builder setup.
type SetupOptions struct {
	Builder   string
	NodesFile string
	DryRun    bool
	Verbose   bool
}

func run(opts SetupOptions, args ...string) error {
	if opts.Verbose || opts.DryRun {
		logging.Logger.Sugar().Infof("+ docker %s\n", strings.Join(args, " "))
	}
	if opts.DryRun {
		return nil
	}
	cmd := ExecCommand("docker", args...)
	cmd.Stdout = Stdout
	cmd.Stderr = Stderr
	return cmd.Run()
}

func localIPs() map[string]bool {
	ips := make(map[string]bool)
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			ip, _, err := net.ParseCIDR(addr.String())
			if err == nil {
				ips[ip.String()] = true
			}
		}
	}
	return ips
}

// Setup creates or updates the Buildx builder.
func Setup(opts SetupOptions) error {
	if opts.Builder == "" {
		opts.Builder = defaultBuilder
	}
	if opts.NodesFile == "" {
		opts.NodesFile = filepath.Join("infra", "nodes.yaml")
	}

	cacheDir := viper.GetString("CACHE_DIR")
	if cacheDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		cacheDir = filepath.Join(home, ".cache", "fluxibri", "buildx")
	}
	if strings.ContainsAny(cacheDir, " !\"#$%&'()*,:;<=>?@[]^`{|}\n\t") {
		return fmt.Errorf("CACHE_DIR contains invalid characters: '%s'", cacheDir)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return err
	}

	if !opts.DryRun {
		out, err := ExecCommand("docker", "buildx", "version").Output()
		if err != nil {
			return errors.New("'docker buildx' not found")
		}
		fields := strings.Fields(string(out))
		if len(fields) < 2 || strings.Compare(fields[1], "0.11") < 0 {
			return fmt.Errorf("buildx ≥0.11 required (found %s)", fields[1])
		}
	}

	inspect := ExecCommand("docker", "buildx", "inspect", opts.Builder)
	if err := inspect.Run(); err != nil {
		logging.Logger.Sugar().Infof("▶ create builder '%s'\n", opts.Builder)
		args := []string{"buildx", "create", "--name", opts.Builder, "--driver", "docker-container", "--use", "--bootstrap",
			"--driver-opt", "env.HOME=" + cfgpkg.GetEnvDirect("HOME"), "--driver-opt", "network=host"}
		if cfg := cfgpkg.GetEnvDirect("BUILDKITD_CONFIG"); cfg != "" {
			args = append(args, "--config", cfg)
		}
		args = append(args, "--buildkitd-flags", "--allow-insecure-entitlement=network.host")
		if err := run(opts, args...); err != nil {
			return err
		}
	} else {
		logging.Logger.Sugar().Infof("▶ reuse builder '%s'\n", opts.Builder)
		out, _ := ExecCommand("docker", "buildx", "inspect", opts.Builder).Output()
		if !hasHostNetwork(out) {
			logging.Logger.Sugar().Warnf("⚠️  builder lacks host network – recreating")
			if err := run(opts, "buildx", "rm", opts.Builder); err != nil {
				return err
			}
			args := []string{"buildx", "create", "--name", opts.Builder, "--driver", "docker-container", "--use", "--bootstrap",
				"--driver-opt", "env.HOME=" + cfgpkg.GetEnvDirect("HOME"), "--driver-opt", "network=host"}
			if cfg := cfgpkg.GetEnvDirect("BUILDKITD_CONFIG"); cfg != "" {
				args = append(args, "--config", cfg)
			}
			args = append(args, "--buildkitd-flags", "--allow-insecure-entitlement=network.host")
			if err := run(opts, args...); err != nil {
				return err
			}
		} else {
			if err := run(opts, "buildx", "use", opts.Builder); err != nil {
				return err
			}
			if err := run(opts, "buildx", "inspect", opts.Builder, "--bootstrap"); err != nil {
				return err
			}
		}
	}

	if data, err := os.ReadFile(opts.NodesFile); err == nil {
		logging.Logger.Sugar().Infof("▶ probe remote nodes (%s)\n", opts.NodesFile)
		type node struct {
			IP       string `yaml:"ip"`
			Endpoint string `yaml:"endpoint"`
		}
		nodes := map[string]node{}
		if err := yaml.Unmarshal(data, &nodes); err == nil {
			local := localIPs()
			for _, n := range nodes {
				ep := strings.TrimSpace(n.Endpoint)
				ip := strings.TrimSpace(n.IP)
				// Prefer explicit endpoint; fall back to bare IP
				if ep == "" {
					ep = ip
				}
				if ep == "" {
					continue
				}
				// Skip local IPs (already part of builder)
				if ip != "" && local[ip] {
					logging.Logger.Sugar().Infof("  ✅ %s is local – already part of builder\n", ip)
					continue
				}
				// Probe and add: support ssh:// endpoints in addition to tcp://host:2375
				addArgs := []string{"buildx", "create", "--append", "--name", opts.Builder,
					"--driver-opt", "env.HOME=" + cfgpkg.GetEnvDirect("HOME"), "--platform", "linux/arm64,linux/amd64"}
				if cfg := cfgpkg.GetEnvDirect("BUILDKITD_CONFIG"); cfg != "" {
					addArgs = append(addArgs, "--config", cfg)
				}
				// Decide probing method and final endpoint string for buildx
				var finalEP string
				if strings.HasPrefix(ep, "ssh://") || strings.Contains(ep, "@") {
					// Probe via SSH (BatchMode, short timeout)
					target := strings.TrimPrefix(ep, "ssh://")
					if target == "" {
						logging.Logger.Sugar().Warnf("  ⚠️  invalid ssh endpoint – skip")
						continue
					}
					// ssh target may be user@host or host
					probe := ExecCommand("ssh", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=accept-new", "-o", "ConnectTimeout=3", target, "exit")
					if err := probe.Run(); err != nil {
						logging.Logger.Sugar().Warnf("  ⚠️  %s unreachable – skip\n", target)
						continue
					}
					logging.Logger.Sugar().Infof("  ✅ %s reachable via ssh – adding\n", target)
					finalEP = "ssh://" + target
				} else {
					// Assume plain IP/hostname → probe Docker TCP API on 2375
					host := ep
					// Skip 127.0.0.0/8 except 127.0.0.1 to reduce noise
					if strings.HasPrefix(host, "127.") && host != "127.0.0.1" {
						logging.Logger.Sugar().Infof("  ⏭  %s is loopback alias – ignoring\n", host)
						continue
					}
					conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, "2375"), nodeDialTimeout)
					if err != nil {
						logging.Logger.Sugar().Warnf("  ⚠️  %s unreachable – skip\n", host)
						continue
					}
					_ = conn.Close()
					logging.Logger.Sugar().Infof("  ✅ %s reachable – adding\n", host)
					finalEP = "tcp://" + host + ":2375"
				}
				args := append(addArgs, finalEP)
				if err := run(opts, args...); err != nil {
					return err
				}
			}
		}
	}

	logging.Logger.Sugar().Infof("⏳ bootstrapping Buildx builder (may pull buildkit image)")
	if err := run(opts, "buildx", "inspect", opts.Builder, "--bootstrap"); err != nil {
		return err
	}
	logging.Logger.Sugar().Infof("🏁 Buildx-Builder '%s' ready\n", opts.Builder)
	return nil
}

func hasHostNetwork(out []byte) bool {
	lines := bytes.Split(out, []byte("\n"))
	for _, line := range lines {
		trimmed := bytes.Join(bytes.Fields(line), []byte(" "))
		if bytes.Contains(trimmed, []byte("worker.network: host")) {
			return true
		}
		if bytes.Contains(trimmed, []byte("Driver Options:")) && bytes.Contains(trimmed, []byte("network=\"host\"")) {
			return true
		}
	}
	return false
}

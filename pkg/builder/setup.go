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

	"github.com/mfahsold/llm_local/pkg/logging"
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
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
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

	cacheDir := os.Getenv("CACHE_DIR")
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
			"--driver-opt", "env.HOME=" + os.Getenv("HOME"), "--driver-opt", "network=host"}
		if cfg := os.Getenv("BUILDKITD_CONFIG"); cfg != "" {
			args = append(args, "--config", cfg)
		}
		args = append(args, "--buildkitd-flags", "--allow-insecure-entitlement=network.host")
		if err := run(opts, args...); err != nil {
			return err
		}
	} else {
		logging.Logger.Sugar().Infof("▶ reuse builder '%s'\n", opts.Builder)
		out, _ := ExecCommand("docker", "buildx", "inspect", opts.Builder).Output()
		if !bytes.Contains(out, []byte("worker.network: host")) {
			logging.Logger.Sugar().Warnf("⚠️  builder lacks host network – recreating")
			if err := run(opts, "buildx", "rm", opts.Builder); err != nil {
				return err
			}
			args := []string{"buildx", "create", "--name", opts.Builder, "--driver", "docker-container", "--use", "--bootstrap",
				"--driver-opt", "env.HOME=" + os.Getenv("HOME"), "--driver-opt", "network=host"}
			if cfg := os.Getenv("BUILDKITD_CONFIG"); cfg != "" {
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
			IP string `yaml:"ip"`
		}
		nodes := map[string]node{}
		if err := yaml.Unmarshal(data, &nodes); err == nil {
			local := localIPs()
			for _, n := range nodes {
				ip := n.IP
				if ip == "" {
					continue
				}
				if local[ip] {
					logging.Logger.Sugar().Infof("  ✅ %s is local – already part of builder\n", ip)
					continue
				}
				conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip, "2375"), nodeDialTimeout)
				if err == nil {
					conn.Close()
					logging.Logger.Sugar().Infof("  ✅ %s reachable – adding\n", ip)
					args := []string{"buildx", "create", "--append", "--name", opts.Builder, "tcp://" + ip + ":2375",
						"--driver-opt", "env.HOME=" + os.Getenv("HOME"), "--platform", "linux/arm64,linux/amd64"}
					if cfg := os.Getenv("BUILDKITD_CONFIG"); cfg != "" {
						args = append(args, "--config", cfg)
					}
					if err := run(opts, args...); err != nil {
						return err
					}
				} else {
					logging.Logger.Sugar().Warnf("  ⚠️  %s unreachable – skip\n", ip)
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

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/cobra"

	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
)

var (
	iface     string
	filePath  string
	prefix    string
	gateway   string
	ipAddr    string
	hostname  string
	detect    bool
	dryRun    bool
	listNodes bool
)

func run(cmd *cobra.Command, args []string) error {
	base, _ := filepath.Abs(".")
	if filePath == "" {
		filePath = filepath.Join("infra", "nodes.yaml")
	}
	filePath = filepath.Join(base, filePath)
	reg := noderegistry.New(filePath)

	if listNodes {
		for _, n := range reg.List() {
			fmt.Printf("%s: %s\n", n.Name, n.IP)
		}
		return nil
	}
	name := ""
	if len(args) > 0 {
		name = args[0]
	}

	if iface == "" {
		out, _ := exec.Command("sh", "-c", "ip route show default | awk '/dev/ {print $5}'").Output()
		iface = strings.TrimSpace(string(out))
	}
	if iface == "" {
		return fmt.Errorf("network interface required")
	}

	if detect {
		data, err := os.ReadFile(fmt.Sprintf("/sys/class/net/%s/address", iface))
		if err != nil {
			return err
		}
		mac := strings.TrimSpace(strings.ToUpper(string(data)))
		for _, n := range reg.List() {
			if strings.EqualFold(n.MAC, mac) {
				name = n.Name
				if ipAddr == "" {
					ipAddr = n.IP
				}
				break
			}
		}
		if name == "" {
			return fmt.Errorf("no entry with MAC %s in %s", mac, filePath)
		}
	}
	if name == "" {
		return fmt.Errorf("node name required")
	}
	if ipAddr == "" {
		for _, n := range reg.List() {
			if n.Name == name {
				ipAddr = n.IP
				break
			}
		}
	}
	if ipAddr == "" {
		return fmt.Errorf("ip address required")
	}
	ipOnly := ipAddr
	pfx := prefix
	if strings.Contains(ipAddr, "/") {
		parts := strings.SplitN(ipAddr, "/", 2)
		ipOnly = parts[0]
		if pfx == "" {
			pfx = parts[1]
		}
	}
	if pfx == "" {
		pfx = "24"
	}
	runCmd := func(args ...string) error {
		if dryRun {
			fmt.Println(strings.Join(append([]string{"ip"}, args...), " "))
			return nil
		}
		c := exec.Command("ip", args...)
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		return c.Run()
	}
	runCmd("addr", "flush", "dev", iface)
	runCmd("addr", "add", fmt.Sprintf("%s/%s", ipOnly, pfx), "dev", iface)
	runCmd("link", "set", iface, "up")
	if gateway != "" {
		runCmd("route", "add", "default", "via", gateway, "dev", iface)
	}
	if hostname != "" {
		if dryRun {
			fmt.Println("hostname", hostname)
		} else {
			exec.Command("hostname", hostname).Run()
		}
	}
	data, _ := os.ReadFile(fmt.Sprintf("/sys/class/net/%s/address", iface))
	mac := strings.TrimSpace(strings.ToUpper(string(data)))
	if dryRun {
		fmt.Printf("Would register %s with %s/%s\n", name, ipOnly, mac)
	} else {
		if err := reg.Register(name, ipOnly, mac, noderegistry.NodeOptions{}); err != nil {
			return err
		}
		fmt.Printf("Registered %s with %s/%s\n", name, ipOnly, mac)
	}
	return nil
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	root := &cobra.Command{Use: "network_setup [node]", Short: "Configure network interface", RunE: run}
	root.Flags().StringVar(&iface, "iface", "", "network interface")
	root.Flags().StringVar(&filePath, "file", "infra/nodes.yaml", "nodes file")
	root.Flags().StringVar(&prefix, "prefix", "", "CIDR prefix length")
	root.Flags().StringVar(&gateway, "gateway", "", "default gateway")
	root.Flags().StringVar(&ipAddr, "ip", "", "override IP address")
	root.Flags().StringVar(&hostname, "hostname", "", "set system hostname")
	root.Flags().BoolVar(&detect, "detect", false, "auto-detect node via MAC")
	root.Flags().BoolVar(&dryRun, "dry-run", false, "print commands only")
	root.Flags().BoolVar(&listNodes, "list", false, "list nodes")
	return root.Execute()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

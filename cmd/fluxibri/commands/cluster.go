// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

// NewClusterCommand returns a cobra command for cluster-wide operations.
func NewClusterCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cluster",
		Short: "Cluster-wide operations and discovery",
	}

	cmd.AddCommand(newClusterServicesCommand())
	cmd.AddCommand(newClusterStatusCommand())

	return cmd
}

func newClusterStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show cluster status summary",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runClusterStatus()
		},
	}
}

func runClusterStatus() error {
	fmt.Printf("\n🎯 %s\n", "Fluxibri Cluster Status (SOTA 2026)")
	fmt.Println("--------------------------------------------------------------------------------")

	// 1. Nodes
	fmt.Printf("\n📋 Nodes:\n")
	nodeCmd := exec.Command("kubectl", "get", "nodes", "-o", "custom-columns=NAME:.metadata.name,STATUS:.status.conditions[?(@.type==\"Ready\")].status,ARCH:.metadata.labels.kubernetes\\.io/arch,CPU:.status.capacity.cpu,MEMORY:.status.capacity.memory")
	nodeCmd.Stdout = os.Stdout
	nodeCmd.Run()

	// 2. Pod Stats
	fmt.Printf("\n📦 Critical Pods:\n")
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "NAMESPACE\tCOMPONENT\tSTATUS")

	critComponents := []struct{ ns, label string }{
		{"kube-system", "k8s-app=kube-dns"},
		{"kube-system", "app.kubernetes.io/name=traefik"},
		{"registry", "app=registry"},
		{"llama-box-system", "app=llama-box"},
	}

	for _, c := range critComponents {
		podCmd := exec.Command("kubectl", "get", "pods", "-n", c.ns, "-l", c.label, "--no-headers", "-o", "custom-columns=STATUS:.status.phase")
		out, _ := podCmd.Output()
		status := strings.TrimSpace(string(out))
		if status == "" {
			status = "Not Found"
		} else {
			// Compact multi-pod status
			lines := strings.Split(status, "\n")
			running := 0
			for _, l := range lines {
				if strings.TrimSpace(l) == "Running" {
					running++
				}
			}
			status = fmt.Sprintf("%d/%d Running", running, len(lines))
		}
		fmt.Fprintf(w, "%s\t%s\t%s\n", c.ns, c.label, status)
	}
	w.Flush()

	return nil
}

func newClusterServicesCommand() *cobra.Command {
	var namespace string
	cmd := &cobra.Command{
		Use:     "services [name]",
		Aliases: []string{"urls", "list"},
		Short:   "Discover external access URLs for services",
		RunE: func(cmd *cobra.Command, args []string) error {
			serviceName := ""
			if len(args) > 0 {
				serviceName = args[0]
			}

			return runClusterServices(namespace, serviceName)
		},
	}

	cmd.Flags().StringVarP(&namespace, "namespace", "n", "", "namespace to search (all namespaces if empty)")

	return cmd
}

func runClusterServices(ns, nameFilter string) error {
	// 1. Get Control Plane IP for fallback/NodePort
	controlIPCmd := exec.Command("kubectl", "get", "nodes", "-o", "jsonpath={.items[0].status.addresses[?(@.type==\"InternalIP\")].address}")
	controlIPBytes, _ := controlIPCmd.Output()
	controlIP := strings.TrimSpace(string(controlIPBytes))

	// 2. Query Services & Ingresses
	nsFlag := "--all-namespaces"
	if ns != "" {
		nsFlag = fmt.Sprintf("-n %s", ns)
	}

	// We'll use a tabwriter for pretty output
	w := tabwriter.NewWriter(os.Stdout, 4, 0, 3, ' ', 0)
	fmt.Fprintln(w, "NAMESPACE\tSERVICE\tTYPE\tURL")

	// NodePorts
	npCmd := exec.Command("kubectl", "get", "svc", nsFlag, "-o", "custom-columns=NS:.metadata.namespace,NAME:.metadata.name,PORT:.spec.ports[*].nodePort", "--no-headers")
	npOut, _ := npCmd.Output()
	for _, line := range strings.Split(string(npOut), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[2] == "<none>" || fields[2] == "<nil>" {
			continue
		}
		if nameFilter != "" && !strings.Contains(fields[1], nameFilter) {
			continue
		}
		fmt.Fprintf(w, "%s\t%s\tNodePort\thttp://%s:%s\n", fields[0], fields[1], controlIP, fields[2])
	}

	// Ingresses
	ingCmd := exec.Command("kubectl", "get", "ingress", nsFlag, "-o", "custom-columns=NS:.metadata.namespace,SVC:.spec.rules[*].http.paths[*].backend.service.name,HOST:.spec.rules[*].host", "--no-headers")
	ingOut, _ := ingCmd.Output()
	for _, line := range strings.Split(string(ingOut), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[2] == "<none>" {
			continue
		}

		svcName := fields[1]
		if nameFilter != "" && !strings.Contains(svcName, nameFilter) {
			continue
		}

		// Handle comma-separated hosts
		hosts := strings.Split(fields[2], ",")
		for _, h := range hosts {
			fmt.Fprintf(w, "%s\t%s\tIngress\thttp://%s\n", fields[0], svcName, h)
		}
	}

	w.Flush()
	return nil
}

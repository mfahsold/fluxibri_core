// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/spf13/cobra"
)

// NodeConn abstracts grpc.ClientConn for easier testing.
type NodeConn interface {
	Close() error
}

// NodeDialer creates an orchestrator connection and node registry client.
type NodeDialer func(addr string) (NodeConn, pb.NodeRegistryClient, error)

// NodesDeps contains injectable dependencies for nodes command.
type NodesDeps struct {
	Dial NodeDialer
}

// NewNodesCommand returns a cobra command providing node registry helpers.
func NewNodesCommand(deps NodesDeps) *cobra.Command {
	if deps.Dial == nil {
		deps.Dial = func(addr string) (NodeConn, pb.NodeRegistryClient, error) {
			conn, err := DialOrchestrator(addr)
			if err != nil {
				return nil, nil, err
			}
			return conn, pb.NewNodeRegistryClient(conn), nil
		}
	}

	nodesCmd := &cobra.Command{Use: "nodes", Short: "Inspect orchestrator node registry"}
	var addr string
	nodesCmd.PersistentFlags().StringVar(&addr, "addr", "", "orchestrator gRPC address (defaults to env configuration)")

	var (
		asJSON       bool
		activeWindow time.Duration
		skipHardware bool
	)

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List registered nodes",
		RunE: func(cmd *cobra.Command, args []string) error {
			conn, client, err := deps.Dial(addr)
			if err != nil {
				return err
			}
			defer func() { _ = conn.Close() }()

			ctx, cancel := context.WithTimeout(cmd.Context(), 5*time.Second)
			defer cancel()

			var reply *pb.ListNodesReply
			if activeWindow > 0 {
				seconds := int64(activeWindow.Seconds())
				if seconds <= 0 {
					seconds = 1
				}
				reply, err = client.ActiveSince(ctx, &pb.ActiveSinceRequest{Seconds: seconds})
			} else {
				reply, err = client.ListNodes(ctx, &pb.ListNodesRequest{})
			}
			if err != nil {
				return err
			}

			nodes := reply.GetNodes()
			sort.Slice(nodes, func(i, j int) bool {
				return strings.ToLower(nodes[i].GetName()) < strings.ToLower(nodes[j].GetName())
			})

			var hardware map[string]*pb.HardwareInfo
			if !skipHardware && len(nodes) > 0 {
				hctx, hcancel := context.WithTimeout(cmd.Context(), 3*time.Second)
				defer hcancel()
				hresp, herr := client.ListHardwareInfo(hctx, &pb.ListHardwareInfoRequest{})
				if herr != nil {
					if !quiet {
						fmt.Fprintf(cmd.ErrOrStderr(), "hardware metadata unavailable: %v\n", herr)
					}
				} else {
					hardware = hresp.GetInfo()
				}
			}

			out := cmd.OutOrStdout()
			if asJSON {
				data := make([]map[string]any, 0, len(nodes))
				for _, n := range nodes {
					entry := map[string]any{
						"name":       n.GetName(),
						"tier":       n.GetTier(),
						"ip":         n.GetIp(),
						"mac":        n.GetMac(),
						"models":     n.GetModels(),
						"backends":   n.GetBackends(),
						"warm_cache": n.GetWarmCache(),
					}
					if hw := hardware[n.GetName()]; hw != nil {
						entry["hardware"] = map[string]any{
							"cores":     hw.GetCores(),
							"memory_gb": hw.GetMemoryGb(),
							"has_gpu":   hw.GetHasGpu(),
						}
					}
					data = append(data, entry)
				}
				enc := json.NewEncoder(out)
				if !quiet {
					enc.SetIndent("", "  ")
				}
				return enc.Encode(data)
			}

			if len(nodes) == 0 {
				if !quiet {
					fmt.Fprintln(out, "No nodes registered.")
				}
				return nil
			}

			tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tTIER\tIP\tMODELS\tBACKENDS\tWARM\tCORES\tMEM(GB)\tGPU")
			for _, n := range nodes {
				models := joinOrDash(n.GetModels())
				backends := joinOrDash(n.GetBackends())
				warm := "no"
				if n.GetWarmCache() {
					warm = "yes"
				}
				cores, mem, gpu := "-", "-", "-"
				if hw := hardware[n.GetName()]; hw != nil {
					if hw.GetCores() > 0 {
						cores = fmt.Sprintf("%d", hw.GetCores())
					}
					if hw.GetMemoryGb() > 0 {
						mem = fmt.Sprintf("%d", hw.GetMemoryGb())
					}
					if hw.GetHasGpu() {
						gpu = "yes"
					} else {
						gpu = "no"
					}
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
					n.GetName(),
					n.GetTier(),
					firstNonEmpty(n.GetIp(), "-"),
					models,
					backends,
					warm,
					cores,
					mem,
					gpu,
				)
			}
			return tw.Flush()
		},
	}
	listCmd.Flags().BoolVar(&asJSON, "json", false, "print nodes as JSON")
	listCmd.Flags().DurationVar(&activeWindow, "active", 0, "only include nodes seen within the provided window (e.g. 2m)")
	listCmd.Flags().BoolVar(&skipHardware, "no-hardware", false, "skip hardware metadata lookup")

	nodesCmd.AddCommand(listCmd)
	return nodesCmd
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func joinOrDash(values []string) string {
	if len(values) == 0 {
		return "-"
	}
	joined := strings.Join(values, ",")
	if strings.TrimSpace(joined) == "" {
		return "-"
	}
	return joined
}

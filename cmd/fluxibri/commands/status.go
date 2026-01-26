// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"context"
	"fmt"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/cobra"
)

// NewStatusCommand returns the Cobra command that subscribes to job status events.
func NewStatusCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status <job_id>",
		Short: "Watch job status via Redis Pub/Sub",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			jobID := strings.TrimSpace(args[0])
			if jobID == "" {
				return fmt.Errorf("job_id required")
			}
			if err := config.LoadAll(); err != nil {
				return err
			}
			rdb := redis.NewClient(&redis.Options{
				Addr:        config.RedisAddr(),
				Password:    config.RedisPassword(),
				PoolSize:    config.RedisPoolSize(),
				PoolTimeout: config.RedisPoolTimeout(),
			})
			defer rdb.Close()

			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()

			initCtx, initCancel := context.WithTimeout(ctx, config.RedisPubSubTimeout())
			if hash, err := rdb.HGetAll(initCtx, "job_status:"+jobID).Result(); err == nil && len(hash) > 0 {
				if line := formatStatusHash(hash); line != "" {
					fmt.Fprintln(cmd.OutOrStdout(), line)
				}
			}
			initCancel()

			sub := rdb.Subscribe(ctx, "status:"+jobID)
			defer sub.Close()

			if _, err := sub.Receive(ctx); err != nil {
				return err
			}

			if !quiet {
				fmt.Fprintf(cmd.ErrOrStderr(), "Subscribed to status:%s\n", jobID)
			}

			ch := sub.Channel()
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case msg, ok := <-ch:
					if !ok {
						return nil
					}
					payload := strings.TrimSpace(msg.Payload)
					ev, err := DecodeStatusPayload(payload)
					if err != nil {
						if payload != "" {
							fmt.Fprintln(cmd.OutOrStdout(), payload)
						}
						continue
					}
					fmt.Fprintln(cmd.OutOrStdout(), formatStatusEvent(ev))
					if ev.Event == "COMPLETED" || ev.Event == "FAILED" {
						return nil
					}
				}
			}
		},
	}
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	return cmd
}

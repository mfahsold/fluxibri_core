package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

func newAPICmd(debug *bool) *cobra.Command {
	apiCmd := &cobra.Command{Use: "api", Short: "Interact with OpenAI bridge"}
	apiServerCmd := &cobra.Command{
		Use:   "server",
		Short: "Run the OpenAI-compatible API server",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := startGoProcess("./cmd/api_server", nil, *debug)
			if err != nil {
				return err
			}
			port := os.Getenv("API_PORT")
			if port == "" {
				port = "8100"
			}
			if err := waitForPort("localhost:"+port, 10*time.Second); err != nil {
				stopProcess(p)
				return err
			}
			sig := make(chan os.Signal, 1)
			signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
			<-sig
			stopProcess(p)
			return nil
		},
	}
	var chatStream bool
	apiChatCmd := &cobra.Command{
		Use:   "chat <text>",
		Short: "Send a chat prompt via the API server",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			port := os.Getenv("API_PORT")
			if port == "" {
				port = "8100"
			}
			url := "http://localhost:" + port + "/v1/chat/completions"
			body := map[string]any{"messages": []map[string]string{{"role": "user", "content": args[0]}}, "stream": chatStream}
			data, _ := json.Marshal(body)
			req, err := http.NewRequest("POST", url, bytes.NewReader(data))
			if err != nil {
				return err
			}
			req.Header.Set("Content-Type", "application/json")
			client := &http.Client{}
			resp, err := client.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if chatStream {
				scanner := bufio.NewScanner(resp.Body)
				for scanner.Scan() {
					line := strings.TrimPrefix(scanner.Text(), "data: ")
					if line == "[DONE]" {
						fmt.Println()
						break
					}
					if line == "" {
						continue
					}
					var m struct {
						Choices []struct {
							Delta struct {
								Content string `json:"content"`
							} `json:"delta"`
						} `json:"choices"`
					}
					if err := json.Unmarshal([]byte(line), &m); err == nil && len(m.Choices) > 0 {
						fmt.Print(m.Choices[0].Delta.Content)
					}
				}
				return scanner.Err()
			}
			var m struct {
				Choices []struct {
					Message struct {
						Content string `json:"content"`
					} `json:"message"`
				} `json:"choices"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
				return err
			}
			if len(m.Choices) > 0 {
				fmt.Println(m.Choices[0].Message.Content)
			}
			return nil
		},
	}
	apiChatCmd.Flags().BoolVar(&chatStream, "stream", false, "stream tokens as they arrive")
	apiCmd.AddCommand(apiServerCmd, apiChatCmd)
	return apiCmd
}

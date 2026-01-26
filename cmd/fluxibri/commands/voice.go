// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"

	voicepb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/voice"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/voice"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
)

// VoiceServiceRequest defines the parameters for the direct voice service attempt.
type VoiceServiceRequest struct {
	FilePath   string
	Language   string
	SampleRate int
	Channels   int
	Timeout    time.Duration
}

// OrchestratorRequest defines the parameters for the orchestrator fallback.
type OrchestratorRequest struct {
	FilePath   string
	Language   string
	Prompt     string
	SampleRate int
	Channels   int
	Timeout    time.Duration
}

// Segment is a simplified transcription fragment for CLI output.
type Segment struct {
	Start float32
	End   float32
	Text  string
}

// VoiceDeps holds injectable dependencies for the voice command.
type VoiceDeps struct {
	StatusFunc      func() voice.Status
	PrintStatus     func(io.Writer, voice.Status)
	RunStatusTUI    func(time.Duration) error
	ReadFile        func(string) ([]byte, error)
	VoiceServiceRun func(context.Context, VoiceServiceRequest) (string, error)
	OrchestratorRun func(context.Context, OrchestratorRequest) (string, []Segment, error)
	Now             func() time.Time
}

// NewVoiceCommand returns the voice helper command with status/transcribe subcommands.
func NewVoiceCommand(deps VoiceDeps) *cobra.Command {
	if deps.StatusFunc == nil {
		deps.StatusFunc = voice.StatusFromEnv
	}
	if deps.PrintStatus == nil {
		deps.PrintStatus = printVoiceStatus
	}
	if deps.ReadFile == nil {
		deps.ReadFile = os.ReadFile
	}
	if deps.RunStatusTUI == nil {
		deps.RunStatusTUI = func(time.Duration) error {
			return errors.New("voice status TUI not configured")
		}
	}
	if deps.VoiceServiceRun == nil {
		deps.VoiceServiceRun = func(ctx context.Context, req VoiceServiceRequest) (string, error) {
			addr := viper.GetString("VOICE_SERVICE_ADDR")
			if addr == "" {
				host := config.GetStringWithFallback("VOICE_SERVICE_HOST", "localhost")
				port := config.GetStringWithFallback("VOICE_SERVICE_PORT", "59052")
				addr = net.JoinHostPort(host, port)
			}
			if req.Timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, req.Timeout)
				defer cancel()
			}
			opts, err := GRPCDialOptions(addr)
			if err != nil {
				return "", err
			}
			conn, err := grpc.DialContext(ctx, addr, append(opts, grpc.WithBlock())...)
			if err != nil {
				return "", err
			}
			defer func() { _ = conn.Close() }()
			client := voicepb.NewVoiceServiceClient(conn)
			hctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
			_, err = client.Health(hctx, &voicepb.HealthRequest{})
			cancel()
			if err != nil {
				return "", err
			}
			data, err := deps.ReadFile(req.FilePath)
			if err != nil {
				return "", err
			}
			request := &voicepb.TranscribeAudioRequest{
				Audio: &voicepb.AudioBlob{
					Data:         data,
					Encoding:     voicepb.AudioEncoding_AUDIO_ENCODING_LINEAR16,
					SampleRateHz: int32(req.SampleRate),
					Channels:     int32(req.Channels),
				},
				LanguageHint: req.Language,
			}
			resp, err := client.TranscribeAudio(ctx, request)
			if err != nil {
				return "", err
			}
			return resp.GetTranscript(), nil
		}
	}
	if deps.OrchestratorRun == nil {
		deps.OrchestratorRun = func(ctx context.Context, req OrchestratorRequest) (string, []Segment, error) {
			addr := ResolveOrchestratorAddr()
			conn, err := DialOrchestrator(addr)
			if err != nil {
				return "", nil, err
			}
			defer func() { _ = conn.Close() }()
			if req.Timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, req.Timeout)
				defer cancel()
			}

			// Load audio file into memory
			audioData, err := os.ReadFile(req.FilePath)
			if err != nil {
				return "", nil, fmt.Errorf("failed to read audio file: %w", err)
			}

			// Create AudioBlob
			audioBlob := &voicepb.AudioBlob{
				Data:         audioData,
				Encoding:     voicepb.AudioEncoding_AUDIO_ENCODING_LINEAR16,
				SampleRateHz: int32(req.SampleRate),
				Channels:     int32(req.Channels),
			}

			client := voicepb.NewVoiceServiceClient(conn)
			resp, err := client.TranscribeAudio(ctx, &voicepb.TranscribeAudioRequest{
				Audio:        audioBlob,
				LanguageHint: req.Language,
			})
			if err != nil {
				return "", nil, err
			}

			// Response no longer has segments array in the new API
			return resp.GetTranscript(), nil, nil
		}
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}

	voiceCmd := &cobra.Command{Use: "voice", Short: "Voice transcription helpers"}

	var statusJSON bool
	var statusWatch bool
	var statusRefresh time.Duration
	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Inspect voice pipeline readiness",
		RunE: func(cmd *cobra.Command, args []string) error {
			if statusWatch {
				if statusRefresh <= 0 {
					statusRefresh = 5 * time.Second
				}
				return deps.RunStatusTUI(statusRefresh)
			}
			status := deps.StatusFunc()
			out := cmd.OutOrStdout()
			if statusJSON {
				enc := json.NewEncoder(out)
				if !quiet {
					enc.SetIndent("", "  ")
				}
				return enc.Encode(status)
			}
			deps.PrintStatus(out, status)
			return nil
		},
	}
	statusCmd.Flags().BoolVar(&statusJSON, "json", false, "print status as JSON")
	statusCmd.Flags().BoolVar(&statusWatch, "watch", false, "watch status in a live TUI")
	statusCmd.Flags().DurationVar(&statusRefresh, "refresh", 5*time.Second, "refresh interval when watching")

	var language string
	var prompt string
	var sampleRate int
	var channels int
	var timeout int
	transcribeCmd := &cobra.Command{
		Use:   "transcribe <audio-path>",
		Short: "Send an audio file for transcription (tries VoiceService, falls back to orchestrator)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			out := cmd.OutOrStdout()
			limit := time.Duration(timeout) * time.Second

			if transcript, err := deps.VoiceServiceRun(ctx, VoiceServiceRequest{
				FilePath:   args[0],
				Language:   language,
				SampleRate: sampleRate,
				Channels:   channels,
				Timeout:    limit,
			}); err == nil {
				fmt.Fprintln(out, strings.TrimSpace(transcript))
				return nil
			}

			transcript, segments, err := deps.OrchestratorRun(ctx, OrchestratorRequest{
				FilePath:   args[0],
				Language:   language,
				Prompt:     prompt,
				SampleRate: sampleRate,
				Channels:   channels,
				Timeout:    limit,
			})
			if err != nil {
				return err
			}
			fmt.Fprintln(out, strings.TrimSpace(transcript))
			for _, seg := range segments {
				fmt.Fprintf(out, "[%05.2f-%05.2f] %s\n", seg.Start, seg.End, seg.Text)
			}
			return nil
		},
	}
	transcribeCmd.Flags().StringVar(&language, "lang", "", "language hint (e.g. en)")
	transcribeCmd.Flags().StringVar(&prompt, "prompt", "", "optional initial prompt to steer transcription")
	transcribeCmd.Flags().IntVar(&sampleRate, "sample-rate", 0, "override sample rate (Hz)")
	transcribeCmd.Flags().IntVar(&channels, "channels", 0, "override channel count")
	transcribeCmd.Flags().IntVar(&timeout, "timeout", 90, "timeout in seconds")

	voiceCmd.AddCommand(statusCmd, transcribeCmd)
	return voiceCmd
}

func printVoiceStatus(w io.Writer, status voice.Status) {
	fmt.Fprintf(w, "Ready: %t\n", status.Ready)
	if status.BinaryExec != "" {
		fmt.Fprintf(w, "Binary: %s\n", status.BinaryExec)
	} else if status.BinaryPath != "" {
		fmt.Fprintf(w, "Binary: %s\n", status.BinaryPath)
	}
	if status.BinaryVersion != "" {
		fmt.Fprintf(w, "Binary version: %s\n", status.BinaryVersion)
	}
	if status.BinaryError != "" {
		fmt.Fprintf(w, "Binary issue: %s\n", status.BinaryError)
	}
	if status.ModelPath != "" {
		fmt.Fprintf(w, "Model: %s\n", status.ModelPath)
	}
	if status.ModelName != "" {
		fmt.Fprintf(w, "Model name: %s\n", status.ModelName)
	}
	if status.ModelSize > 0 {
		fmt.Fprintf(w, "Model size: %d bytes\n", status.ModelSize)
	}
	if status.ModelError != "" {
		fmt.Fprintf(w, "Model issue: %s\n", status.ModelError)
	}
	if status.FFmpegPath != "" {
		fmt.Fprintf(w, "FFmpeg: %s\n", status.FFmpegPath)
	}
	if status.FFmpegError != "" {
		fmt.Fprintf(w, "FFmpeg issue: %s\n", status.FFmpegError)
	}
	if status.Threads > 0 {
		fmt.Fprintf(w, "Threads: %d\n", status.Threads)
	}
	if status.Backend != "" {
		fmt.Fprintf(w, "Transcriber backend: %s\n", status.Backend)
	}
	if status.Corrector != "" {
		fmt.Fprintf(w, "Transcript corrector: %s\n", status.Corrector)
	}
	fmt.Fprintf(w, "Sample rate: %d Hz\n", status.SampleRate)
	fmt.Fprintf(w, "Channels: %d\n", status.Channels)
	if len(status.ExtraArgs) > 0 {
		fmt.Fprintf(w, "Extra args: %s\n", strings.Join(status.ExtraArgs, " "))
	}
	if status.TempDir != "" {
		fmt.Fprintf(w, "Temp dir: %s\n", status.TempDir)
	}
	if status.WakeSource != "" {
		if status.WakeKind != "" {
			fmt.Fprintf(w, "Wake source: %s (%s)\n", status.WakeSource, status.WakeKind)
		} else {
			fmt.Fprintf(w, "Wake source: %s\n", status.WakeSource)
		}
		if status.WakeLastUnix > 0 {
			fmt.Fprintf(w, "Last wake: %s\n", time.Unix(status.WakeLastUnix, 0).Format(time.RFC3339))
		}
		if status.WakeError != "" {
			fmt.Fprintf(w, "Wake issue: %s\n", status.WakeError)
		}
	} else {
		fmt.Fprintln(w, "Wake source: disabled")
	}
	if issues := status.Issues(); len(issues) > 0 {
		fmt.Fprintf(w, "Warnings: %s\n", strings.Join(issues, "; "))
	}
}

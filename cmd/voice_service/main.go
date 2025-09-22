package main

import (
	"context"
	"crypto/subtle"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/google/uuid"
	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/pkg/metrics"
	voice "github.com/mfahsold/llm_local/pkg/voice"
	"github.com/mfahsold/llm_local/pkg/voice/vad"
	"github.com/mfahsold/llm_local/pkg/voice/webrtc"
	"github.com/mfahsold/llm_local/pkg/voicesvc"
	voicepb "github.com/mfahsold/llm_local/proto/fluxibri/voice"
	"google.golang.org/grpc"
)

func main() {
	addrFlag := flag.String("addr", "", "listen address (overrides VOICE_SERVICE_ADDR)")
	flag.Parse()

	addr := *addrFlag
	if addr == "" {
		addr = voicesvc.AddrFromEnv()
	}
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to listen on %s: %v\n", addr, err)
		os.Exit(1)
	}
	srv := voicesvc.NewServer()

	// Graceful shutdown on SIGINT/SIGTERM.
	done := make(chan os.Signal, 1)
	signal.Notify(done, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		if err := srv.Serve(lis); err != nil {
			fmt.Fprintf(os.Stderr, "serve error: %v\n", err)
			os.Exit(1)
		}
	}()

	fmt.Printf("[voice_service] listening on %s\n", lis.Addr())

	// Optional: start a simple HTTP signaling endpoint for WebRTC offers when configured and enabled.
	sigAddr := os.Getenv("VOICE_SIGNAL_ADDR")
	if config.VoiceWebRTCEnabled() && sigAddr != "" {
		go func() {
			mux := http.NewServeMux()
			// Tiny demo page: lets a browser send an SDP offer
			mux.HandleFunc("/demo", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				_, _ = io.WriteString(w, demoHTML)
			})
			// POST /webrtc/offer -> returns SDP answer as plain text
			mux.HandleFunc("/webrtc/offer", func(w http.ResponseWriter, r *http.Request) {
				defer func() { _ = r.Body.Close() }()
				token := config.VoiceSignalToken()
				if token != "" {
					authz := strings.TrimSpace(r.Header.Get("Authorization"))
					expected := "Bearer " + token
					if subtle.ConstantTimeCompare([]byte(authz), []byte(expected)) != 1 {
						metrics.VoiceFallbacks.WithLabelValues("unauthorized").Inc()
						w.Header().Set("WWW-Authenticate", "Bearer")
						http.Error(w, "unauthorized", http.StatusUnauthorized)
						return
					}
				}
				// Dial our own gRPC endpoint for streaming once a VAD segment ends
				// Prefer 127.0.0.1 with the same port the gRPC server is listening on
				_, port, _ := net.SplitHostPort(lis.Addr().String())
				grpcAddr := net.JoinHostPort("127.0.0.1", port)
				// Build a lazy pipeline for one-shot transcribe when VAD closes an utterance
				pipeFactory := voicesvc.NewServer().PipelineFactory
				sileroModel := os.Getenv("SILERO_VAD_MODEL_PATH")
				detector := func() vad.Detector {
					if sileroModel != "" {
						d, err := vad.NewSilero(vad.SileroConfig{ModelPath: sileroModel, SampleRate: 16000})
						if err == nil {
							return d
						}
						fmt.Printf("[voice_service] Silero VAD unavailable (demo): %v\n", err)
					}
					return vad.NewEnergy(vad.Config{SampleRate: 16000, Channels: 1, WindowMs: 20, Threshold: 0.02, MaxSilenceMs: 300})
				}()
				defer detector.Close()
				var utterBuf []byte
				ctx := r.Context()
				ing, err := webrtc.NewIngest(webrtc.IngestConfig{SampleRate: 16000, Channels: 1}, func(pcm []byte) error {
					// Feed VAD and buffer during speech
					start, end := detector.Push(pcm)
					if start {
						utterBuf = utterBuf[:0]
					}
					if len(pcm) > 0 {
						utterBuf = append(utterBuf, pcm...)
					}
					if end && len(utterBuf) > 0 {
						// Transcribe the utterance via the existing pipeline in a goroutine
						data := make([]byte, len(utterBuf))
						copy(data, utterBuf)
						go func() {
							// Prefer gRPC streaming path for forward-compat; fallback to local pipeline if needed
							if err := transcribeViaGRPC(ctx, grpcAddr, data, 16000, 1); err != nil {
								metrics.VoiceFallbacks.WithLabelValues("grpc_stream_error").Inc()
								// Fallback to local pipeline
								_ = transcribeViaPipeline(ctx, pipeFactory, data, 16000, 1)
							}
						}()
						detector.Reset()
					}
					return nil
				})
				if err != nil {
					http.Error(w, err.Error(), http.StatusNotImplemented)
					return
				}
				answer, err := ing.Offer(r.Context(), r.Body)
				if err != nil {
					metrics.VoiceFallbacks.WithLabelValues("signal_offer_error").Inc()
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "application/sdp")
				if _, err := io.Copy(w, answer); err != nil {
					_ = ing.Close()
				}
				// keep ingest session alive; GC prevented by closure capture until client closes
			})
			fmt.Printf("[voice_service] WebRTC signaling on %s\n", sigAddr)
			_ = http.ListenAndServe(sigAddr, mux)
		}()
	} else if sigAddr != "" {
		fmt.Println("[voice_service] WebRTC signaling disabled by config")
	}
	<-done
	fmt.Println("[voice_service] shutting down")
}

// transcribeViaGRPC streams a single utterance PCM buffer to TranscribeStream.
func transcribeViaGRPC(ctx context.Context, addr string, pcm []byte, sampleRate, channels int) error {
	conn, err := grpc.Dial(addr, grpc.WithInsecure())
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	client := voicepb.NewVoiceServiceClient(conn)
	stream, err := client.TranscribeStream(ctx)
	if err != nil {
		return err
	}
	convID := uuid.NewString()
	// Send as a single chunk and mark last
	if err := stream.Send(&voicepb.AudioChunk{Data: pcm, Seq: 1, SampleRateHz: int32(sampleRate), Channels: int32(channels), ConversationId: convID}); err != nil {
		return err
	}
	if err := stream.Send(&voicepb.AudioChunk{Seq: 2, Last: true, SampleRateHz: int32(sampleRate), Channels: int32(channels), ConversationId: convID}); err != nil {
		return err
	}
	// Receive final event and print to stdout (placeholder)
	for {
		ev, err := stream.Recv()
		if err != nil {
			break
		}
		fmt.Printf("[webrtc] transcript: final=%v text=%q\n", ev.GetFinal(), ev.GetText())
		if ev.GetFinal() {
			break
		}
	}
	return nil
}

// transcribeViaPipeline writes PCM as a temp WAV and invokes the voice pipeline directly.
func transcribeViaPipeline(ctx context.Context, factory func() (*voice.Pipeline, error), pcm []byte, sampleRate, channels int) error {
	// Create temp WAV
	tmp, err := os.CreateTemp(os.TempDir(), "webrtc-utt-*.wav")
	if err != nil {
		return err
	}
	path := tmp.Name()
	ww, err := voicesvc.NewWAVWriter(tmp, sampleRate, channels)
	if err != nil {
		_ = tmp.Close()
		_ = os.Remove(path)
		return err
	}
	if _, err := ww.Write(pcm); err != nil {
		_ = ww.Close()
		_ = os.Remove(path)
		return err
	}
	if err := ww.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	defer func() { _ = os.Remove(path) }()
	pipe, err := factory()
	if err != nil {
		return err
	}
	defer func() { _ = pipe.Close() }()
	res, err := pipe.Process(ctx, voice.Job{JobID: "webrtc", AudioPath: path, SampleRate: sampleRate, Channels: channels})
	if err == nil {
		fmt.Printf("[webrtc] transcript: %s\n", res.Transcript)
	}
	return err
}

// demoHTML is a minimal browser page for manual signaling tests.
const demoHTML = `<!DOCTYPE html>
<meta charset="utf-8" />
<title>Fluxibri WebRTC Demo</title>
<style> body{font-family:sans-serif;max-width:680px;margin:2rem auto} pre{background:#f5f5f5;padding:1rem;border-radius:8px;white-space:pre-wrap}</style>
<h1>Fluxibri WebRTC Audio Demo</h1>
<p>Press Connect, allow mic, and speak. Server will log transcripts.</p>
<button id="go">Connect</button>
<pre id="log"></pre>
<script>
const log = (m)=>{ document.querySelector('#log').textContent += m+"\n" }
document.querySelector('#go').onclick = async () => {
  const pc = new RTCPeerConnection();
  const stream = await navigator.mediaDevices.getUserMedia({audio:true});
  for (const t of stream.getAudioTracks()) pc.addTrack(t, stream);
  const offer = await pc.createOffer();
  await pc.setLocalDescription(offer);
  const res = await fetch('/webrtc/offer', {method:'POST', body: offer.sdp, headers:{'Content-Type':'application/sdp'}});
  const answer = await res.text();
  await pc.setRemoteDescription({type:'answer', sdp:answer});
  log('Peer connected. Speak into the mic...');
};
</script>
`

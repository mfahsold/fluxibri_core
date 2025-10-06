// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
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

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/voicesvc"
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
	sigAddr := config.GetStringWithFallback("VOICE_SIGNAL_ADDR", "")
	if config.VoiceWebRTCEnabled() && sigAddr != "" {
		go func() {
			mux := http.NewServeMux()
			// Tiny demo page: lets a browser send an SDP offer
			mux.HandleFunc("/demo", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				if _, err := io.WriteString(w, demoHTML); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
				}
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
				offer, err := io.ReadAll(r.Body)
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				session, err := srv.StartWebRTCSession(r.Context(), string(offer))
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadGateway)
					return
				}
				w.Header().Set("Content-Type", "application/sdp")
				if _, err := io.WriteString(w, session.AnswerSDP); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
				}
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

---
title: "Voice gRPC Examples"
summary: Minimal Go client for TranscribeStream and a browser WebRTC handshake snippet
updated: 2025-09-24
---

This page complements the generated gRPC reference with working snippets you can adapt quickly.

Takeaway: Use `TranscribeStream` for low‑latency STT over gRPC; use the orchestrator’s `/api/v1/voice/webrtc/offer` for browser WebRTC negotiation.

## Go: TranscribeStream (duplex STT)

Sends 16 kHz mono PCM chunks and prints partial/final transcripts. For a quick start, use a WAV (LINEAR16) file and skip the 44‑byte header to get PCM.

```go
package main

import (
    "context"
    "encoding/binary"
    "fmt"
    "log"
    "os"
    "time"

    voicepb "github.com/mfahsold/fluxibri_core/proto/fluxibri/voice"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
)

func main() {
    addr := getenv("VOICE_SERVICE_ADDR", "127.0.0.1:59052")
    wav := "./sample.wav" // 16-bit PCM WAV, 16 kHz mono recommended

    // Dial voice service
    conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
    if err != nil { log.Fatalf("dial: %v", err) }
    defer conn.Close()
    client := voicepb.NewVoiceServiceClient(conn)

    // Open WAV and parse basic header (very minimal)
    f, err := os.Open(wav)
    if err != nil { log.Fatalf("open wav: %v", err) }
    defer f.Close()
    hdr := make([]byte, 44)
    if _, err := f.Read(hdr); err != nil { log.Fatalf("read hdr: %v", err) }
    ch := int(binary.LittleEndian.Uint16(hdr[22:24]))
    sr := int(binary.LittleEndian.Uint32(hdr[24:28]))

    // Start stream
    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()
    stream, err := client.TranscribeStream(ctx)
    if err != nil { log.Fatalf("TranscribeStream: %v", err) }

    // Receiver
    done := make(chan struct{})
    go func() {
        for {
            ev, err := stream.Recv()
            if err != nil { break }
            if ev.GetFinal() {
                fmt.Printf("FINAL: %s\n", ev.GetText())
            } else {
                fmt.Printf("partial: %s\n", ev.GetText())
            }
        }
        close(done)
    }()

    // Sender: stream file in small chunks
    buf := make([]byte, 3200) // ~100 ms at 16 kHz mono (2 bytes/sample)
    seq := int64(0)
    for {
        n, err := f.Read(buf)
        if n > 0 {
            seq++
            chunk := &voicepb.AudioChunk{
                Data:          append([]byte(nil), buf[:n]...),
                Seq:           seq,
                SampleRateHz:  int32(sr),
                Channels:      int32(ch),
                ConversationId: "demo-1",
            }
            if err := stream.Send(chunk); err != nil { log.Fatalf("send: %v", err) }
            time.Sleep(100 * time.Millisecond)
        }
        if err != nil { break }
    }
    _ = stream.CloseSend()
    <-done
}

func getenv(k, d string) string { if v := os.Getenv(k); v != "" { return v }; return d }
```

Notes
- Payload: LINEAR16 PCM in `AudioChunk.data`; set `sample_rate_hz` and `channels` per source.
- Backpressure: keep chunks small (~20–100 ms) for low latency.

## Browser: WebRTC offer/answer via orchestrator

Negotiate the browser mic track with the backend through the orchestrator’s bridge. Requires `VOICE_WEBRTC_ENABLED=1` and a reachable voice signaling target (`VOICE_SIGNAL_URL` or `VOICE_SIGNAL_ADDR`) on the backend.

```html
<button id="go">Connect</button>
<script>
const ORCH = 'http://localhost:9000';
const TOKEN = ''; // optional: set if VOICE_SIGNAL_TOKEN is configured server-side
document.getElementById('go').onclick = async () => {
  const pc = new RTCPeerConnection();
  const mic = await navigator.mediaDevices.getUserMedia({ audio: true });
  for (const t of mic.getAudioTracks()) pc.addTrack(t, mic);

  const offer = await pc.createOffer();
  await pc.setLocalDescription(offer);
  const res = await fetch(`${ORCH}/api/v1/voice/webrtc/offer`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/sdp', ...(TOKEN ? {Authorization: `Bearer ${TOKEN}`} : {}) },
    body: offer.sdp
  });
  if (!res.ok) { console.error('negotiation failed', await res.text()); return; }
  const answer = await res.text();
  await pc.setRemoteDescription({ type: 'answer', sdp: answer });
  console.log('Peer connected — speak into the mic');
};
</script>
```

Notes
- CORS: the orchestrator currently serves same‑origin UIs; for browser apps on a different origin, enable CORS accordingly.
- Tokens: when `VOICE_SIGNAL_TOKEN` is set, include `Authorization: Bearer <token>`.
- Direct signaling: you can post to the voice service at `http://$VOICE_SIGNAL_ADDR/webrtc/offer` for local tests (see the demo at `/demo`).

See also
- Generated gRPC reference: `docs/technical/reference/generated/grpc/voice.md`
- Design and build notes: `docs/technical/guides/WebRTC_Audio_Ingest.md`


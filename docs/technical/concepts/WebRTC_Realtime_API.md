---
title: WebRTC Realtime API
summary: How ephemeral tokens secure the voice channel between the Wails app and orchestrator.
updated: 2025-07-11
---

# WebRTC Realtime API

*A restless hummingbird hovers, eager to deliver sound without delay.*

OpenAI's new Realtime API relies on **WebRTC** to stream voice data directly in the browser. Rohan Paul's overview explains that "WebRTC powers OpenAI's latest Realtime API, enabling real-time voice interactions"【F:/tmp/webrtc_article.txt†L15-L16】. The approach uses a `RTCPeerConnection` to send microphone input and receive audio from the model, while a data channel exchanges events like text transcripts and function calls【F:/tmp/webrtc_article.txt†L24-L52】.

Security comes from short-lived tokens. The article highlights that "ephemeral API keys expire in 60 seconds" and a session lasts up to 30 minutes【F:/tmp/webrtc_article.txt†L138-L157】. A small server endpoint requests the token using your long-lived OpenAI key and passes it to the browser:

```javascript
app.get("/session", async (req, res) => {
  const response = await fetch("https://api.openai.com/v1/realtime/sessions", {
    headers: { "Authorization": `Bearer ${process.env.OPENAI_API_KEY}` },
  });
  const data = await response.json();
  res.send(data.client_secret.value);
});
```

- WebRTC adapts to unstable networks, ensuring smooth conversations even on poor connections【F:/tmp/webrtc_article.txt†L20-L20】.
- Ephemeral tokens enable fine-grained access control and session tracking【F:/tmp/webrtc_article.txt†L166-L166】.

## Connecting Wails to the orchestrator

In Fluxibri, the **Wails v3** desktop app could fetch an ephemeral token from the orchestrator and initiate the WebRTC connection in the browser view. The orchestrator acts as the secure middle layer, hiding the real OpenAI key and renewing tokens when needed.

A prototype flow:

1. User clicks "Start Conversation" in the Wails app.
2. Wails calls `/session` on the orchestrator to obtain a temporary token.
3. JavaScript in the web view establishes a `RTCPeerConnection` using that token and streams audio to OpenAI's endpoint.
4. The orchestrator optionally logs usage and session metadata for audit.

This reduces latency and avoids a separate relay service while keeping credentials safe. The existing `cmd/orchestrator` would only need a small handler to request tokens and proxy them back.

## Takeaway

A WebRTC channel with ephemeral tokens lets Fluxibri chat with GPT‑4o securely and with minimal latency. Integrating token retrieval into the orchestrator keeps keys hidden while the Wails app handles the browser-facing WebRTC logic.

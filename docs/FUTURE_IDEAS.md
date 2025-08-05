# Future Ideas

*A hummingbird dreams of future blossoms.*

- **Meaningful friction puzzle** – small challenge before posting to discourage bots.
- **Accessible modal controls** – add focus trapping and Escape key handling to `GuestbookModal` for better keyboard navigation.
- **Pixel graffiti jams** – 24h themed events to spark return visits.
- **"Stamp" signature layer** – optional mini NFT or hashed sticker per entry.
- **Decentral seed** – experiment with a JSON + PNG bundle so other PxlGb instances can sync.
- **Ethical onboarding** – manifesto screen clarifying community expectations.
- **Long-term open protocol** – explore federation between multiple guestbooks.
- **Noise controls for shader** – expose frequency and animation speed knobs for the new displacement noise.
- **Headless WebGL harness** – wire up a lightweight WebGL context so shader workers can be unit-tested without skips.

- **Passphrase generator** – offer optional strong passphrase generation with `autocomplete="new-password"` for improved security.
- **Subresource integrity for third-party scripts** – consider pinning or proxying hCaptcha assets to reduce the trust surface.

- **Exponential reconnect backoff** – reduce server load during repeated SSE failures.
- **Cross-origin isolation diagnostics** – expose a small UI indicator or e2e test that asserts `self.crossOriginIsolated` stays true and reports misconfigurations.
- **COEP `require-corp` evaluation** – explore switching from `credentialless` to `require-corp` once third-party assets can be served with proper CORS or CORP headers.
- **Minimal shader test page** – provide a standalone `/test-shader` route that runs the worker in isolation for easier debugging.
- **Test-friendly texture pipeline** – offer a stub or WASM-based `toktx` alternative so CI can run without native binaries.
- **Lightweight SvelteKit API layer** – mirror additional Go endpoints in-memory so the frontend can run entirely without the Go service during prototypes.
- **Automated dependency audits** – depcheck runs in CI; consider removing `node_modules` from version control to slim the repo.
- **Regular dependency freshness checks** – schedule `npm outdated` in CI to surface update opportunities early.
- **Network preflight diagnostics** – scriptable checks for proxy, certificate and general connectivity to surface issues before dependency installs.
- **pnpm workspaces** – explore migrating from npm to pnpm workspaces to streamline local package linking.

- **Pixel image moderation** – apply open-source NSFW detection to pixel uploads before storage.
- **WebGL capability telemetry** – record which WebGL versions clients support to guide adaptive rendering and a future WebGPU rollout.


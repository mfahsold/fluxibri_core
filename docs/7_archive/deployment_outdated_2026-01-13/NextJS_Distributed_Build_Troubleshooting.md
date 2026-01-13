---
title: "Next.js Distributed Build Troubleshooting"
summary: "Fix cache importer (registry) and next-intl instrumentation issues in distributed BuildKit builds"
updated: 2026-01-07
---

This guide resolves two common blockers when building Next.js apps against the Fluxibri cluster.

- Cache importer fails against local registry
- next-intl instrumentation path breaks during `npm run build`

## Cache Importer: Avoid `localhost`

When using BuildKit cache via registry:

```
--cache-to type=registry,ref=${FLUXIBRI_REGISTRY}/${IMAGE}:buildcache,mode=max \
--cache-from type=registry,ref=${FLUXIBRI_REGISTRY}/${IMAGE}:buildcache
```

Do not set `${FLUXIBRI_REGISTRY}` to `localhost:5000` or `127.0.0.1:5000` when using:
- a remote builder (`--driver remote`)
- a docker-container builder (separate network namespace)

Use the cluster endpoints instead:

- TLS (preferred): `registry.fluxibri.lan:5000` (requires installing the CA on your builder)
- HTTP (fallback): `192.168.1.12:5000` (no CA; for development only)

Linux-only optimization (docker-container builder):

```
docker buildx create --name fluxi --driver docker-container --driver-opt network=host --use
```

This makes the builder share the host network, so `localhost:5000` resolves to the host. Not available on macOS.

## next-intl + instrumentation

Ensure `next.config.ts` wires next-intl with the correct path and that Dockerfile copies the required files before build.

Example `next.config.ts`:

```ts
import createNextIntlPlugin from 'next-intl/plugin';

const withNextIntl = createNextIntlPlugin('./i18n/request.ts');

export default withNextIntl({
  experimental: { instrumentationHook: true },
});
```

Instrumentation example (`instrumentation.ts`):

```ts
import {createI18nMiddleware} from './i18n/request';

export function register() {
  // Custom tracing, etc.
}

export const middleware = createI18nMiddleware();
```

Minimal Dockerfile pattern:

```dockerfile
FROM node:20-alpine AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --legacy-peer-deps

FROM node:20-alpine AS builder
WORKDIR /app
# Copy configs and i18n/lib early for cache and build
COPY tsconfig.json next.config.ts tailwind.config.ts postcss.config.js ./
COPY i18n ./i18n
COPY lib ./lib
# Then app sources
COPY app ./app
COPY components ./components
COPY public ./public
RUN npm run build

FROM node:20-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production
COPY --from=builder /app/.next ./.next
COPY --from=builder /app/public ./public
COPY package.json ./
CMD ["node", ".next/standalone/server.js"]
```

Common pitfalls:
- Path in `createNextIntlPlugin()` must match the copied file path (`./i18n/request.ts`).
- If `module-not-found` persists, confirm the file exists in the builder stage: `RUN ls -R /app/i18n`.
- Avoid copying the entire repo at once before configs; it hurts cache reuse and can expose dev files.

## Quick checks

- `make registry-smoke` in `fluxibri_core` to validate registry endpoints.
- Verify cache ref uses `registry.fluxibri.lan:5000`, not `localhost:5000`.
- If using TLS: install the CA to `/etc/docker/certs.d/registry.fluxibri.lan:5000/ca.crt`.

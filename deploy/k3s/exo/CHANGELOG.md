# EXO Deployment Changelog

## 2026-01-18 - Stabilization Sprint

### Fixed
- **Registry routing**: Changed from NodePort (30500) to ClusterIP (10.43.173.243:5000) to avoid hairpin NAT issues
- **anyio import bug**: EXO upstream uses `__MemoryObjectStreamState` (double underscore) but anyio 4.11.0 exports `MemoryObjectStreamState` (no prefix). Dockerfile patches this at build time.
- **Missing dependencies**: Added `rustworkx>=0.15.0` and `hypercorn>=0.17.0` to Dockerfile
- **Multiprocessing spawn**: Patched to handle already-set context gracefully
- **Buildkit config**: Added ClusterIP to insecure registries in `buildkitd.concrete.toml`

### Infrastructure
- Created `scripts/ops/push-registries.sh` for IaC registry config distribution
- All nodes now use HTTP to ClusterIP for image pulls (except amd64 nodes need restart)

### Build Status
- ARM64: ✅ Built and pushed (`exo:latest-arm64`)
- AMD64: ⏳ Pending (transport error on first attempt)

### Next Steps
1. Complete AMD64 build
2. Create multi-arch manifest (`exo:latest`, `exo:tinygrad-0.12`)
3. Verify EXO cluster formation on all 8 nodes
4. Update push-registries.sh to handle Jetson's different username (codeaijetson)

### Lessons Learned
- EXO upstream is unstable - dependencies change frequently
- Always build multi-arch from the start
- ClusterIP is more reliable than NodePort for internal registry access

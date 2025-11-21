# Petals AI Swarm

**Status:** Experimental / Offline

The Petals integration allows for distributed inference of very large models (e.g., Llama-3-70B) across consumer hardware.

## Current Implementation

The Petals stack is currently managed via scripts rather than Kubernetes manifests.

See:
- `scripts/petals/start_petals_server.sh`
- `scripts/petals/join_petals_swarm.sh`

## Roadmap

Future work will containerize the Petals coordinator and workers into K3s manifests here.

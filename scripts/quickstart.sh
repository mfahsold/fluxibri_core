	# Update service image tags in compose file to use REGISTRY and TAG from .env
	if command -v yq >/dev/null 2>&1; then
		yq eval ".services |= with_entries(.value.image = \"${REGISTRY}/fluxibri-\(.key):${TAG}\")" -i "$COMPOSE_FILE"
	fi
	# Start the stack via docker compose
	docker compose --env-file "$COMPOSE_ENV" -f "$COMPOSE_FILE" -f "$OVERRIDE_FILE" up ${COMPOSE_UP_FLAGS:-"--detach"}
#!/usr/bin/env bash
set -euo pipefail
exec "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/bootstrap/quickstart.sh" "$@"

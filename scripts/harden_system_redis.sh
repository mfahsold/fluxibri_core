#!/usr/bin/env bash
set -euo pipefail

# Load .env and .env.local into the environment when present
set +u
if [ -f .env ]; then
  set -o allexport
  # shellcheck disable=SC1091
  source .env
  set +o allexport
fi
if [ -f .env.local ]; then
  set -o allexport
  # shellcheck disable=SC1091
  source .env.local
  set +o allexport
fi
set -u

# Harden a system-wide Redis Stack service by setting requirepass and safe binds.
# Requires: systemd (redis-stack-server), sudo privileges
# Uses REDIS_PASSWORD from environment (.env/.env.local).

systemctl_bin=systemctl
if ! command -v "$systemctl_bin" >/dev/null; then
  echo "systemctl not found; will attempt to create a user-level unit (systemctl --user) if available" >&2
fi

PASS=${REDIS_PASSWORD:-}
if [[ -z "$PASS" ]]; then
  echo "REDIS_PASSWORD is empty; set it in .env/.env.local before hardening" >&2
  exit 1
fi

SERVICE=""
CONF=""

# Prefer redis-stack-server; fallback to redis-server
if systemctl cat redis-stack-server >/dev/null 2>&1; then
  SERVICE="redis-stack-server"
  CONF=$(systemctl cat redis-stack-server | awk '/^ExecStart=/{for (i=1;i<=NF;i++){if ($i ~ /\.conf$/){print $i; exit}}}')
elif systemctl cat redis-server >/dev/null 2>&1; then
  SERVICE="redis-server"
  CONF="/etc/redis/redis.conf"
fi

if [[ -n "$SERVICE" ]]; then
  if [[ -z "$CONF" || ! -f "$CONF" ]]; then
    # common defaults for stack/server
    for c in /etc/redis-stack/redis-stack.conf /etc/redis/redis.conf; do
      if [[ -f "$c" ]]; then CONF="$c"; break; fi
    done
  fi
  if [[ -z "$CONF" || ! -f "$CONF" ]]; then
    echo "ℹ️  No static redis.conf detected for service $SERVICE — applying runtime settings via redis-cli (then CONFIG REWRITE)" >&2
    PORT="${REDIS_PORT:-6379}"
    if ! command -v redis-cli >/dev/null; then
      echo "redis-cli not found; cannot apply runtime hardening. Falling back to user-level service creation." >&2
    else
      # Try setting protected-mode and requirepass at runtime, then rewrite
      if redis-cli -h 127.0.0.1 -p "$PORT" ping >/dev/null 2>&1; then
        # Initial CONFIG without auth (server likely has no password yet)
        redis-cli -h 127.0.0.1 -p "$PORT" CONFIG SET protected-mode yes >/dev/null 2>&1 || true
        redis-cli -h 127.0.0.1 -p "$PORT" CONFIG SET requirepass "$PASS" >/dev/null 2>&1 || true
        # verify auth takes effect
        REDISCLI_AUTH="$PASS" redis-cli -h 127.0.0.1 -p "$PORT" ping >/dev/null 2>&1 && OK=1 || OK=0
        if [[ $OK -eq 1 ]]; then
          echo "✅ Runtime hardening applied (requirepass active). Attempting CONFIG REWRITE…"
          REDISCLI_AUTH="$PASS" redis-cli -h 127.0.0.1 -p "$PORT" CONFIG REWRITE >/dev/null 2>&1 || true
          echo "Done. Note: Without a known config path, persistence depends on CONFIG REWRITE support."
          exit 0
        else
          echo "⚠️  Runtime requirepass did not take effect; will create a user-level service instead." >&2
        fi
      else
        echo "redis on 127.0.0.1:$PORT did not respond to PING; continuing with user-level service." >&2
      fi
    fi
    # Fall-through to user-level unit if runtime hardening was not possible
    SERVICE=""
  fi
  echo "Hardening Redis config: $CONF (service: $SERVICE)"
  sudo cp -n "$CONF" "$CONF.bak" || true

  tmp=$(mktemp)
  trap 'rm -f "$tmp"' EXIT
  sudo cp "$CONF" "$tmp"

  # Ensure protected-mode yes, bind to loopback, and requirepass
  if grep -qE "^\s*protected-mode" "$tmp"; then
    sudo sed -i 's/^\s*protected-mode.*/protected-mode yes/' "$tmp"
  else
    echo "protected-mode yes" | sudo tee -a "$tmp" >/dev/null
  fi
  # Ensure port (optional)
  PORT="${REDIS_PORT:-6379}"
  if grep -qE '^\s*port\b' "$tmp"; then
    sudo sed -i "s/^\s*port.*/port $PORT/" "$tmp"
  else
    echo "port $PORT" | sudo tee -a "$tmp" >/dev/null
  fi
  # Bind loopback
  if ! grep -qE '^\s*bind\s+.*127\.0\.0\.1' "$tmp"; then
    echo "bind 127.0.0.1 ::1" | sudo tee -a "$tmp" >/dev/null
  fi
  # requirepass
  if grep -qE '^\s*requirepass\b' "$tmp"; then
    sudo sed -i "s/^\s*requirepass.*/requirepass $PASS/" "$tmp"
  else
    echo "requirepass $PASS" | sudo tee -a "$tmp" >/dev/null
  fi

  sudo mv "$tmp" "$CONF"
  sudo chown root:root "$CONF"
  echo "Restarting $SERVICE"
  sudo systemctl restart "$SERVICE"
else
  # No system service found: create a user-level service
  echo "No system redis service found; creating user-level systemd unit (~/.config/systemd/user/redis.service)"
  BIN=$(command -v redis-server || true)
  if [[ -z "$BIN" ]]; then
    echo "redis-server binary not found in PATH" >&2
    exit 1
  fi
  cfgdir="$HOME/.config/redis"
  mkdir -p "$cfgdir"
  CONF="$cfgdir/redis.conf"
  PORT="${REDIS_PORT:-6379}"
  {
    echo "protected-mode yes"
    echo "bind 127.0.0.1 ::1"
    echo "port $PORT"
    echo "requirepass $PASS"
    echo "dir $HOME/.local/share/redis"
  } > "$CONF"
  mkdir -p "$HOME/.config/systemd/user" "$HOME/.local/share/redis"
  unit="$HOME/.config/systemd/user/redis.service"
  cat > "$unit" <<EOF
[Unit]
Description=User Redis Server
After=network.target

[Service]
ExecStart=$BIN $CONF
Restart=on-failure

[Install]
WantedBy=default.target
EOF
  systemctl --user daemon-reload
  systemctl --user enable --now redis.service
fi

sleep 1
if command -v redis-cli >/dev/null; then
  if REDISCLI_AUTH="$PASS" redis-cli -h 127.0.0.1 -p "${REDIS_PORT:-6379}" ping >/dev/null 2>&1; then
    echo "✅ Redis hardened and reachable with password"
    exit 0
  else
    echo "⚠️  Redis restart or auth check failed; verify logs and config: $CONF" >&2
    exit 1
  fi
fi
echo "✅ Redis hardened (redis-cli not found; skipped ping)"

#!/usr/bin/env bash
# redis-check.sh – prüft die Erreichbarkeit des Redis-Servers
REDIS_HOST="${REDIS_HOST:=<IP-des-RPi5>}"   # Standard: IP des Raspberry Pi
REDIS_PORT="${REDIS_PORT:=6379}"            # Standard Redis-Port

echo "Prüfe Redis-Verbindung zu $REDIS_HOST:$REDIS_PORT ..."
if command -v redis-cli >/dev/null 2>&1; then
    # Nutze redis-cli, falls installiert:
    redis-cli -h "$REDIS_HOST" -p "$REDIS_PORT" -a "$REDIS_PASS" PING || {
        echo "❌ Redis nicht erreichbar (PING fehlgeschlagen)";
        exit 1; 
    }
else
    # Fallback: netcat auf Port (einfacher Verbindungscheck)
    nc -z -w 2 "$REDIS_HOST" "$REDIS_PORT" 2>/dev/null && \
        echo "✅ Redis-Port erreichbar" || \
        { echo "❌ Keine Verbindung zu Redis auf $REDIS_HOST:$REDIS_PORT"; exit 1; }
fi
echo "✅ Redis antwortet erfolgreich."

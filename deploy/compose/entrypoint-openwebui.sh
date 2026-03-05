#!/bin/bash
# OpenWebUI initialization wrapper
# Runs model initialization before starting OpenWebUI

set -e

echo "🚀 OpenWebUI Container Starting..."

# Wait for database to be ready
echo "⏳ Waiting for database..."
max_attempts=30
attempt=0
while [ $attempt -lt $max_attempts ]; do
    if python3 -c "import sqlite3; sqlite3.connect('/app/backend/data/webui.db').execute('SELECT 1 FROM sqlite_master LIMIT 1')" 2>/dev/null; then
        echo "✓ Database ready"
        break
    fi
    attempt=$((attempt + 1))
    sleep 1
done

# Initialize models if database is ready
if [ -f /tmp/init-models.py ]; then
    echo "📦 Initializing models..."
    python3 /tmp/init-models.py || echo "⚠️  Model initialization failed (non-critical)"
fi

# Continue with normal OpenWebUI startup
echo "🎯 Starting OpenWebUI..."
exec bash /app/start.sh

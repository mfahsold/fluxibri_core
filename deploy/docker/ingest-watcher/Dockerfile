# Fluxibri Ingest Watcher - Auto-ingest documents (Phase 2 DRY/KISS optimization)
FROM python:3.11-slim

LABEL maintainer="Fluxibri Core <core@fluxibri.ai>"
LABEL description="Auto-ingest watcher for OpenWebUI document uploads"

# Install system dependencies
RUN apt-get update && apt-get install -y \
    curl \
    postgresql-client \
    && rm -rf /var/lib/apt/lists/*

# Set working directory
WORKDIR /app

# Copy main script
COPY services/ingest_watcher.py .

# Install Python dependencies
RUN pip install --no-cache-dir \
    psycopg2-binary==2.9.9 \
    litellm==1.35.0 \
    pypdf==4.0.1 \
    tenacity==8.2.3

# Create upload directories
RUN mkdir -p /app/uploads /app/uploads/processed /app/uploads/failed

# Health check (check if process is running)
HEALTHCHECK --interval=30s --timeout=10s --retries=3 \
    CMD curl -f http://localhost:8000/health || exit 1 || (ps aux | grep ingest_watcher && exit 0 || exit 1)

# Run the watcher
CMD ["python3", "ingest_watcher.py"]

# SOTA 2026: Lean, multi-arch Python FastMCP environment
FROM python:3.12-slim

WORKDIR /app

# Install system dependencies for pgvector/psycopg2
RUN apt-get update && \
    apt-get install -y --no-install-recommends libpq-dev gcc curl && \
    rm -rf /var/lib/apt/lists/*

# Install Python requirements
COPY services/open-brain/mcp/requirements.txt .
# Add request library for ingestion script
RUN echo "requests>=2.31.0" >> requirements.txt && \
    pip install --no-cache-dir -r requirements.txt

# Copy source
COPY services/open-brain/ ./brain/

ENV PYTHONPATH=/app
# Default to stdio MCP transport
CMD ["python", "-m", "brain.mcp.server"]

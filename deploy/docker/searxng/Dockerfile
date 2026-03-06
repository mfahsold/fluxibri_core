# SearXNG MCP Server - Python-based wrapper for privacy-first web search
FROM python:3.12-slim

WORKDIR /app

# Install dependencies
RUN apt-get update && \
    apt-get install -y --no-install-recommends curl && \
    rm -rf /var/lib/apt/lists/*

# Copy requirements
COPY services/searxng-mcp/requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

# Copy source
COPY services/searxng-mcp/ ./searxng_mcp/

ENV PYTHONPATH=/app
ENV MCP_HOST=0.0.0.0
ENV MCP_PORT=8081
ENV SEARXNG_URL=http://searxng:8080

# Health check - test TCP connection (SSE server has no /health endpoint)
HEALTHCHECK --interval=30s --timeout=10s --retries=3 --start-period=10s \
    CMD python -c "import socket; s = socket.socket(); s.settimeout(2); s.connect(('127.0.0.1', ${MCP_PORT})); s.close()" || exit 1

# Run MCP server
CMD ["python", "-m", "searxng_mcp.server"]

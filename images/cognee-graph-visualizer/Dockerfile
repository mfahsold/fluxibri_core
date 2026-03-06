FROM python:3.11-slim

WORKDIR /app

# Install cognee with graph visualization dependencies
RUN pip install --no-cache-dir \
    cognee \
    fastapi \
    uvicorn \
    httpx

# Copy application code
COPY app.py /app/

# Expose port for the visualization API
EXPOSE 8001

# Run the FastAPI server
CMD ["uvicorn", "app:app", "--host", "0.0.0.0", "--port", "8001"]

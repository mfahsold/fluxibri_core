FROM python:3.12-slim

WORKDIR /app

COPY services/cognee_mcp_user_proxy.py /app/cognee_mcp_user_proxy.py

RUN pip install --no-cache-dir \
    fastapi==0.115.6 \
    uvicorn[standard]==0.32.1 \
    httpx==0.28.1 \
    prometheus-client==0.21.1 \
    pyjwt==2.10.1

EXPOSE 8010

CMD ["python", "/app/cognee_mcp_user_proxy.py"]

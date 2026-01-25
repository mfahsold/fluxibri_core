FROM python:3.11-slim

RUN apt-get update && apt-get install -y \
    libgl1 \
    libglib2.0-0 \
    libgomp1 \
    build-essential \
    python3-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY immich_ml-1.129.0-py3-none-any.whl .
RUN pip install immich_ml-1.129.0-py3-none-any.whl

ENV LD_LIBRARY_PATH=/usr/lib/axcl
ENV AXERA_LIBRARY_PATHS=/usr/lib/axcl

CMD ["python", "-m", "immich_ml"]

FROM rocm/pytorch:rocm6.0.2_ubuntu22.04_py3.10_pytorch_2.1.2

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    DATA_ROOT=/data \
    MODEL_PATH=/models \
    OUTPUT_PATH=/data/outputs \
    UPLOAD_PATH=/data/uploads \
    GRADIO_SERVER_NAME=0.0.0.0 \
    GRADIO_SERVER_PORT=7860 \
    DA3_DISABLE_XFORMERS=1 \
    HSA_OVERRIDE_GFX_VERSION=11.0.0

WORKDIR /app

# System dependencies
RUN apt-get update && apt-get install -y --no-install-recommends \
    git \
    wget \
    ffmpeg \
    libsm6 \
    libxext6 \
    libxrender-dev \
    libgl1-mesa-glx \
    && rm -rf /var/lib/apt/lists/*

# Clone Depth Anything 3
RUN git clone https://github.com/ByteDance-Seed/Depth-Anything-3.git /app/depth-anything-3

# Install Python dependencies without CUDA-only extras (xformers)
WORKDIR /app/depth-anything-3
RUN pip install --upgrade pip && \
    pip install --no-cache-dir \
        "gradio>=5" \
        "pillow>=9.0" \
        huggingface_hub \
        "numpy<2" \
        opencv-python \
        torchvision \
        einops \
        imageio \
        open3d \
        fastapi \
        uvicorn \
        requests \
        "typer>=0.9.0" \
        omegaconf \
        moviepy==1.0.3 \
        pillow_heif \
        safetensors \
        plyfile \
        trimesh \
        e3nn \
        evo \
        pre-commit && \
    pip install --no-cache-dir --no-deps -e .

WORKDIR /app

# Application source
COPY deploy/docker/depth-anything-v3/app.py /app/app.py

# Runtime directories
RUN mkdir -p ${MODEL_PATH} ${DATA_ROOT} ${OUTPUT_PATH} ${UPLOAD_PATH}

# Expose Gradio port
EXPOSE 7860

# Start Gradio app
CMD ["python", "/app/app.py"]

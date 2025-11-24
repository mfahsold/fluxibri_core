FROM dustynv/l4t-pytorch:r36.2.0

WORKDIR /app

# Install system dependencies
RUN apt-get update && apt-get install -y \
    git \
    libgl1 \
    libglib2.0-0 \
    && rm -rf /var/lib/apt/lists/*

# Clone ComfyUI
RUN git clone https://github.com/comfyanonymous/ComfyUI.git .

# Install ComfyUI dependencies
# Torch is already in the base image, so we skip it if possible or let pip handle it
# Force PyPI index to avoid timeout on jetson-ai-lab.dev
RUN pip install --no-cache-dir -r requirements.txt --index-url https://pypi.org/simple

# Clone Custom Node
WORKDIR /app/custom_nodes
RUN git clone https://github.com/Ltamann/ComfyUI-DepthAnythingV3-TBG.git

# Install Custom Node dependencies
WORKDIR /app/custom_nodes/ComfyUI-DepthAnythingV3-TBG
RUN pip install --no-cache-dir -r requirements.txt --index-url https://pypi.org/simple

# Go back to app root
WORKDIR /app

# Expose port
EXPOSE 8188

# Run ComfyUI
CMD ["python3", "main.py", "--listen", "0.0.0.0"]

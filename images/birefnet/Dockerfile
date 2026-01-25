# BiRefNet-HR Background Removal - ROCm/CUDA/CPU
# Simple CLI tool for high-quality background removal
#
# Usage:
#   docker run -v /path/to/images:/data birefnet:rocm /data/input.jpg /data/output.png
#   docker run -v /path/to/images:/data birefnet:rocm /data/input_dir /data/output_dir

ARG BASE_IMAGE=rocm/pytorch:rocm6.2_ubuntu22.04_py3.10_pytorch_release_2.3.0

FROM ${BASE_IMAGE}

# Install dependencies
RUN pip install --no-cache-dir \
    transformers \
    pillow \
    kornia \
    huggingface_hub \
    einops \
    timm

# Download model at build time (faster container startup)
RUN python3 -c "from transformers import AutoModelForImageSegmentation; \
    AutoModelForImageSegmentation.from_pretrained('ZhengPeng7/BiRefNet_HR', trust_remote_code=True)"

# Copy CLI script
COPY rmbg /usr/local/bin/rmbg
RUN chmod +x /usr/local/bin/rmbg

WORKDIR /data
ENTRYPOINT ["/usr/local/bin/rmbg"]
CMD ["--help"]

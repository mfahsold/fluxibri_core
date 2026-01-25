FROM rocm/pytorch:latest

WORKDIR /app

# Install system dependencies
RUN apt-get update && apt-get install -y \
    git \
    libgl1 \
    libglib2.0-0 \
    && rm -rf /var/lib/apt/lists/*

# Install Python dependencies
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

# Install diffusers from git as requested
RUN pip install git+https://github.com/huggingface/diffusers

COPY app.py .

EXPOSE 7869

ENV HSA_OVERRIDE_GFX_VERSION=11.0.0

CMD ["python3", "app.py"]

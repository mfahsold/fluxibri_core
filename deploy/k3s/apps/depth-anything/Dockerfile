FROM python:3.10-slim

WORKDIR /app

# Install system dependencies
RUN apt-get update && apt-get install -y \
    git \
    libgl1 \
    libglib2.0-0 \
    gcc \
    g++ \
    cmake \
    build-essential \
    && rm -rf /var/lib/apt/lists/*

# Install Python dependencies
COPY requirements.txt .

# Install torch (CPU version for compatibility/size)
RUN pip install --no-cache-dir torch torchvision --index-url https://download.pytorch.org/whl/cpu

# Install app dependencies
RUN pip install --no-cache-dir -r requirements.txt

# Install Depth Anything V3
RUN pip install --no-cache-dir git+https://github.com/ByteDance-Seed/Depth-Anything-3

# Copy app code
COPY app.py .

# Expose port
EXPOSE 8000

# Run app
CMD ["python", "app.py"]

FROM pytorch/pytorch:2.2.0-cuda12.1-cudnn8-runtime

WORKDIR /app

# Install system dependencies
RUN apt-get update && apt-get install -y libgl1-mesa-glx libglib2.0-0 git && rm -rf /var/lib/apt/lists/*

# Clone the official V3 repository
RUN git clone https://github.com/ByteDance-Seed/Depth-Anything-3.git .

# Install Python dependencies
# Note: V3 requires specific versions, we install from the repo
RUN pip install --no-cache-dir -e .
RUN pip install --no-cache-dir gradio

# Expose Gradio port
EXPOSE 7860

# Create a simple Gradio app for V3 if one doesn't exist in the repo root
# (The repo has an app.py, but we ensure we use the right entrypoint)
CMD ["python", "app.py", "--port", "7860", "--listen"]

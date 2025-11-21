FROM pytorch/pytorch:2.2.0-cuda12.1-cudnn8-runtime

WORKDIR /app

# Install system dependencies for OpenCV
RUN apt-get update && apt-get install -y libgl1-mesa-glx libglib2.0-0 git && rm -rf /var/lib/apt/lists/*

# Clone the official V2 repository
RUN git clone https://github.com/DepthAnything/Depth-Anything-V2.git .

# Install Python dependencies
RUN pip install --no-cache-dir -r requirements.txt gradio

# Expose Gradio port
EXPOSE 7860

# Run the Gradio app
CMD ["python", "app.py", "--port", "7860", "--listen"]

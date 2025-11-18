FROM pytorch/pytorch:2.4.0-cuda12.1-cudnn9-runtime

WORKDIR /app

# System dependencies
RUN apt-get update && apt-get install -y \
    git \
    wget \
    ffmpeg \
    libsm6 \
    libxext6 \
    libxrender-dev \
    libgl1-mesa-glx \
    && rm -rf /var/lib/apt/lists/*

# Clone repository
RUN git clone https://github.com/DepthAnything/Depth-Anything-V2.git /app/depth-anything-v2

# Install Python dependencies
WORKDIR /app
RUN pip install --no-cache-dir gradio opencv-python pillow numpy huggingface-hub timm

# Create directories
RUN mkdir -p /models /outputs /uploads

# Expose Gradio port
EXPOSE 7860

# Environment variables
ENV GRADIO_SERVER_NAME=0.0.0.0
ENV GRADIO_SERVER_PORT=7860
ENV MODEL_PATH=/models
ENV OUTPUT_PATH=/outputs

# Create a simple Gradio app
RUN cat > /app/app.py << 'EOF'
import gradio as gr
import cv2
import numpy as np
import torch
from PIL import Image
import os
from huggingface_hub import hf_hub_download
import sys

sys.path.append('/app/depth-anything-v2')

# Import Depth Anything V2
from depth_anything_v2.dpt import DepthAnythingV2

# Model size from environment
MODEL_SIZE = os.getenv("MODEL_SIZE", "small").lower()
MODEL_CONFIGS = {
    'small': {'encoder': 'vits', 'features': 64, 'out_channels': [48, 96, 192, 384]},
    'base': {'encoder': 'vitb', 'features': 128, 'out_channels': [96, 192, 384, 768]},
    'large': {'encoder': 'vitl', 'features': 256, 'out_channels': [256, 512, 1024, 1024]}
}

# Initialize model
device = 'cuda' if torch.cuda.is_available() else 'cpu'
print(f"Using device: {device}")
print(f"Loading model size: {MODEL_SIZE}")

config = MODEL_CONFIGS[MODEL_SIZE]
model = DepthAnythingV2(**config)

# Download model weights
model_name = f"depth_anything_v2_{MODEL_SIZE}.pth"
model_path = os.path.join("/models", model_name)

if not os.path.exists(model_path):
    print(f"Downloading {model_name}...")
    hf_hub_download(
        repo_id=f"depth-anything/Depth-Anything-V2-{MODEL_SIZE.capitalize()}",
        filename=model_name,
        local_dir="/models"
    )

# Load model weights
model.load_state_dict(torch.load(model_path, map_location=device))
model = model.to(device).eval()

def predict_depth(image):
    """Generate depth map from input image"""
    if image is None:
        return None

    # Convert to numpy array
    if isinstance(image, Image.Image):
        image = np.array(image)

    # Get depth prediction
    with torch.no_grad():
        depth = model.infer_image(image)

    # Normalize depth for visualization
    depth_normalized = (depth - depth.min()) / (depth.max() - depth.min()) * 255.0
    depth_normalized = depth_normalized.astype(np.uint8)

    # Apply colormap
    depth_colored = cv2.applyColorMap(depth_normalized, cv2.COLORMAP_INFERNO)

    return depth_colored

# Gradio Interface
with gr.Blocks(title="Depth Anything V2 - Fluxibri") as demo:
    gr.Markdown("# Depth Anything V2 - 3D Depth Estimation")
    gr.Markdown("Upload an image to generate a depth map.")

    with gr.Row():
        with gr.Column():
            input_image = gr.Image(label="Input Image", type="numpy")
            submit_btn = gr.Button("Generate Depth Map", variant="primary")

        with gr.Column():
            output_depth = gr.Image(label="Depth Map")

    submit_btn.click(
        fn=predict_depth,
        inputs=[input_image],
        outputs=[output_depth]
    )

if __name__ == "__main__":
    demo.launch(
        server_name="0.0.0.0",
        server_port=7860,
        share=False
    )
EOF

# Start Gradio app
CMD ["python", "/app/app.py"]

import os
import cv2
import torch
import numpy as np
import tempfile
from fastapi import FastAPI, UploadFile, File, HTTPException
from fastapi.responses import Response
from depth_anything_3.api import DepthAnything3
import uvicorn

app = FastAPI(title="Depth Anything V3 API")

# Configuration
# Models: DA3-SMALL, DA3-BASE, DA3-LARGE, DA3-GIANT, DA3NESTED-GIANT-LARGE
MODEL_NAME = os.getenv("MODEL_NAME", "DA3-SMALL") 
DEVICE = 'cuda' if torch.cuda.is_available() else 'cpu'

print(f"Loading Depth Anything V3 ({MODEL_NAME}) on {DEVICE}...")

# Initialize Model
try:
    # The API expects a HuggingFace repo ID or local path
    hf_repo = f"depth-anything/{MODEL_NAME}"
    
    # If running offline, ensure models are mounted at /app/checkpoints
    if os.path.exists(f"/app/checkpoints/{MODEL_NAME}"):
        hf_repo = f"/app/checkpoints/{MODEL_NAME}"
        print(f"Using local checkpoint: {hf_repo}")
    
    model = DepthAnything3.from_pretrained(hf_repo)
    model = model.to(device=DEVICE).eval()
    print("Model loaded successfully.")
except Exception as e:
    print(f"Error loading model: {e}")
    model = None

@app.get("/health")
def health():
    if model is None:
        return {"status": "error", "message": "Model not loaded"}
    return {"status": "ok", "model": MODEL_NAME, "device": DEVICE}

@app.post("/depth")
async def predict_depth(file: UploadFile = File(...)):
    if model is None:
        raise HTTPException(status_code=503, detail="Model not loaded")
        
    try:
        # Save uploaded file to temp
        with tempfile.NamedTemporaryFile(delete=False, suffix=".png") as tmp:
            content = await file.read()
            tmp.write(content)
            tmp_path = tmp.name
        
        # Inference
        prediction = model.inference([tmp_path])
        
        # Cleanup temp file
        os.unlink(tmp_path)
        
        # prediction.depth is [N, H, W] float32
        depth = prediction.depth[0] 
        
        # Normalize to 0-255 uint8
        if depth.max() > depth.min():
            depth_normalized = (depth - depth.min()) / (depth.max() - depth.min()) * 255.0
        else:
            depth_normalized = depth * 0
            
        depth_uint8 = depth_normalized.astype(np.uint8)
        
        # Encode to PNG
        success, encoded_image = cv2.imencode('.png', depth_uint8)
        if not success:
            raise HTTPException(status_code=500, detail="Failed to encode output image")
            
        return Response(content=encoded_image.tobytes(), media_type="image/png")
        
    except Exception as e:
        print(f"Inference error: {e}")
        raise HTTPException(status_code=500, detail=str(e))

if __name__ == "__main__":
    uvicorn.run(app, host="0.0.0.0", port=8000)

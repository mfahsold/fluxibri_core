import os
import time
import base64
import requests
import subprocess
import glob
import shutil

# Configuration
BASE_URL = "http://localhost:8097"
CHAT_URL = f"{BASE_URL}/v1/chat/completions"
# Using a reliable video (Sintel trailer, small snippet) or similar
VIDEO_URL = "https://media.w3.org/2010/05/sintel/trailer.mp4"
# Local fallback image is preferred
IMAGE_PATH_LOCAL = "docs/assets/fluxibri_logo1.png"

def get_model_id():
    try:
        url = f"{BASE_URL}/v1/models"
        resp = requests.get(url)
        if resp.status_code == 200:
            data = resp.json()
            if 'data' in data and len(data['data']) > 0:
                model_id = data['data'][0]['id']
                print(f"Detected model: {model_id}")
                return model_id
    except Exception as e:
        print(f"Warning: Could not list models ({e}). Using default 'performance-v2'")
    return "performance-v2"

def download_file(url, filename):
    print(f"Downloading {filename}...")
    headers = {'User-Agent': 'Mozilla/5.0'}
    try:
        response = requests.get(url, headers=headers, stream=True, timeout=15)
        if response.status_code == 200:
            with open(filename, 'wb') as f:
                shutil.copyfileobj(response.raw, f)
            print(f"Downloaded {filename}")
            return True
        else:
            print(f"Failed to download {filename}: {response.status_code}")
            return False
    except Exception as e:
        print(f"Download error: {e}")
        return False

def encode_image(image_path):
    with open(image_path, "rb") as image_file:
        return base64.b64encode(image_file.read()).decode('utf-8')

def extract_frames(video_path, output_folder, num_frames=5):
    if os.path.exists(output_folder):
        shutil.rmtree(output_folder)
    os.makedirs(output_folder)
    
    # Extract frames (1 every 5 seconds or so to get variety, or fps=0.5)
    # Using fps=0.5 for Sintel trailer which is ~50s long -> ~25 frames, take first few
    subprocess.run([
        "ffmpeg", "-i", video_path, 
        "-vf", f"fps=0.5,scale=320:-1", 
        f"{output_folder}/frame_%03d.jpg"
    ], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    
    frames = sorted(glob.glob(f"{output_folder}/*.jpg"))[:num_frames]
    return frames

def test_image_inference(model_id):
    print("\n--- Testing Image Inference ---")
    image_path = IMAGE_PATH_LOCAL
    
    if not os.path.exists(image_path):
        print(f"Local image {image_path} not found. Skipping image test.")
        return

    base64_image = encode_image(image_path)
    
    # Check if png
    mime_type = "image/png" if image_path.endswith(".png") else "image/jpeg"

    payload = {
        "model": model_id,
        "messages": [
            {
                "role": "user",
                "content": [
                    {
                        "type": "text",
                        "text": "What is in this image? Describe it detail."
                    },
                    {
                        "type": "image_url",
                        "image_url": {
                            "url": f"data:{mime_type};base64,{base64_image}"
                        }
                    }
                ]
            }
        ],
        "max_tokens": 300,
        "temperature": 0.1
    }
    
    try:
        print("Sending request...")
        start = time.time()
        response = requests.post(CHAT_URL, json=payload, timeout=60)
        dur = time.time() - start
        if response.status_code == 200:
            print(f"Response ({dur:.2f}s):")
            print(response.json()['choices'][0]['message']['content'])
        else:
            print(f"Error: {response.status_code} - {response.text}")
    except Exception as e:
        print(f"Connection error: {e}")

def test_video_inference(model_id):
    print("\n--- Testing Video Inference (via Frames) ---")
    video_file = "test_video.mp4"
    if not os.path.exists(video_file):
        success = download_file(VIDEO_URL, video_file)
        if not success:
            print("Skipping video test due to download failure.")
            return

    frames = extract_frames(video_file, "frames", num_frames=6)
    if not frames:
        print("No frames extracted. Skipping.")
        return
        
    print(f"Extracted {len(frames)} frames for inference.")
    
    content = [
        {"type": "text", "text": "Describe the events in this video based on the frames provided."}
    ]
    
    for frame_path in frames:
        base64_frame = encode_image(frame_path)
        content.append({
            "type": "image_url",
            "image_url": {
                "url": f"data:image/jpeg;base64,{base64_frame}"
            }
        })
        
    payload = {
        "model": model_id,
        "messages": [
            {"role": "user", "content": content}
        ],
        "max_tokens": 400,
        "temperature": 0.1
    }
    
    try:
        print("Sending request (this may take longer due to multiple images)...")
        start = time.time()
        response = requests.post(CHAT_URL, json=payload, timeout=120)
        dur = time.time() - start
        if response.status_code == 200:
            print(f"Response ({dur:.2f}s):")
            print(response.json()['choices'][0]['message']['content'])
        else:
            print(f"Error: {response.status_code} - {response.text}")
    except Exception as e:
        print(f"Connection error: {e}")

if __name__ == "__main__":
    # Check if we can reach the server
    try:
        print(f"Checking connection to {BASE_URL}...")
        requests.get(f"{BASE_URL}/health", timeout=5)
        print("Connection OK.")
    except:
        print("Warning: Could not connect to /health. Is port-forward running? (kubectl port-forward ...)")
        # Proceed anyway, maybe /health is different path or auth protected (it shouldn't be)
    
    model_id = get_model_id()
    test_image_inference(model_id)
    test_video_inference(model_id)

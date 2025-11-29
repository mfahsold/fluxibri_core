import os
import random
import json
import requests
import numpy as np
import librosa
from moviepy.editor import VideoFileClip, AudioFileClip, concatenate_videoclips, ImageClip, CompositeVideoClip, TextClip
from scenedetect import VideoManager, SceneManager
from scenedetect.detectors import ContentDetector
from tqdm import tqdm

import subprocess

# Configuration
INPUT_DIR = "/data/input"
MUSIC_DIR = "/data/music"
ASSETS_DIR = "/data/assets"
OUTPUT_DIR = "/data/output"
TEMP_DIR = "/tmp"
OLLAMA_HOST = os.environ.get("OLLAMA_HOST", "http://host.docker.internal:11434")
OLLAMA_MODEL = os.environ.get("OLLAMA_MODEL", "llava")
ENABLE_AI_FILTER = os.environ.get("ENABLE_AI_FILTER", "false").lower() == "true"
CUT_STYLE = os.environ.get("CUT_STYLE", "dynamic").lower() # fast, hyper, slow, dynamic
STABILIZE = os.environ.get("STABILIZE", "false").lower() == "true"
UPSCALE = os.environ.get("UPSCALE", "false").lower() == "true" # AI Upscaling (Slow!)
ENHANCE = os.environ.get("ENHANCE", "true").lower() == "true" # Color/Sharpness (Fast)
NUM_VARIANTS = int(os.environ.get("NUM_VARIANTS", "1"))

def get_files(directory, extensions):
    return [os.path.join(directory, f) for f in os.listdir(directory) if f.lower().endswith(extensions)]

def detect_scenes(video_path, threshold=30.0):
    """Use PySceneDetect to find cuts in the raw video."""
    print(f"🎬 Detecting scenes in {os.path.basename(video_path)}...")
    video_manager = VideoManager([video_path])
    scene_manager = SceneManager()
    scene_manager.add_detector(ContentDetector(threshold=threshold))
    video_manager.start()
    scene_manager.detect_scenes(frame_source=video_manager)
    scene_list = scene_manager.get_scene_list()
    video_manager.release()
    
    # Convert to (start, end) in seconds
    scenes = []
    for scene in scene_list:
        start, end = scene
        scenes.append((start.get_seconds(), end.get_seconds()))
    print(f"   Found {len(scenes)} scenes.")
    
    # If no scenes were detected (single shot), use the whole video
    if not scenes:
        try:
            clip = VideoFileClip(video_path)
            duration = clip.duration
            clip.close()
            print(f"   ⚠️ No cuts detected. Using full video ({duration:.1f}s).")
            return [(0.0, duration)]
        except Exception as e:
            print(f"   ❌ Could not read video duration: {e}")
            return []
            
    return scenes

def analyze_image_quality(image_path):
    """Ask Ollama (LLaVA) if this image is good for a gallery video."""
    if not ENABLE_AI_FILTER:
        return True
        
    prompt = "Is this image high quality, in focus, and suitable for an art gallery video? Answer only YES or NO."
    
    try:
        with open(image_path, 'rb') as f:
            img_data = f.read()
            # This is a simplified example. In reality, you'd base64 encode or use the Ollama API correctly.
            # For this 'streamlined' worker, we might skip the actual API call if it's too complex to setup without deps.
            # But let's assume standard Ollama API.
            import base64
            b64_img = base64.b64encode(img_data).decode('utf-8')
            
            payload = {
                "model": OLLAMA_MODEL,
                "prompt": prompt,
                "images": [b64_img],
                "stream": False
            }
            response = requests.post(f"{OLLAMA_HOST}/api/generate", json=payload)
            if response.status_code == 200:
                ans = response.json().get("response", "").strip().upper()
                print(f"   🤖 AI says: {ans}")
                return "YES" in ans
    except Exception as e:
        print(f"   ⚠️ AI Analysis failed: {e}")
        return True # Default to keep if AI fails
    return True

def get_beat_times(audio_path):
    """Use Librosa to find beat times."""
    print(f"🎵 Analyzing beat structure of {os.path.basename(audio_path)}...")
    y, sr = librosa.load(audio_path)
    tempo, beat_frames = librosa.beat.beat_track(y=y, sr=sr)
    
    # Handle tempo being an array (newer librosa versions)
    if isinstance(tempo, np.ndarray):
        tempo = tempo.item()
        
    beat_times = librosa.frames_to_time(beat_frames, sr=sr)
    print(f"   Tempo: {tempo:.1f} BPM, Detected {len(beat_times)} beats.")
    return beat_times, tempo

def create_montage(variant_id=1):
    print(f"\n🎬 Starting Montage Variant #{variant_id}")
    
    # 1. Load Music
    music_files = get_files(MUSIC_DIR, ('.mp3', '.wav'))
    if not music_files:
        print("❌ No music found in /data/music")
        return
    
    # Pick a random track if multiple exist, or rotate through them based on variant_id
    music_index = (variant_id - 1) % len(music_files)
    music_path = music_files[music_index]
    
    beat_times, tempo = get_beat_times(music_path)
    
    # 2. Load Videos & Detect Scenes
    video_files = get_files(INPUT_DIR, ('.mp4', '.mov'))
    if not video_files:
        print("❌ No videos found in /data/input")
        return
        
    all_scenes = [] # List of (video_path, start, end, duration)
    
    for v_path in video_files:
        scenes = detect_scenes(v_path)
        for start, end in scenes:
            duration = end - start
            if duration > 1.0: # Ignore tiny clips
                all_scenes.append({
                    'path': v_path,
                    'start': start,
                    'end': end,
                    'duration': duration,
                    'usage_count': 0  # Track how often this scene is used
                })
    
    random.shuffle(all_scenes) # Mix it up
    
    # 3. Assemble Timeline
    clips = []
    current_time = 0
    beat_idx = 0
    
    audio_clip = AudioFileClip(music_path)
    target_duration = audio_clip.duration
    
    print("✂️  Assembling cuts...")
    
    last_used_path = None
    
    # Dynamic Cut Patterns (in beats) for "experienced editor" feel
    # These patterns create rhythm and variety
    cut_patterns = [
        [4, 4, 4, 4],       # Steady pace
        [2, 2, 4, 8],       # Accelerate then hold (build-up)
        [8, 4, 2, 2],       # Long shot into fast cuts
        [2, 2, 2, 2],       # Energetic steady
        [1, 1, 2, 4],       # Rapid fire start
        [4, 2, 1, 1, 8],    # Complex phrase
    ]
    current_pattern = random.choice(cut_patterns)
    pattern_idx = 0

    while current_time < target_duration and all_scenes:
        # Determine cut length based on beats and style
        
        if CUT_STYLE == "fast":
            # Energetic: Cut every 2 beats (half bar), or 4 if tempo is very fast
            beats_per_cut = 2
            if tempo > 130: beats_per_cut = 4
            
        elif CUT_STYLE == "hyper":
            # TikTok Style: Cut every beat or every 2 beats
            beats_per_cut = 1 if random.random() > 0.5 else 2
            
        elif CUT_STYLE == "slow":
            # Gallery/Museum Style: Long takes (8 or 16 beats)
            beats_per_cut = 8
            if tempo > 100: beats_per_cut = 16
            
        else: # "dynamic" (Default) - Use Patterns
            beats_per_cut = current_pattern[pattern_idx]
            pattern_idx += 1
            
            # Cycle pattern
            if pattern_idx >= len(current_pattern):
                current_pattern = random.choice(cut_patterns)
                pattern_idx = 0
            
            # Tempo adjustments
            if tempo > 130 and beats_per_cut < 2: beats_per_cut = 2 # Too fast for 1 beat
            if tempo < 80 and beats_per_cut > 4: beats_per_cut = 4  # Too slow for 8 beats
        
        # Find the time of the next cut
        target_beat_idx = beat_idx + beats_per_cut
        if target_beat_idx >= len(beat_times):
            cut_duration = target_duration - current_time
        else:
            cut_duration = beat_times[target_beat_idx] - beat_times[beat_idx]
            
        # Find a scene that fits
        # Filter scenes that are long enough
        valid_scenes = [s for s in all_scenes if s['duration'] >= cut_duration]
        
        if not valid_scenes:
            print("   ⚠️ No more footage long enough for this cut. Stopping.")
            break
            
        # INTELLIGENT SELECTION:
        # 1. Sort by usage count (prefer unused clips)
        # 2. Filter out the last used video file to avoid jump cuts
        
        valid_scenes.sort(key=lambda s: s['usage_count'])
        
        # Consider the top 50% least used clips to maintain some randomness
        # but heavily biased towards unused ones.
        candidate_pool_size = max(3, len(valid_scenes) // 2)
        candidates = valid_scenes[:candidate_pool_size]
        
        # Try to find a candidate from a different video file
        non_repeating = [s for s in candidates if s['path'] != last_used_path]
        
        if non_repeating:
            selected_scene = random.choice(non_repeating)
        else:
            # If we must repeat (or only 1 video exists), pick any from the best candidates
            selected_scene = random.choice(candidates)

        selected_scene['usage_count'] += 1
        last_used_path = selected_scene['path']
        
        # Pick a random start point within this scene
        # Ensure we don't go past the end
        max_start = selected_scene['end'] - cut_duration
        if max_start <= selected_scene['start']:
            clip_start = selected_scene['start']
        else:
            clip_start = random.uniform(selected_scene['start'], max_start)
            
        # Create Clip
        # If stabilization is requested, we need to process the subclip first
        # But stabilizing a 2-second clip is fast.
        
        if STABILIZE:
            # Extract subclip to temp file first
            temp_clip_name = f"temp_clip_{beat_idx}_{random.randint(0,9999)}.mp4"
            temp_clip_path = os.path.join(TEMP_DIR, temp_clip_name)
            temp_stab_path = os.path.join(TEMP_DIR, f"stab_{temp_clip_name}")
            
            # Use ffmpeg to extract exactly the part we need (faster than loading full video)
            # ffmpeg -ss START -i INPUT -t DURATION -c copy TEMP
            cmd_extract = [
                "ffmpeg", "-y", "-ss", str(clip_start), "-i", selected_scene['path'],
                "-t", str(cut_duration), "-c:v", "libx264", "-preset", "ultrafast", 
                "-c:a", "copy", temp_clip_path
            ]
            subprocess.run(cmd_extract, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            
            # Stabilize
            if STABILIZE:
                temp_stab_path = os.path.join(TEMP_DIR, f"stab_{temp_clip_name}")
                final_clip_path = stabilize_clip(temp_clip_path, temp_stab_path)
                temp_clip_path = final_clip_path # Chain it
            
            # Enhance (Color/Sharpness)
            if ENHANCE:
                temp_enhance_path = os.path.join(TEMP_DIR, f"enhance_{temp_clip_name}")
                final_clip_path = enhance_clip(temp_clip_path, temp_enhance_path)
                temp_clip_path = final_clip_path
                
            # AI Upscale (Optional - Slow!)
            if UPSCALE:
                temp_upscale_path = os.path.join(TEMP_DIR, f"upscale_{temp_clip_name}")
                final_clip_path = upscale_clip(temp_clip_path, temp_upscale_path)
                temp_clip_path = final_clip_path
            
            # Load into MoviePy
            v_clip = VideoFileClip(temp_clip_path)
            
            # Cleanup later? For now let /tmp fill up, it's a container.
        else:
            # Even if not stabilizing, we might want to enhance/upscale
            if ENHANCE or UPSCALE:
                # Extract subclip first
                temp_clip_name = f"temp_clip_{beat_idx}_{random.randint(0,9999)}.mp4"
                temp_clip_path = os.path.join(TEMP_DIR, temp_clip_name)
                
                cmd_extract = [
                    "ffmpeg", "-y", "-ss", str(clip_start), "-i", selected_scene['path'],
                    "-t", str(cut_duration), "-c:v", "libx264", "-preset", "ultrafast", 
                    "-c:a", "copy", temp_clip_path
                ]
                subprocess.run(cmd_extract, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                
                if ENHANCE:
                    temp_enhance_path = os.path.join(TEMP_DIR, f"enhance_{temp_clip_name}")
                    temp_clip_path = enhance_clip(temp_clip_path, temp_enhance_path)
                    
                if UPSCALE:
                    temp_upscale_path = os.path.join(TEMP_DIR, f"upscale_{temp_clip_name}")
                    temp_clip_path = upscale_clip(temp_clip_path, temp_upscale_path)
                    
                v_clip = VideoFileClip(temp_clip_path)
            else:
                v_clip = VideoFileClip(selected_scene['path']).subclip(clip_start, clip_start + cut_duration)
        
        # Resize/Crop logic (Simple 9:16 crop for social media)
        w, h = v_clip.size
        target_ratio = 9/16
        current_ratio = w/h
        
        if current_ratio > target_ratio:
            # Too wide, crop width
            new_w = h * target_ratio
            v_clip = v_clip.crop(x1=w/2 - new_w/2, width=new_w, height=h)
        else:
            # Too tall (unlikely) or perfect
            pass
            
        v_clip = v_clip.resize(height=1920) # Normalize to HD Vertical
        
        clips.append(v_clip)
        current_time += cut_duration
        beat_idx += beats_per_cut
        
    # 4. Final Composition
    final_video = concatenate_videoclips(clips, method="compose")
    final_video = final_video.set_audio(audio_clip.subclip(0, current_time))
    
    # 5. Add Logo (Overlay)
    logo_files = get_files(ASSETS_DIR, ('.png', '.jpg'))
    if logo_files:
        logo = ImageClip(logo_files[0]).set_duration(final_video.duration).resize(height=150).margin(right=50, top=50, opacity=0).set_pos(("right", "top"))
        final_video = CompositeVideoClip([final_video, logo])
        
    # 6. Render
    output_filename = os.path.join(OUTPUT_DIR, f"gallery_montage_v{variant_id}_{CUT_STYLE}.mp4")
    print(f"🚀 Rendering Variant #{variant_id} to {output_filename}...")
    final_video.write_videofile(output_filename, codec='libx264', audio_codec='aac', fps=30, preset='medium')
    print(f"✅ Variant #{variant_id} Done!")

def stabilize_clip(input_path, output_path):
    """
    Stabilize a video clip using ffmpeg's vidstabtransform (if available) or a simple deshake.
    Since the conda ffmpeg build might lack libvidstab, we'll try a basic 'deshake' filter first
    which is built-in, or skip if too slow.
    
    Actually, for 'SOTA' without libvidstab, we can use a Python-based approach with OpenCV 
    if we really want to, but that's heavy.
    
    Let's try the 'deshake' filter which is standard in ffmpeg.
    """
    print(f"   ⚖️ Stabilizing {os.path.basename(input_path)}...")
    
    # Check if we can use vidstab (requires libvidstab)
    # If not, use 'deshake' (standard open source filter)
    
    # Simple deshake command
    cmd = [
        "ffmpeg", "-y", "-i", input_path,
        "-vf", "deshake", # Standard deshake filter
        "-c:v", "libx264", "-preset", "ultrafast", "-crf", "23",
        "-c:a", "copy",
        output_path
    ]
    
    try:
        subprocess.run(cmd, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        return output_path
    except subprocess.CalledProcessError:
        print("   ⚠️ Stabilization failed (ffmpeg error). Using original.")
        return input_path
    except Exception as e:
        print(f"   ⚠️ Stabilization failed: {e}")
        return input_path

def enhance_clip(input_path, output_path):
    """
    Apply SOTA-like enhancements using ffmpeg filters:
    - CAS (Contrast Adaptive Sharpening)
    - Color Balance (Pop)
    - Unsharp Mask
    """
    print(f"   🎨 Enhancing {os.path.basename(input_path)}...")
    
    # Filter chain:
    # 1. cas: Contrast Adaptive Sharpening (strength 0.6)
    # 2. eq: Slight saturation boost (1.2) and contrast (1.1)
    # 3. unsharp: Fine detail enhancement
    
    filters = "cas=0.6,eq=saturation=1.2:contrast=1.1,unsharp=5:5:0.8:3:3:0.4"
    
    cmd = [
        "ffmpeg", "-y", "-i", input_path,
        "-vf", filters,
        "-c:v", "libx264", "-preset", "medium", "-crf", "20",
        "-c:a", "copy",
        output_path
    ]
    
    try:
        subprocess.run(cmd, check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        return output_path
    except Exception as e:
        print(f"   ⚠️ Enhancement failed: {e}")
        return input_path

def upscale_clip(input_path, output_path):
    """
    Upscale video using Real-ESRGAN-ncnn-vulkan.
    This is computationally expensive but provides SOTA quality.
    """
    print(f"   ✨ Upscaling {os.path.basename(input_path)}...")
    
    # Use realesrgan-ncnn-vulkan binary
    # -i input -o output -n model_name -s scale
    # We use x2 scale for speed/quality balance, or x4 if requested
    # -g 0,1,2 for GPU selection (if available via Vulkan)
    
    cmd = [
        "realesrgan-ncnn-vulkan",
        "-i", input_path,
        "-o", output_path,
        "-n", "realesr-animevideov3", # Good for general video too, less artifacts
        "-s", "2", # 2x upscale
        "-f", "jpg" # Internal processing format
    ]
    
    # Note: The binary usually processes frames. For video, we might need to extract frames first
    # OR use the video support if the binary was compiled with it (ffmpeg support).
    # The standard ncnn-vulkan binary often only supports images.
    # If it doesn't support video directly, we must extract frames.
    
    # Let's assume we need to extract frames to be safe and robust.
    
    frame_dir = os.path.join(TEMP_DIR, f"frames_{random.randint(0,99999)}")
    out_frame_dir = os.path.join(TEMP_DIR, f"out_frames_{random.randint(0,99999)}")
    os.makedirs(frame_dir, exist_ok=True)
    os.makedirs(out_frame_dir, exist_ok=True)
    
    try:
        # 1. Extract frames
        subprocess.run(["ffmpeg", "-i", input_path, "-q:v", "2", f"{frame_dir}/frame_%08d.jpg"], 
                      check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        
        # 2. Upscale frames
        # realesrgan-ncnn-vulkan -i input_dir -o output_dir
        subprocess.run(["realesrgan-ncnn-vulkan", "-i", frame_dir, "-o", out_frame_dir, "-n", "realesr-animevideov3", "-s", "2"],
                      check=True) # Show output for progress
                      
        # 3. Reassemble video
        # Get FPS from original
        fps_cmd = ["ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=r_frame_rate", "-of", "default=noprint_wrappers=1:nokey=1", input_path]
        fps_str = subprocess.check_output(fps_cmd).decode().strip()
        
        # Handle fractional FPS (e.g. 30000/1001)
        if '/' in fps_str:
            num, den = map(int, fps_str.split('/'))
            fps_val = num / den
            fps_arg = f"{fps_val:.2f}"
        else:
            fps_arg = fps_str

        # ffmpeg -framerate FPS -i out_frames/%08d.jpg -c:v libx264 -pix_fmt yuv420p output.mp4
        subprocess.run(["ffmpeg", "-y", "-framerate", fps_arg, "-i", f"{out_frame_dir}/frame_%08d.jpg", 
                       "-c:v", "libx264", "-pix_fmt", "yuv420p", output_path],
                       check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                       
        return output_path
        
    except Exception as e:
        print(f"   ⚠️ Upscaling failed: {e}")
        return input_path
    finally:
        # Cleanup
        import shutil
        if os.path.exists(frame_dir): shutil.rmtree(frame_dir)
        if os.path.exists(out_frame_dir): shutil.rmtree(out_frame_dir)

if __name__ == "__main__":
    for i in range(1, NUM_VARIANTS + 1):
        create_montage(i)

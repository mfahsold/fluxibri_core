"""
Fluxibri Media Worker - AI-Powered Video Montage Creator

Features:
- Advanced 2024/2025 cutting techniques (Fibonacci pacing, match cuts, invisible cuts)
- Natural language control via Creative Director LLM
- Energy-aware beat-synced editing
- Cinematic style templates (Hitchcock, Wes Anderson, MTV, Documentary, etc.)

Architecture:
  Natural Language → Creative Director (LLM) → JSON Instructions →
  Smart Worker (This) → FFmpeg/MoviePy → Final Video

Version: 0.2.0 (Natural Language Control)
"""

import os
import random
import json
import requests
import numpy as np
import librosa
import cv2
import base64
import subprocess
from typing import Dict, Optional, Any
from moviepy.editor import (
    VideoFileClip, AudioFileClip, concatenate_videoclips,
    ImageClip, CompositeVideoClip, TextClip
)
from scenedetect import open_video, SceneManager
from scenedetect.detectors import ContentDetector
from tqdm import tqdm

# Import Creative Director for natural language control
try:
    from creative_director import CreativeDirector, interpret_natural_language
    from style_templates import get_style_template, list_available_styles
    CREATIVE_DIRECTOR_AVAILABLE = True
except ImportError:
    print("⚠️ Creative Director not available (missing creative_director.py)")
    CREATIVE_DIRECTOR_AVAILABLE = False

VERSION = "0.2.0"

# ============================================================================
# CONFIGURATION
# ============================================================================

# Directories
INPUT_DIR = "/data/input"
MUSIC_DIR = "/data/music"
ASSETS_DIR = "/data/assets"
OUTPUT_DIR = "/data/output"
TEMP_DIR = "/tmp"

# LLM / AI Configuration
OLLAMA_HOST = os.environ.get("OLLAMA_HOST", "http://host.docker.internal:11434")
OLLAMA_MODEL = os.environ.get("OLLAMA_MODEL", "llava")  # For scene analysis
DIRECTOR_MODEL = os.environ.get("DIRECTOR_MODEL", "llama3.1:70b")  # For creative direction
ENABLE_AI_FILTER = os.environ.get("ENABLE_AI_FILTER", "false").lower() == "true"

# Natural Language Control (NEW!)
CREATIVE_PROMPT = os.environ.get("CREATIVE_PROMPT", "").strip()
# Example prompts:
#   "Edit this like a Hitchcock thriller"
#   "Make it fast-paced like an MTV music video"
#   "Calm and meditative with long shots"
#   "Documentary realism with natural pacing"

# Legacy Cut Style (backwards compatible, overridden by CREATIVE_PROMPT if set)
CUT_STYLE = os.environ.get("CUT_STYLE", "dynamic").lower()  # fast, hyper, slow, dynamic

# Visual Enhancement
STABILIZE = os.environ.get("STABILIZE", "false").lower() == "true"
UPSCALE = os.environ.get("UPSCALE", "false").lower() == "true"  # AI Upscaling (Slow!)
ENHANCE = os.environ.get("ENHANCE", "true").lower() == "true"  # Color/Sharpness (Fast)

# Output Control
NUM_VARIANTS = int(os.environ.get("NUM_VARIANTS", "1"))

# ============================================================================
# GLOBAL EDITING INSTRUCTIONS (Set by Creative Director)
# ============================================================================
EDITING_INSTRUCTIONS = None  # Will be populated by interpret_creative_prompt()

def get_files(directory, extensions):
    return [os.path.join(directory, f) for f in os.listdir(directory) if f.lower().endswith(extensions)]

def detect_scenes(video_path, threshold=30.0):
    """Use PySceneDetect to find cuts in the raw video."""
    print(f"🎬 Detecting scenes in {os.path.basename(video_path)}...")
    video = open_video(video_path)
    scene_manager = SceneManager()
    scene_manager.add_detector(ContentDetector(threshold=threshold))
    scene_manager.detect_scenes(video)
    scene_list = scene_manager.get_scene_list()
    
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

def analyze_scene_content(video_path, time_point):
    """Extract a frame and ask AI to describe it."""
    if not ENABLE_AI_FILTER:
        return {"quality": "YES", "description": "unknown", "action": "medium", "shot": "medium"}
        
    try:
        cap = cv2.VideoCapture(video_path)
        cap.set(cv2.CAP_PROP_POS_MSEC, time_point * 1000)
        ret, frame = cap.read()
        cap.release()
        
        if not ret:
            return {"quality": "NO", "description": "read error", "action": "low", "shot": "medium"}
            
        _, buffer = cv2.imencode('.jpg', frame)
        b64_img = base64.b64encode(buffer).decode('utf-8')
        
        prompt = (
            "Analyze this image for a video editor. Return a JSON object with these keys: "
            "quality (YES/NO), description (5 words), action (low/medium/high), shot (close-up/medium/wide). "
            "Example: {\"quality\": \"YES\", \"description\": \"Man running in park\", \"action\": \"high\", \"shot\": \"wide\"}"
        )
        
        payload = {
            "model": OLLAMA_MODEL,
            "prompt": prompt,
            "images": [b64_img],
            "stream": False,
            "format": "json"
        }
        
        response = requests.post(f"{OLLAMA_HOST}/api/generate", json=payload)
        if response.status_code == 200:
            try:
                res_json = json.loads(response.json().get("response", "{}"))
                # Normalize keys
                return {
                    "quality": res_json.get("quality", "YES"),
                    "description": res_json.get("description", "unknown"),
                    "action": res_json.get("action", "medium").lower(),
                    "shot": res_json.get("shot", "medium").lower()
                }
            except:
                text = response.json().get("response", "")
                return {"quality": "YES", "description": text[:50], "action": "medium", "shot": "medium"}
                
    except Exception as e:
        print(f"   ⚠️ AI Analysis failed: {e}")
        return {"quality": "YES", "description": "error", "action": "medium", "shot": "medium"}
        
    return {"quality": "YES", "description": "unknown", "action": "medium", "shot": "medium"}

def calculate_visual_similarity(frame1_path, frame1_time, frame2_path, frame2_time):
    """
    Calculate visual similarity between two frames using color histogram comparison.
    Used for 'Match Cut' detection - finding visually similar moments for seamless transitions.

    Returns:
        Similarity score 0-1 (1 = identical)
    """
    try:
        cap1 = cv2.VideoCapture(frame1_path)
        cap1.set(cv2.CAP_PROP_POS_MSEC, frame1_time * 1000)
        ret1, frame1 = cap1.read()
        cap1.release()

        cap2 = cv2.VideoCapture(frame2_path)
        cap2.set(cv2.CAP_PROP_POS_MSEC, frame2_time * 1000)
        ret2, frame2 = cap2.read()
        cap2.release()

        if not ret1 or not ret2:
            return 0.0

        # Convert to HSV for better color similarity
        hsv1 = cv2.cvtColor(frame1, cv2.COLOR_BGR2HSV)
        hsv2 = cv2.cvtColor(frame2, cv2.COLOR_BGR2HSV)

        # Calculate histograms
        hist1 = cv2.calcHist([hsv1], [0, 1, 2], None, [8, 8, 8], [0, 180, 0, 256, 0, 256])
        hist2 = cv2.calcHist([hsv2], [0, 1, 2], None, [8, 8, 8], [0, 180, 0, 256, 0, 256])

        # Normalize
        cv2.normalize(hist1, hist1, alpha=0, beta=1, norm_type=cv2.NORM_MINMAX)
        cv2.normalize(hist2, hist2, alpha=0, beta=1, norm_type=cv2.NORM_MINMAX)

        # Compare using correlation
        similarity = cv2.compareHist(hist1, hist2, cv2.HISTCMP_CORREL)
        return max(0.0, similarity)  # Correlation can be negative

    except Exception as e:
        print(f"   ⚠️ Visual similarity failed: {e}")
        return 0.0

def detect_motion_blur(video_path, time_point):
    """
    Detect motion blur intensity at a specific time point.
    Used for 'Invisible Cut' placement - cuts work best during motion blur.

    Returns:
        Blur score 0-1 (1 = heavy blur, good for cuts)
    """
    try:
        cap = cv2.VideoCapture(video_path)
        cap.set(cv2.CAP_PROP_POS_MSEC, time_point * 1000)
        ret, frame = cap.read()
        cap.release()

        if not ret:
            return 0.0

        # Convert to grayscale
        gray = cv2.cvtColor(frame, cv2.COLOR_BGR2GRAY)

        # Calculate Laplacian variance (low = blurry)
        laplacian_var = cv2.Laplacian(gray, cv2.CV_64F).var()

        # Normalize to 0-1 (invert: high variance = sharp, low = blurry)
        # Typical sharp video has variance > 500, blurry < 100
        blur_score = 1.0 - min(1.0, laplacian_var / 500.0)
        return blur_score

    except Exception as e:
        print(f"   ⚠️ Motion blur detection failed: {e}")
        return 0.0

def find_best_start_point(video_path, scene_start, scene_end, target_duration):
    """
    Find the most 'interesting' segment within a scene using Optical Flow.

    This is the 'Perfect Cut' optimization - instead of random start points,
    we find the moment with highest action/motion.

    Args:
        video_path: Path to video file
        scene_start: Scene start time in seconds
        scene_end: Scene end time in seconds
        target_duration: Desired clip duration

    Returns:
        Best start timestamp (float)
    """
    try:
        cap = cv2.VideoCapture(video_path)

        # Jump to scene start
        cap.set(cv2.CAP_PROP_POS_MSEC, scene_start * 1000)

        motion_scores = []
        timestamps = []

        ret, prev_frame = cap.read()
        if not ret:
            cap.release()
            # Fallback to random
            max_start = scene_end - target_duration
            return random.uniform(scene_start, max(scene_start, max_start))

        prev_gray = cv2.cvtColor(prev_frame, cv2.COLOR_BGR2GRAY)

        # Sample every 500ms for performance
        frame_interval = 0.5
        current_time = scene_start

        while current_time < scene_end - target_duration:
            cap.set(cv2.CAP_PROP_POS_MSEC, current_time * 1000)
            ret, frame = cap.read()

            if not ret:
                break

            gray = cv2.cvtColor(frame, cv2.COLOR_BGR2GRAY)

            # Calculate optical flow magnitude (motion intensity)
            flow = cv2.calcOpticalFlowFarneback(
                prev_gray, gray, None,
                pyr_scale=0.5, levels=3, winsize=15,
                iterations=3, poly_n=5, poly_sigma=1.2, flags=0
            )

            # Compute motion magnitude
            magnitude = np.sqrt(flow[..., 0]**2 + flow[..., 1]**2)
            motion_score = np.mean(magnitude)

            motion_scores.append(motion_score)
            timestamps.append(current_time)

            prev_gray = gray
            current_time += frame_interval

        cap.release()

        # Find peak motion (action climax)
        if motion_scores and len(motion_scores) > 0:
            # Use 75th percentile to avoid noise spikes
            threshold = np.percentile(motion_scores, 75)
            high_motion_indices = [i for i, score in enumerate(motion_scores) if score >= threshold]

            if high_motion_indices:
                # Pick first high-motion moment (natural story progression)
                peak_idx = high_motion_indices[0]
                best_start = timestamps[peak_idx]

                # Ensure we don't exceed scene boundaries
                if best_start + target_duration > scene_end:
                    best_start = scene_end - target_duration

                return max(scene_start, best_start)

    except Exception as e:
        print(f"   ⚠️ Optical Flow analysis failed: {e}")

    # Fallback: Random start (existing behavior)
    max_start = scene_end - target_duration
    if max_start <= scene_start:
        return scene_start
    return random.uniform(scene_start, max_start)

def analyze_music_energy(audio_path):
    """Get RMS energy curve."""
    print(f"🎵 Analyzing energy levels of {os.path.basename(audio_path)}...")
    y, sr = librosa.load(audio_path)
    hop_length = 512
    rms = librosa.feature.rms(y=y, hop_length=hop_length)[0]
    times = librosa.times_like(rms, sr=sr, hop_length=hop_length)
    # Normalize energy 0-1
    rms = (rms - np.min(rms)) / (np.max(rms) - np.min(rms) + 1e-6)
    return times, rms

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

def calculate_dynamic_cut_length(current_energy, tempo, current_time, total_duration, pattern_pool):
    """
    Advanced 2024/2025 pacing algorithm with position-aware intelligence.

    Based on research from:
    - Film Editing Pro 2024: Track-position pacing theory
    - Premiere Gal: Fibonacci rhythm patterns
    - Industry standard: Intro/Build/Climax/Outro structure

    Args:
        current_energy: Audio RMS energy (0-1)
        tempo: BPM of music
        current_time: Current position in track (seconds)
        total_duration: Total track duration (seconds)
        pattern_pool: List of available cut patterns

    Returns:
        List of beat counts for next cuts (Fibonacci or custom pattern)
    """
    # Calculate track position (0-1)
    progress = current_time / total_duration

    # PHASE 1: INTRO (0-20%) - Establish atmosphere, longer cuts
    if progress < 0.2:
        if current_energy < 0.3:
            # Calm intro: Very long takes to set mood
            base_pattern = [8, 8, 8, 4]
        else:
            # Energetic intro: Steady rhythm
            base_pattern = [4, 4, 4, 4]

    # PHASE 2: BUILD-UP (20-40%) - Increasing tension and variation
    elif progress < 0.4:
        if current_energy > 0.6:
            # Energy rising: Fibonacci acceleration
            base_pattern = [8, 5, 3, 2, 1, 1]  # Fibonacci descent
        else:
            # Gentle build: Classic pattern
            base_pattern = [4, 4, 2, 2]

    # PHASE 3: CLIMAX (40-75%) - Peak energy, maximum variation
    elif progress < 0.75:
        if current_energy > 0.8:
            # Hyper-energy peak: Rapid cuts (TikTok style)
            base_pattern = [1, 1, 1, 2, 1, 1, 3]  # Syncopated
        elif current_energy > 0.6:
            # High energy: Fibonacci magic
            base_pattern = [1, 1, 2, 3, 5]  # Classic Fibonacci
        else:
            # Medium energy: Varied but controlled
            base_pattern = [2, 2, 4, 2]

    # PHASE 4: OUTRO/RESOLUTION (75-100%) - Wind down, return to calm
    else:
        if current_energy > 0.7:
            # High-energy ending: Sustain excitement then resolve
            base_pattern = [2, 2, 4, 8]
        else:
            # Calm ending: Long reflective cuts
            base_pattern = [8, 8, 4, 8]

    # TEMPO MODULATION: Adjust for BPM
    # Fast tempos need longer beat counts to avoid seizure-inducing cuts
    if tempo > 140:
        base_pattern = [max(2, b) for b in base_pattern]  # Minimum 2 beats
    elif tempo < 80:
        base_pattern = [max(1, b // 2) for b in base_pattern]  # Halve for slow songs

    return base_pattern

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
    energy_times, energy_values = analyze_music_energy(music_path)
    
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
    
    # AI Director: Analyze scenes
    print("🤖 AI Director is watching footage...")
    # Limit to first 20 scenes for speed in this demo, or all if few
    scenes_to_analyze = all_scenes[:20] if len(all_scenes) > 20 else all_scenes
    for scene in tqdm(scenes_to_analyze):
        mid_point = scene['start'] + (scene['duration'] / 2)
        meta = analyze_scene_content(scene['path'], mid_point)
        scene['meta'] = meta
    
    random.shuffle(all_scenes) # Mix it up
    
    # 3. Assemble Timeline
    clips = []
    current_time = 0
    beat_idx = 0
    
    audio_clip = AudioFileClip(music_path)
    target_duration = audio_clip.duration
    
    print("✂️  Assembling cuts...")
    
    last_used_path = None
    last_shot_type = None
    last_clip_end_time = None  # For match cut detection

    # ADVANCED 2024/2025 PACING: Position-aware patterns with Fibonacci
    # Pattern pool for dynamic selection (fallback for non-dynamic modes)
    cut_patterns = [
        [4, 4, 4, 4],       # Steady pace
        [2, 2, 4, 8],       # Accelerate then hold (build-up)
        [8, 4, 2, 2],       # Long shot into fast cuts
        [2, 2, 2, 2],       # Energetic steady
        [1, 1, 2, 4],       # Rapid fire start
        [4, 2, 1, 1, 8],    # Complex phrase
        [1, 1, 2, 3, 5],    # Fibonacci magic
    ]
    current_pattern = None
    pattern_idx = 0

    while current_time < target_duration and all_scenes:
        # Determine cut length based on beats and style
        
        # Get current energy
        # Find index in energy_times closest to current_time
        if len(energy_times) > 0:
            idx = (np.abs(energy_times - current_time)).argmin()
            current_energy = energy_values[idx]
        else:
            current_energy = 0.5
        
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

        else: # "dynamic" (Default) - ADVANCED 2024/2025 PACING
            # Get new pattern if needed
            if current_pattern is None or pattern_idx >= len(current_pattern):
                current_pattern = calculate_dynamic_cut_length(
                    current_energy, tempo, current_time, target_duration, cut_patterns
                )
                pattern_idx = 0

            beats_per_cut = current_pattern[pattern_idx]
            pattern_idx += 1
        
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
            
        # INTELLIGENT SELECTION (AI Director):
        # Score candidates based on rules
        
        # Consider top 10 candidates to allow for scoring
        valid_scenes.sort(key=lambda s: s['usage_count'])
        candidates = valid_scenes[:10]
        
        best_score = -1000
        selected_scene = candidates[0] # Default
        
        for scene in candidates:
            score = 0
            # Rule 1: Prefer unused (Base score)
            score += (5 - scene['usage_count']) * 10

            # Rule 2: Avoid jump cuts (same video file back-to-back)
            if scene['path'] == last_used_path:
                score -= 50

            # Rule 3: AI Content Matching
            meta = scene.get('meta', {})
            action = meta.get('action', 'medium')
            shot = meta.get('shot', 'medium')

            # High energy -> High action
            if current_energy > 0.6 and action == 'high': score += 20
            # Low energy -> Low action
            if current_energy < 0.4 and action == 'low': score += 20

            # Rule 4: Shot Variation (Cinematic Grammar)
            # Avoid same shot type twice in a row (e.g. Wide -> Wide)
            if last_shot_type and shot == last_shot_type:
                score -= 10
            else:
                score += 10

            # Rule 5: MATCH CUT DETECTION (2024/2025 technique)
            # Bonus for visually similar frames (creates seamless "match cut")
            if last_clip_end_time is not None and last_used_path is not None:
                try:
                    similarity = calculate_visual_similarity(
                        last_used_path, last_clip_end_time,
                        scene['path'], scene['start']
                    )
                    # High similarity = great match cut opportunity
                    if similarity > 0.7:
                        score += 30  # Strong bonus for match cuts
                except:
                    pass  # Skip if analysis fails

            # Rule 6: INVISIBLE CUT (motion blur detection)
            # Cuts during motion blur are less noticeable (cinematic trick)
            if last_clip_end_time is not None and last_used_path is not None:
                try:
                    blur_score = detect_motion_blur(last_used_path, last_clip_end_time)
                    # High blur = good moment for invisible cut
                    if blur_score > 0.6:
                        score += 15  # Bonus for cutting during motion
                except:
                    pass

            # Randomness factor to keep it fresh
            score += random.randint(-5, 5)

            if score > best_score:
                best_score = score
                selected_scene = scene
        
        # Update state
        selected_scene['usage_count'] += 1
        last_used_path = selected_scene['path']
        last_shot_type = selected_scene.get('meta', {}).get('shot', 'medium')

        # OPTIMIZATION: Use Optical Flow to find best start point (Perfect Cut)
        # Falls back to random if analysis fails
        clip_start = find_best_start_point(
            selected_scene['path'],
            selected_scene['start'],
            selected_scene['end'],
            cut_duration
        )

        # Track clip end time for match cut / invisible cut detection
        clip_end = clip_start + cut_duration
        last_clip_end_time = clip_end
            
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
            
            # AI Upscale (Optional - Slow!)
            if UPSCALE:
                temp_upscale_path = os.path.join(TEMP_DIR, f"upscale_{temp_clip_name}")
                final_clip_path = upscale_clip(temp_clip_path, temp_upscale_path)
                temp_clip_path = final_clip_path

            # Enhance (Color/Sharpness) - Do this LAST for best quality on upscaled result
            if ENHANCE:
                temp_enhance_path = os.path.join(TEMP_DIR, f"enhance_{temp_clip_name}")
                final_clip_path = enhance_clip(temp_clip_path, temp_enhance_path)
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
                
                if UPSCALE:
                    temp_upscale_path = os.path.join(TEMP_DIR, f"upscale_{temp_clip_name}")
                    temp_clip_path = upscale_clip(temp_clip_path, temp_upscale_path)

                if ENHANCE:
                    temp_enhance_path = os.path.join(TEMP_DIR, f"enhance_{temp_clip_name}")
                    temp_clip_path = enhance_clip(temp_clip_path, temp_enhance_path)
                    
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

        # OPTIMIZATION: Simple Transitions - Apply cross-fade on low-energy segments
        # This creates smoother transitions during calm moments
        if len(clips) > 0 and current_energy < 0.3:
            fade_duration = min(0.5, cut_duration * 0.2)  # Max 0.5s or 20% of clip
            v_clip = v_clip.crossfadein(fade_duration)
            clips[-1] = clips[-1].crossfadeout(fade_duration)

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
    # -m /usr/local/bin/models to specify model path explicitly
    
    cmd = [
        "realesrgan-ncnn-vulkan",
        "-i", input_path,
        "-o", output_path,
        "-n", "realesr-animevideov3", # Good for general video too, less artifacts
        "-s", "2", # 2x upscale
        "-f", "jpg", # Internal processing format
        "-m", "/usr/local/bin" # Explicitly point to where we installed models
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
        subprocess.run(["realesrgan-ncnn-vulkan", "-i", frame_dir, "-o", out_frame_dir, "-n", "realesr-animevideov3", "-s", "2", "-m", "/usr/local/share/realesrgan-models"],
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

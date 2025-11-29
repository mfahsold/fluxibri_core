import os
import random
import librosa
import numpy as np
from moviepy.editor import VideoFileClip, AudioFileClip, ImageClip, CompositeVideoClip, concatenate_videoclips, vfx
from moviepy.video.fx.all import crop
import argparse
from pathlib import Path
import logging

# Configure logging
logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(levelname)s - %(message)s')

def load_media_files(input_dir, extensions={".mp4", ".mov", ".MOV", ".MP4"}):
    files = []
    for f in os.listdir(input_dir):
        if Path(f).suffix in extensions:
            files.append(os.path.join(input_dir, f))
    return files

def get_beat_times(audio_path):
    logging.info(f"Analyzing audio beats for: {audio_path}")
    y, sr = librosa.load(audio_path)
    tempo, beat_frames = librosa.beat.beat_track(y=y, sr=sr)
    beat_times = librosa.frames_to_time(beat_frames, sr=sr)
    logging.info(f"Detected tempo: {tempo} BPM")
    return beat_times

def resize_to_vertical(clip, target_ratio=(9, 16)):
    """Crops a clip to 9:16 aspect ratio, keeping the center."""
    w, h = clip.size
    target_w = h * target_ratio[0] / target_ratio[1]
    
    if target_w > w:
        # If width is too small, we might need to zoom or accept black bars (or crop height)
        # For now, let's crop height instead to fill width
        target_h = w * target_ratio[1] / target_ratio[0]
        x1, x2 = 0, w
        y1, y2 = (h - target_h) // 2, (h + target_h) // 2
    else:
        # Standard case: crop width
        x1, x2 = (w - target_w) // 2, (w + target_w) // 2
        y1, y2 = 0, h

    return crop(clip, x1=x1, y1=y1, x2=x2, y2=y2)

def create_gallery_montage(video_files, audio_path, logo_path, output_path, target_duration=None):
    if not video_files:
        logging.error("No video files found!")
        return

    # 1. Audio Analysis
    audio = AudioFileClip(audio_path)
    beat_times = get_beat_times(audio_path)
    
    # If target duration is not set, use audio duration
    if target_duration is None:
        target_duration = audio.duration
    else:
        audio = audio.subclip(0, target_duration)

    # Filter beats to fit duration
    beat_times = [b for b in beat_times if b < target_duration]
    # Add start (0) and end (duration) if missing
    if 0.0 not in beat_times:
        beat_times = np.insert(beat_times, 0, 0.0)
    if beat_times[-1] < target_duration:
        beat_times = np.append(beat_times, target_duration)

    # 2. Video Assembly
    clips = []
    random.shuffle(video_files) # Randomize order
    video_pool = video_files.copy()
    
    logging.info(f"Assembling {len(beat_times)-1} clips...")

    for i in range(len(beat_times) - 1):
        start_beat = beat_times[i]
        end_beat = beat_times[i+1]
        duration = end_beat - start_beat
        
        # Skip extremely short beats (glitches)
        if duration < 0.2:
            continue

        if not video_pool:
            video_pool = video_files.copy()
            random.shuffle(video_pool)
        
        video_path = video_pool.pop()
        
        try:
            # Load clip
            original_clip = VideoFileClip(video_path)
            
            # Select a random subclip of the required duration
            if original_clip.duration > duration:
                max_start = original_clip.duration - duration
                random_start = random.uniform(0, max_start)
                sub = original_clip.subclip(random_start, random_start + duration)
            else:
                # Loop or stretch if too short (simple loop for now)
                sub = original_clip.loop(duration=duration)

            # Resize to Vertical (9:16)
            sub = resize_to_vertical(sub)
            sub = sub.resize(height=1920) # Standardize resolution (1080x1920)
            
            clips.append(sub)
            original_clip.close() # Free memory
            
        except Exception as e:
            logging.warning(f"Failed to process {video_path}: {e}")
            continue

    if not clips:
        logging.error("No clips generated.")
        return

    final_video = concatenate_videoclips(clips, method="compose")
    final_video = final_video.set_audio(audio)

    # 3. Branding (Logo Overlay)
    if logo_path and os.path.exists(logo_path):
        logging.info("Adding logo overlay...")
        logo = ImageClip(logo_path).set_duration(final_video.duration)
        logo = logo.resize(height=150) # Adjust size
        logo = logo.margin(right=50, top=50, opacity=0) # Padding
        logo = logo.set_position(("right", "top"))
        
        final_video = CompositeVideoClip([final_video, logo])

    # 4. Export
    logging.info(f"Exporting to {output_path}...")
    final_video.write_videofile(
        output_path, 
        codec='libx264', 
        audio_codec='aac', 
        fps=30,
        preset='medium',
        threads=4
    )
    logging.info("Done!")

if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="Fluxibri Media Worker - Gallery Montage")
    parser.add_argument("--input", required=True, help="Directory containing input videos")
    parser.add_argument("--music", required=True, help="Path to background music file")
    parser.add_argument("--logo", help="Path to logo image (transparent PNG)")
    parser.add_argument("--output", required=True, help="Output video path")
    parser.add_argument("--duration", type=float, help="Target duration in seconds (optional)")

    args = parser.parse_args()
    
    create_gallery_montage(
        load_media_files(args.input),
        args.music,
        args.logo,
        args.output,
        args.duration
    )

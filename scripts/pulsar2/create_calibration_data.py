import numpy as np
from transformers import AutoTokenizer
import os

# Ensure output directory exists
os.makedirs("calibration_data", exist_ok=True)

tokenizer = AutoTokenizer.from_pretrained("Qwen/Qwen3-1.7B")

# Sample diverse prompts for calibration
prompts = [
    "Write a Python function",
    "Explain quantum physics",
    "Translate English to German",
    "Summarize this article",
    "What is the capital of France?",
    "How does a car engine work?",
    "Write a poem about the sea",
    "Solve the equation x^2 + 2x + 1 = 0",
    "List the planets in the solar system",
    "Who wrote Romeo and Juliet?"
]

# Tokenize and save as numpy
print(f"Generating calibration data for {len(prompts)} prompts...")
for i, prompt in enumerate(prompts):
    tokens = tokenizer.encode(prompt, return_tensors="np", max_length=512, padding="max_length", truncation=True)
    filename = f"calibration_data/sample_{i:04d}.npy"
    np.save(filename, tokens)
    print(f"Saved {filename}")

print("Calibration data generation complete.")

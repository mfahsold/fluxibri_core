import torch
from transformers import AutoTokenizer
from petals import AutoDistributedModelForCausalLM
import sys

# This should match the model running on the swarm
MODEL_NAME = "NousResearch/Llama-2-7b-chat-hf"

# This should match the DHT prefix of your private swarm.
# As we discovered, Petals defaults to the model name if the custom one is ignored.
DHT_PREFIX = "Llama-2-7b-chat-hf"

# Use the full p2p address of your initial peer (the master server) from its logs
# We connect to the local instance on the master node to bypass the firewall
INITIAL_PEERS = ["/ip4/127.0.0.1/tcp/37169/p2p/12D3KooWEpw1cGroy8aCYD4pYbiexFbvmPqDMQBhHMmPiHU4YGDS"]

print(f"🐍 Initializing tokenizer for {MODEL_NAME}...")
# We specify the cache directory to use the external drive
cache_dir = "/mnt/fluxibri/huggingface_cache"
tokenizer = AutoTokenizer.from_pretrained(MODEL_NAME, use_fast=False, add_bos_token=False, cache_dir=cache_dir)

print(f"🐝 Connecting to Petals swarm with DHT prefix '{DHT_PREFIX}'...")
print(f"Initial peers: {INITIAL_PEERS}")

# Connect to the distributed model
try:
    model = AutoDistributedModelForCausalLM.from_pretrained(
        MODEL_NAME,
        dht_prefix=DHT_PREFIX,
        initial_peers=INITIAL_PEERS,
        torch_dtype=torch.float32, # Use float32 to match the server
        cache_dir=cache_dir,
    )
    print("✅ Successfully connected to the distributed model.")
except Exception as e:
    print(f"❌ Failed to connect to the model: {e}", file=sys.stderr)
    sys.exit(1)


print("\n🚀 Generating text...")
# Run generation
try:
    inputs = tokenizer("A cat sat on a mat", return_tensors="pt")["input_ids"]
    outputs = model.generate(inputs, max_new_tokens=5)
    generated_text = tokenizer.decode(outputs[0])

    print("\n--- Generated Text ---")
    print(generated_text)
    print("----------------------")

    print("\n✅ Inference test complete.")
except Exception as e:
    print(f"❌ Inference failed: {e}", file=sys.stderr)
    sys.exit(1)

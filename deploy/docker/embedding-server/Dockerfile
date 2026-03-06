FROM python:3.11-slim

WORKDIR /app

# Install dependencies from default PyPI (ARM64-compatible resolution)
RUN pip install --no-cache-dir \
    torch \
    sentence-transformers \
    flask \
    numpy

# Create embedding server
COPY <<'EOF' /app/server.py
from flask import Flask, request, jsonify
from sentence_transformers import SentenceTransformer
import os

app = Flask(__name__)

# Load model (multilingual-e5-large-instruct by default)
MODEL_NAME = os.environ.get("EMBEDDING_MODEL", "intfloat/multilingual-e5-large-instruct")
print(f"Loading model: {MODEL_NAME}")
model = SentenceTransformer(MODEL_NAME)

@app.route("/health", methods=["GET"])
def health():
    return jsonify({"status": "healthy", "model": MODEL_NAME})

@app.route("/v1/embeddings", methods=["POST"])
def embeddings():
    """OpenAI-compatible embeddings endpoint"""
    try:
        data = request.json
        texts = data.get("input", [])
        if isinstance(texts, str):
            texts = [texts]
        
        # For e5 models, prepend instruction if it's a query
        instructions = data.get("instructions", None)
        if instructions and instructions.get("query_instruction"):
            texts = [f"Instruct: {instructions['query_instruction']}\nQuery: {text}" for text in texts]
        elif "e5" in MODEL_NAME.lower():
            # Default instruction for e5 models
            texts = [f"Instruct: Represent this sentence for searching relevant passages:\nQuery: {text}" for text in texts]
        
        # Generate embeddings
        embeddings_list = model.encode(texts, convert_to_tensor=False)
        
        # Format as OpenAI response
        response_data = {
            "object": "list",
            "data": [
                {"object": "embedding", "embedding": emb.tolist(), "index": i}
                for i, emb in enumerate(embeddings_list)
            ],
            "model": MODEL_NAME,
            "usage": {"prompt_tokens": sum(len(t.split()) for t in texts), "total_tokens": 0}
        }
        
        return jsonify(response_data)
    
    except Exception as e:
        return jsonify({"error": str(e)}), 500

if __name__ == "__main__":
    app.run(host="0.0.0.0", port=8000, debug=False)
EOF

EXPOSE 8000
CMD ["python", "/app/server.py"]

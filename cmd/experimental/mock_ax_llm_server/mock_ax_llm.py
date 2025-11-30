#!/usr/bin/env python3
"""
Mock ax-llm Server - Simulates the ax-llm HTTP API
Useful for testing when AXCL SDK is not available (e.g., Raspberry Pi)

Simulates:
  - TTFT: 539ms (Time to First Token)
  - Speed: 10.6 tokens/second
  - Model: Qwen2.5-1.5B
"""

import http.server
import json
import socketserver
import argparse
import time
import sys
from pathlib import Path

# Global startup time for uptime calculation
START_TIME = time.time()

# Mock responses for common prompts
RESPONSE_MAP = {
    "what is python": "Python is a high-level, interpreted programming language known for its simplicity and readability. It supports multiple programming paradigms including procedural, object-oriented, and functional programming.",
    "hello": "Hello! How can I help you today? I'm an AI assistant powered by Qwen2.5 running on the AX8850 NPU.",
    "explain machine learning": "Machine learning is a subset of artificial intelligence that enables systems to learn and improve from experience without being explicitly programmed. It includes supervised learning, unsupervised learning, and reinforcement learning.",
    "how many sides": "A cube (hexahedron) has 6 faces, 12 edges, and 8 vertices.",
    "what is fluxibri": "Fluxibri is a hybrid LLM inference framework that combines NPU and CPU backends with circuit breaker failover for optimal performance and reliability.",
    "test": "This is a test response from the mock ax-llm server.",
}

def find_response(prompt):
    """Find the best matching response for a prompt"""
    prompt_lower = prompt.lower()
    
    # Try exact matches
    if prompt_lower in RESPONSE_MAP:
        return RESPONSE_MAP[prompt_lower]
    
    # Try substring matches
    for key, response in RESPONSE_MAP.items():
        if key in prompt_lower:
            return response
    
    # Default response
    return f"Processing your request: '{prompt}'. This is a mock response from the ax-llm simulator running on Raspberry Pi 5 with AX8850 NPU."

class MockAxLLMHandler(http.server.SimpleHTTPRequestHandler):
    """HTTP Request Handler for mock ax-llm API"""
    
    def do_POST(self):
        """Handle POST requests to /health and /completion"""
        content_length = int(self.headers.get('Content-Length', 0))
        body = self.rfile.read(content_length)
        
        if self.path == '/health':
            self.handle_health()
        elif self.path == '/completion':
            self.handle_completion(body)
        else:
            self.send_error(404, "Not Found")
    
    def do_GET(self):
        """Handle GET request to / for documentation"""
        if self.path == '/':
            self.handle_index()
        else:
            self.send_error(404, "Not Found")
    
    def handle_health(self):
        """Handle /health endpoint"""
        uptime_ms = int((time.time() - START_TIME) * 1000)
        
        response = {
            "status": "healthy",
            "model": "qwen2.5-1.5b",
            "uptime_ms": uptime_ms,
            "build_date": time.strftime("%Y-%m-%d")
        }
        
        self.send_response(200)
        self.send_header('Content-Type', 'application/json')
        self.end_headers()
        self.wfile.write(json.dumps(response).encode())
        
        self.log_message('INFO', f"[HEALTH] Uptime: {uptime_ms}ms")
    
    def handle_completion(self, body):
        """Handle /completion endpoint"""
        try:
            request = json.loads(body.decode())
        except json.JSONDecodeError:
            self.send_error(400, "Invalid JSON")
            return
        
        prompt = request.get('prompt', '')
        max_tokens = request.get('max_tokens', 50)
        
        # Simulate TTFT (Time to First Token)
        ttft_ms = 539  # Realistic NPU latency
        
        # Get response text
        response_text = find_response(prompt)
        
        # Limit to max_tokens
        words = len(response_text.split())
        if max_tokens > 0 and words > max_tokens:
            words = max_tokens
            response_text = ' '.join(response_text.split()[:max_tokens])
        
        # Calculate total delay
        speed_tokens_per_sec = 10.6
        token_delay_ms = 1000.0 / speed_tokens_per_sec
        total_delay_ms = ttft_ms + int(token_delay_ms * words)
        
        # Simulate the delay (just sleep for TTFT, don't block response)
        time.sleep(ttft_ms / 1000.0)
        
        response = {
            "content": response_text,
            "stop_reason": "length",
            "tokens_generated": words,
            "ttft_ms": ttft_ms,
            "speed_tokens_per_sec": speed_tokens_per_sec
        }
        
        self.send_response(200)
        self.send_header('Content-Type', 'application/json')
        self.end_headers()
        self.wfile.write(json.dumps(response).encode())
        
        self.log_message('INFO', f"[COMPLETION] Prompt: {prompt!r} | Words: {words} | Total delay: {total_delay_ms}ms")
    
    def handle_index(self):
        """Handle GET / for web documentation"""
        html = """<!DOCTYPE html>
<html>
<head>
    <title>ax-llm Mock Server</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 40px; background: #f9f9f9; }
        .container { max-width: 900px; background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        h1 { color: #333; }
        code { background: #f0f0f0; padding: 2px 6px; border-radius: 3px; }
        pre { background: #2d2d2d; color: #f8f8f2; padding: 15px; border-radius: 5px; overflow-x: auto; }
        .endpoint { margin: 20px 0; padding: 15px; background: #f0f7ff; border-left: 4px solid #0066cc; }
        ul { line-height: 1.8; }
        .success { color: #4caf50; font-weight: bold; }
        .info { background: #e3f2fd; padding: 15px; border-radius: 5px; margin: 20px 0; }
    </style>
</head>
<body>
    <div class="container">
        <h1>✓ ax-llm Mock Server</h1>
        <p>Mock HTTP API for testing Fluxibri NPU integration without hardware SDK</p>
        
        <div class="info">
            <strong>Status:</strong> <span class="success">RUNNING ✓</span>
        </div>

        <h2>Simulated Performance</h2>
        <ul>
            <li><strong>TTFT:</strong> 539ms (Time to First Token)</li>
            <li><strong>Speed:</strong> 10.6 tokens/second</li>
            <li><strong>Model:</strong> Qwen2.5-1.5B</li>
            <li><strong>Hardware:</strong> AX8850 NPU (simulated)</li>
        </ul>

        <h2>API Endpoints</h2>
        
        <div class="endpoint">
            <h3>Health Check</h3>
            <pre>curl -X POST http://localhost:8000/health \\
  -H 'Content-Type: application/json' \\
  -d '{}'</pre>
        </div>

        <div class="endpoint">
            <h3>Text Completion</h3>
            <pre>curl -X POST http://localhost:8000/completion \\
  -H 'Content-Type: application/json' \\
  -d '{
    "prompt": "What is Python?",
    "max_tokens": 50,
    "temperature": 0.7
  }'</pre>
        </div>

        <h2>Response Format</h2>
        <pre>{
  "content": "Python is a high-level...",
  "stop_reason": "length",
  "tokens_generated": 45,
  "ttft_ms": 539,
  "speed_tokens_per_sec": 10.6
}</pre>

        <h2>Testing with Fluxibri</h2>
        <pre>python3 scripts/test/demo_npu_integration.py
python3 scripts/test/demo_npu_direct.py
./fluxibri ask "Hello NPU!"</pre>

        <hr style="margin: 40px 0;">
        <p style="color: #666; font-size: 12px;">
            Mock server for development/testing. 
            For production, use real ax-llm with AXCL SDK on compatible hardware.
        </p>
    </div>
</body>
</html>
"""
        self.send_response(200)
        self.send_header('Content-Type', 'text/html')
        self.end_headers()
        self.wfile.write(html.encode())
        
        self.log_message('INFO', "[INDEX] Served documentation")
    
    def log_message(self, format, *args):
        """Override to add timestamp"""
        timestamp = time.strftime("%Y-%m-%d %H:%M:%S")
        # Use super() logging if format contains f-strings, else use direct format
        if isinstance(format, str) and '{' in format:
            sys.stderr.write(f"[{timestamp}] {format}\n")
        else:
            sys.stderr.write(f"[{timestamp}] {format}\n")

def main():
    parser = argparse.ArgumentParser(description='Mock ax-llm Server')
    parser.add_argument('--port', default=8000, type=int, help='Port to listen on (default: 8000)')
    parser.add_argument('--host', default='localhost', help='Host to bind to (default: localhost)')
    args = parser.parse_args()
    
    server_address = (args.host, args.port)
    
    with socketserver.TCPServer(server_address, MockAxLLMHandler) as httpd:
        print(f"✓ Mock ax-llm Server started")
        print(f"  Listen: {args.host}:{args.port}")
        print(f"  Web UI: http://{args.host}:{args.port}/")
        print(f"  Health: curl -X POST http://{args.host}:{args.port}/health")
        print(f"  Completion: curl -X POST http://{args.host}:{args.port}/completion")
        print(f"")
        print(f"Simulating:")
        print(f"  TTFT: 539ms")
        print(f"  Speed: 10.6 tok/s")
        print(f"  Model: Qwen2.5-1.5B")
        print(f"  Hardware: AX8850 NPU")
        print(f"")
        print(f"Press Ctrl+C to stop...")
        print(f"")
        
        try:
            httpd.serve_forever()
        except KeyboardInterrupt:
            print(f"\n✓ Server stopped")

if __name__ == '__main__':
    main()

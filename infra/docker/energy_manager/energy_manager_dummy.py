#!/usr/bin/env python3
import os
import time
from http.server import BaseHTTPRequestHandler, HTTPServer

PORT = int(os.environ.get("ENERGY_MANAGER_GRPC_PORT", "9101"))

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/health":
            self.send_response(200)
            self.end_headers()
            self.wfile.write(b"ok")
        else:
            self.send_response(200)
            self.end_headers()
            body = f"energy_manager_dummy: env={dict(os.environ)}\n"
            self.wfile.write(body.encode('utf-8'))

    def log_message(self, format, *args):
        # Minimal logging
        print(format % args)

if __name__ == '__main__':
    server = HTTPServer(('0.0.0.0', PORT), Handler)
    print(f"energy_manager_dummy listening on {PORT}")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()

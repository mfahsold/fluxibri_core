#!/usr/bin/env python3
import json
import logging
import sys
import time

# Configure logging to write to stderr, so it doesn't interfere with stdout
logging.basicConfig(level=logging.INFO, stream=sys.stderr, format='%(asctime)s - NPU_PROCESS - %(levelname)s - %(message)s')

def main():
    """
    Reads JSON requests from stdin, processes them, and writes JSON responses to stdout.
    """
    logging.info("NPU process started. Waiting for JSON requests on stdin.")
    for line in sys.stdin:
        try:
            line = line.strip()
            if not line:
                continue

            logging.info(f"Received raw data: {line}")
            request_data = json.loads(line)

            # Simulate processing delay
            time.sleep(0.1)

            # Simulate a simple inference task
            prompt = request_data.get('prompt', 'empty prompt')
            model = request_data.get("model", "unknown")
            
            response_content = f"NPU response to: {prompt}"
            tokens_processed = len(prompt)

            response_data = {
                "content": response_content,
                "model": model,
                "tokens_processed": tokens_processed
            }

            response_json = json.dumps(response_data)
            
            # Write response to stdout, followed by a newline to delimit messages
            print(response_json, flush=True)
            
            logging.info(f"Sent response: {response_json}")

        except json.JSONDecodeError as e:
            logging.error(f"JSON decode error: {e}. Invalid input: '{line}'")
            # Optionally, send an error response back
            error_response = json.dumps({"error": "Invalid JSON format"})
            print(error_response, flush=True)
        except Exception as e:
            logging.error(f"An unexpected error occurred: {e}", exc_info=True)
            # Optionally, send an error response back
            error_response = json.dumps({"error": "An internal error occurred"})
            print(error_response, flush=True)

    logging.info("Stdin closed, NPU process shutting down.")

if __name__ == "__main__":
    main()

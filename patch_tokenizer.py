import sys

with open(sys.argv[1], 'r') as f:
    content = f.read()

# Fix 1: Default tokenizer path
content = content.replace('model_id="qwen2.5_tokenizer"', 'model_id="/opt/m5stack/data/qwen3-0.6B-ax630c/tokenizer/"')

# Fix 2: Prevent starting API server if only tokenizer is requested
content = content.replace('if args.start_api or args.start_tokenizer or (args.start_api is False and args.start_tokenizer is False):', 'if True:')

# Fix 3: Update start_server signature and implementation to be more selective
content = content.replace('def start_server(host="127.0.0.1", api_port=8000, tokenizer_port=12345, model_path=None):', 
'def start_server(host="127.0.0.1", api_port=8000, tokenizer_port=12345, model_path=None, start_api=True, start_tokenizer=True):')

content = content.replace('''    api_thread = threading.Thread(target=run_api_server, daemon=True)
    api_thread.start()''',
'''    if start_api:
        api_thread = threading.Thread(target=run_api_server, daemon=True)
        api_thread.start()''')

content = content.replace('''    tokenizer_thread = threading.Thread(target=run_tokenizer_server, daemon=True)
    tokenizer_thread.start()''',
'''    if start_tokenizer:
        tokenizer_thread = threading.Thread(target=run_tokenizer_server, daemon=True)
        tokenizer_thread.start()''')

# Fix 4: Fix bos_id and eos_id to never be null, and add /reset endpoint
content = content.replace('''    @property
    def bos_id(self):
        return self.tokenizer.bos_token_id if self.tokenizer else None
    
    @property
    def eos_id(self):
        return self.tokenizer.eos_token_id if self.tokenizer else None''',
'''    @property
    def bos_id(self):
        if self.tokenizer and hasattr(self.tokenizer, 'bos_token_id') and self.tokenizer.bos_token_id is not None:
            return self.tokenizer.bos_token_id
        return 0
    
    @property
    def eos_id(self):
        if self.tokenizer and hasattr(self.tokenizer, 'eos_token_id') and self.tokenizer.eos_token_id is not None:
            return self.tokenizer.eos_token_id
        return 2''')

# Fix 5: Add /reset and other endpoints to POST handler
content = content.replace('''        if path == '/health':
            self._handle_health()
        elif path == '/api/infer':''',
'''        if path == '/health':
            self._handle_health()
        elif path == '/reset':
            self._handle_reset()
        elif path == '/api/infer':''')

# Fix 6: Call start_server with new arguments
content = content.replace('''        start_server(
            host=args.host,
            api_port=args.api_port,
            tokenizer_port=args.tokenizer_port,
            model_path=args.model
        )''',
'''        start_server(
            host=args.host,
            api_port=args.api_port,
            tokenizer_port=args.tokenizer_port,
            model_path=args.model,
            start_api=args.start_api,
            start_tokenizer=args.start_tokenizer
        )''')

with open(sys.argv[1] + '.fixed', 'w') as f:
    f.write(content)

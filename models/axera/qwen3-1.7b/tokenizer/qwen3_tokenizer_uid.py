from transformers import AutoTokenizer, PreTrainedTokenizerFast
from http.server import HTTPServer, BaseHTTPRequestHandler
import json
import argparse
import uuid
import os

# Global dictionary mapping uid -> Tokenizer_Http instance
tokenizers = {}


def _env_bool(name: str, default: bool = False) -> bool:
    value = os.environ.get(name)
    if value is None:
        return default
    return value.strip().lower() not in {"", "0", "false", "no", "off"}


def _resolve_tokenizer_dir(env_var: str, fallback: str) -> str:
    path = os.environ.get(env_var)
    if path and os.path.isdir(path):
        return path
    return fallback


class Tokenizer_Http():
    def __init__(self):
        use_fast = _env_bool("AXERA_TOKENIZER_USE_FAST", False)
        allow_fallback = _env_bool("AXERA_TOKENIZER_ALLOW_SLOW_FALLBACK", True)
        base_dir = _resolve_tokenizer_dir(
            "AXERA_TOKENIZER_PATH",
            os.path.dirname(os.path.abspath(__file__)),
        )
        chat_dir = _resolve_tokenizer_dir(
            "AXERA_TOKENIZER_CHAT_PATH",
            base_dir,
        )
        self.tokenizer = self._load_tokenizer(base_dir, use_fast, allow_fallback, "base")
        self.tokenizer_25 = self._load_tokenizer(chat_dir, use_fast, allow_fallback, "chat")
        self.messages = [
            {"role": "system", "content": "You are Qwen, created by Alibaba Cloud. You are a helpful assistant."},
        ]
        self.token_ids = []
        self.token_ids_cache = []

    def remove_think(self, text: str):
        text = text.replace("<think>", "")
        text = text.replace("</think>", "")
        return text.strip("\n")

    def encode(self, prompt: str, last_reply: str = None):
        if last_reply is not None:
            last_reply = self.remove_think(last_reply)
            self.messages.append({"role": "assistant", "content": last_reply})
            text = self.tokenizer_25.apply_chat_template(
                self.messages,
                tokenize=False,
                add_generation_prompt=True,
            )
            print("fff生成的文本:\n============\n", text, "============\n")
            self.token_ids = self.tokenizer.encode(text)[:-3]
            print("diff:", self.decode(self.token_ids))
        if not prompt.endswith("/no_think"):
            prompt += "/no_think"
        print("prompt:", prompt)
        self.messages.append({"role": "user", "content": prompt})

        text = self.tokenizer_25.apply_chat_template(
            self.messages,
            tokenize=False,
            add_generation_prompt=True,
        )
        print("生成的文本:\n============\n", text, "============\n")
        token_ids = self.tokenizer.encode(text)
        diff = token_ids[len(self.token_ids) :]
        self.token_ids = token_ids
        print("diff:", self.decode(diff))
        return token_ids, diff

    def decode(self, token_ids):
        self.token_ids_cache += token_ids
        text = self.tokenizer.decode(self.token_ids_cache)
        if "\ufffd" in text:
            print("text 中包含非法字符")
            return ""
        self.token_ids_cache.clear()
        return text

    @property
    def bos_id(self):
        return self.tokenizer.bos_token_id

    @property
    def eos_id(self):
        return self.tokenizer.eos_token_id

    @property
    def bos_token(self):
        return self.tokenizer.bos_token

    @property
    def eos_token(self):
        return self.tokenizer.eos_token

    def reset(self, system_prompt="You are Qwen, created by Alibaba Cloud. You are a helpful assistant."):
        self.messages = [
            {"role": "system", "content": system_prompt},
        ]
        text = self.tokenizer_25.apply_chat_template(
            self.messages,
            tokenize=False,
            add_generation_prompt=True,
        )
        token_ids = self.tokenizer.encode(text)[:-3]
        self.token_ids = token_ids
        print(self.decode(token_ids))
        return token_ids

    @staticmethod
    def _load_tokenizer(path: str, use_fast: bool, allow_fallback: bool, label: str):
        try:
            print(f"[tokenizer] Loading {label} tokenizer from {path} (use_fast={use_fast})")
            return AutoTokenizer.from_pretrained(
                path,
                trust_remote_code=True,
                use_fast=use_fast,
            )
        except Exception as exc:
            if use_fast and allow_fallback:
                print(f"[tokenizer] Fast tokenizer failed for {label}: {exc}. Retrying with use_fast=False")
                return AutoTokenizer.from_pretrained(
                    path,
                    trust_remote_code=True,
                    use_fast=False,
                )
            raise


class Request(BaseHTTPRequestHandler):
    timeout = 5
    server_version = 'Apache'

    def _json_response(self, payload):
        msg = json.dumps(payload)
        self.wfile.write(msg.encode())
        return msg

    def do_GET(self):
        print("GET 请求路径:", self.path)
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()

        if self.path == "/" or self.path == "":
            msg = self._json_response({"status": "ok"})
        elif '/get_uid' in self.path:
            new_uid = str(uuid.uuid4())
            print("新 uid:", new_uid)
            tokenizers[new_uid] = Tokenizer_Http()
            msg = self._json_response({'uid': new_uid})
        elif '/bos_id' in self.path:
            uid = self.get_query_param("uid")
            instance: Tokenizer_Http = tokenizers.get(uid)
            if instance is None:
                msg = self._json_response({'error': 'Invalid uid'})
            else:
                bos_id = instance.bos_id
                msg = self._json_response({'bos_id': bos_id if bos_id is not None else -1})
        elif '/eos_id' in self.path:
            uid = self.get_query_param("uid")
            instance: Tokenizer_Http = tokenizers.get(uid)
            if instance is None:
                msg = self._json_response({'error': 'Invalid uid'})
            else:
                eos_id = instance.eos_id
                msg = self._json_response({'eos_id': eos_id if eos_id is not None else -1})
        else:
            msg = self._json_response({'error': 'Invalid GET endpoint'})

        print("响应消息:", msg)

    def do_POST(self):
        content_length = int(self.headers.get('content-length', 0))
        data = self.rfile.read(content_length).decode()
        print("POST 请求路径:", self.path)
        print("接收到的数据:", data)
        req = json.loads(data)

        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()

        if '/encode' in self.path:
            uid = req.get('uid')
            prompt = req.get('text')
            last_reply = req.get('last_reply')
            instance: Tokenizer_Http = tokenizers.get(uid)
            if instance is None:
                msg = self._json_response({'error': 'Invalid uid'})
            else:
                token_ids, diff = instance.encode(prompt, last_reply)
                msg = self._json_response({'token_ids': token_ids, 'diff': diff})
        elif '/decode' in self.path:
            uid = req.get('uid')
            token_ids = req.get('token_ids')
            instance: Tokenizer_Http = tokenizers.get(uid)
            if instance is None:
                msg = self._json_response({'error': 'Invalid uid'})
            else:
                text = instance.decode(token_ids)
                msg = self._json_response({'text': text})
        elif '/reset' in self.path:
            uid = req.get("uid")
            system_prompt = req.get("system_prompt")
            instance: Tokenizer_Http = tokenizers.get(uid)
            if instance is None:
                msg = self._json_response({'error': 'Invalid uid'})
            else:
                if system_prompt is not None:
                    print("system_prompt:", system_prompt)
                    token_ids = instance.reset(system_prompt)
                    msg = self._json_response({'token_ids': token_ids})
                else:
                    token_ids = instance.reset()
                    msg = self._json_response({'token_ids': token_ids})
        else:
            msg = self._json_response({'error': 'Invalid POST endpoint'})

        print("响应消息:", msg)

    def get_query_param(self, key):
        from urllib.parse import urlparse, parse_qs
        query = urlparse(self.path).query
        params = parse_qs(query)
        values = params.get(key)
        return values[0] if values else None


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--host', type=str, default='0.0.0.0')
    parser.add_argument('--port', type=int, default=12345)
    args = parser.parse_args()

    host = (args.host, args.port)
    print('Server running at http://%s:%s' % host)
    server = HTTPServer(host, Request)
    server.serve_forever()


if __name__ == "__main__":
    main()

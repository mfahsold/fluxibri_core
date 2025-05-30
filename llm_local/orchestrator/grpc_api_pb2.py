"""Bridge-Stub – leitet alles auf globales `llm_local_pb2` um."""
import llm_local_pb2 as _g

PingRequest   = _g.PingRequest
PingReply     = _g.PingReply

# neue Messages
class TextPrompt:
    def __init__(self, prompt: str = "") -> None:
        self.prompt = prompt

class TextResponse:
    def __init__(self, text: str = "") -> None:
        self.text = text



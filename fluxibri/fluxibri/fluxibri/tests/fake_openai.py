"""Small stub mimicking the high level OpenAI client."""


class FakeChatCompletions:
    @staticmethod
    def create(*, model=None, messages=None, **_kwargs):
        prompt = ""
        if messages:
            prompt = messages[-1].get("content", "")
        return {"choices": [{"message": {"content": f"FAKE_RESPONSE :: {prompt}"}}]}


class FakeCompletions:
    @staticmethod
    def create(prompt=None, **_kwargs):
        return {"choices": [{"text": f"FAKE_RESPONSE :: {prompt}"}]}


class OpenAI:
    def __init__(self, *args, **kwargs):
        self.chat = type("Chat", (), {"completions": FakeChatCompletions})
        self.completions = FakeCompletions


class AsyncOpenAI(OpenAI):
    pass


class ChatCompletion:
    @staticmethod
    def create(*, messages=None, **kwargs):
        return FakeChatCompletions.create(messages=messages, **kwargs)


class Completion:
    @staticmethod
    def create(prompt=None, **kwargs):
        return FakeCompletions.create(prompt=prompt, **kwargs)


def fake_pipeline(*_args, **_kwargs):
    def _gen(prompt, **__):
        return [{"generated_text": f"FAKE_RESPONSE :: {prompt}"}]

    return _gen

import fakeredis
import redis

from fluxibri.agent_runner import generate_agent_response


def test_conversation_history(monkeypatch):
    server = fakeredis.FakeServer()
    fake_client = fakeredis.FakeRedis(server=server, decode_responses=True)

    monkeypatch.setattr(redis, "Redis", lambda *a, **kw: fake_client)

    calls = []

    def fake_generate(prompt: str) -> str:
        calls.append(prompt)
        return f"A:{prompt}"

    monkeypatch.setattr(
        "fluxibri.agent_runner.generate_response",
        fake_generate,
    )

    conv_id = "123"
    generate_agent_response("hi", conversation_id=conv_id)
    generate_agent_response("again", conversation_id=conv_id)

    history = fake_client.lrange(f"conv:{conv_id}", 0, -1)
    assert history == ["hi", "A:hi", "again", f"A:{calls[-1]}"]
    assert calls == ["hi", "hi\nA:hi\nagain"]

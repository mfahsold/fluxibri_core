import worker.small_llm.prompts as p

def test_prompt_wrap():
    user_msg = {"role": "user", "content": "hello"}
    out = p.build([user_msg])
    assert out[0]["role"] == "system"
    assert user_msg in out

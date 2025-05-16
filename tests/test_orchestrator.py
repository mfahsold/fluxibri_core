from orchestrator.settings import Settings
from api_clients.redis_helper import RedisHelper
import uuid, json

def test_publish_and_pop(tmp_path):
    cfg = Settings(redis_url="redis://localhost:6379/0")
    rds = RedisHelper(cfg.redis_url)
    key = f"llm:answers:{uuid.uuid4()}"
    payload = {"foo": "bar"}
    rds.push_json(key, payload)
    assert rds.pop_json(key) == payload
    assert rds.pop_json(key) is None  # second pop returns nothing

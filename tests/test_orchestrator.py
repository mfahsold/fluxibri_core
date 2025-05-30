import logging
from orchestrator.settings import Settings

def test_settings_defaults():
    s = Settings()
    logging.debug("Settings redis=%s  grpc_port=%d", s.redis_url, s.grpc_port)
    assert s.grpc_port > 0
    assert s.redis_url.startswith("redis://")

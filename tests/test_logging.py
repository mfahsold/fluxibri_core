import logging
from pathlib import Path

from fluxibri.logging_config import setup_logging


def test_agent_runner_logs_to_console():
    agent_log = Path("logs/agent.log")
    if agent_log.exists():
        agent_log.unlink()

    setup_logging()
    logger = logging.getLogger("agent.runner")
    message = "agent log message"
    logger.info(message)
    for handler in logger.handlers:
        try:
            handler.flush()
        except Exception:
            pass

    assert not agent_log.exists()
    assert any(isinstance(h, logging.StreamHandler) for h in logger.handlers)

import logging, random, string, time
import pytest

RAND = random.Random(42)

@pytest.fixture(autouse=True)
def _speed_log(caplog):
    """Sammelt DEBUG-Logs aller Tests & zeigt Dauer."""
    caplog.set_level(logging.DEBUG)
    start = time.perf_counter()
    yield
    dur = (time.perf_counter() - start) * 1_000
    logging.getLogger("TEST").debug("⏱ %.1f ms", dur)

def randstr(n=6) -> str:
    return "".join(RAND.choices(string.ascii_lowercase, k=n))

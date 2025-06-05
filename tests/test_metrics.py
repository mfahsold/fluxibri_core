import time
from llm_local.common import metrics


def test_metrics_recording_isolated():
    start = metrics.get_metrics()
    metrics.record_request()
    metrics.record_tokens_generated(5)
    with metrics.RequestTimer():
        time.sleep(0.01)
    end = metrics.get_metrics()

    assert end["requests_count"] == start["requests_count"] + 1
    assert end["total_tokens_generated"] == start["total_tokens_generated"] + 5
    assert end["last_request_duration"] is not None

    snapshot = metrics.get_metrics()
    snapshot["requests_count"] = -1
    assert metrics.get_metrics()["requests_count"] != -1

    metrics.reset_metrics()


def test_record_error_and_reset():
    metrics.reset_metrics()
    assert metrics.get_metrics()["errors_count"] == 0
    metrics.record_error()
    assert metrics.get_metrics()["errors_count"] == 1
    metrics.reset_metrics()
    assert metrics.get_metrics()["errors_count"] == 0

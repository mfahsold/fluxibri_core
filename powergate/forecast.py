"""Trend and window estimates from one ordered snapshot of surplus samples."""

from functools import lru_cache
from itertools import combinations
from math import isfinite
from statistics import median

TREND_RETENTION_S = 900.0
TREND_MIN_SAMPLES = 3
TREND_DEADBAND_W_PER_MIN = 0.2
TREND_MAX_POINTS = 128


def _sample_points(points):
    """Bound the quadratic pair count and keep both ends of the window."""
    count = len(points)
    if count <= TREND_MAX_POINTS:
        return points
    return [points[i * (count - 1) // (TREND_MAX_POINTS - 1)]
            for i in range(TREND_MAX_POINTS)]


@lru_cache(maxsize=8)
def _slope(sampled):
    """Theil–Sen slope in watts per minute, robust to isolated outliers."""
    start = sampled[0][0]
    timed = [((stamp - start) / 60.0, watts) for stamp, watts in sampled]
    slopes = []
    for (earlier, initial_watts), (later, later_watts) in combinations(timed, 2):
        delta = later - earlier
        if delta > 0.0:
            slopes.append((later_watts - initial_watts) / delta)
    return round(median(slopes), 2) if slopes else 0.0


def _project_window(slope, stamp, surplus, now, threshold):
    current = surplus + slope * (now - stamp) / 60.0
    if not isfinite(current):
        return None, None
    if current < threshold:
        if slope <= TREND_DEADBAND_W_PER_MIN:
            return None, None
        start = (threshold - current) / slope * 60.0
        return (round(start, 1), None) if start <= TREND_RETENTION_S else (None, None)
    if slope >= -TREND_DEADBAND_W_PER_MIN:
        return 0.0, None
    close = (threshold - current) / slope * 60.0
    return (0.0, round(close, 1)) if close <= TREND_RETENTION_S else (0.0, None)


def estimate(points, *, now, threshold=None):
    """Return the trend and projected opening/remaining seconds.

    The projection uses the same slope as the reported trend. A missing
    threshold skips the projection. Beyond the horizon the window is unknown.
    """
    count = len(points)
    if count < TREND_MIN_SAMPLES:
        return {"w_per_min": None, "samples": count, "window_s": 0}, None, None
    # The sampled readings may stay fixed across several /power requests.
    # Project again on every call because time and the caller's floor can vary.
    slope = _slope(tuple(_sample_points(points)))
    last_stamp, last_surplus = points[-1]
    trend = {"w_per_min": slope if isfinite(slope) else None, "samples": count,
             "window_s": round(last_stamp - points[0][0])}
    if threshold is None or trend["w_per_min"] is None:
        return trend, None, None
    start, length = _project_window(slope, last_stamp, last_surplus, now, threshold)
    return trend, start, length

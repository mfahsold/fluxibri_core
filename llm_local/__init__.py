"""
Package-Init: kleine Helfer, die von mehreren Tests implizit erwartet werden.
"""

# Expose ``concurrent.futures`` as bare name in tests.
import builtins
import concurrent.futures as _futures
# Bare-Name »futures« wird in einem Testmodul verwendet
builtins.futures = _futures  # type: ignore

# Metrics exporter is started via ``init_metrics()`` when CLI tools run

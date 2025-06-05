"""
Package-Init: kleine Helfer, die von mehreren Tests implizit erwartet werden.
"""

import builtins
import concurrent.futures as _futures

# Helpers used by various tests expect ``futures`` on ``builtins``.
from llm_local.common.settings import Settings
# Bare-Name »futures« wird in einem Testmodul verwendet
builtins.futures = _futures  # type: ignore

# Metrics exporter is now started explicitly from CLI entry points

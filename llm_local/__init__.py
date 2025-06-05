"""
Package-Init: kleine Helfer, die von mehreren Tests implizit erwartet werden.
"""

import builtins
import concurrent.futures as _futures

# Bare-Name »futures« wird in einem Testmodul verwendet
builtins.futures = _futures  # type: ignore

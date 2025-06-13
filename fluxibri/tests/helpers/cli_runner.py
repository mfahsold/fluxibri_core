from __future__ import annotations

import sys
from contextlib import redirect_stdout
from io import StringIO
from types import ModuleType
from typing import Iterable


def run_cli(module: ModuleType, args: Iterable[str]) -> str:
    """Run ``module.main`` with ``args`` and return captured stdout."""
    argv_backup = sys.argv.copy()
    sys.argv = [module.__name__, *args]
    buffer = StringIO()
    try:
        with redirect_stdout(buffer):
            module.main()
    finally:
        sys.argv = argv_backup
    return buffer.getvalue()

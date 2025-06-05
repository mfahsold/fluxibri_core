from __future__ import annotations

import logging
import logging.config
import sys
from pathlib import Path

import yaml


def setup_logging() -> None:
    """Load logging.yml and configure the standard library logger."""
    config_file = Path(__file__).resolve().parent.parent / "logging.yml"
    try:
        with config_file.open("r", encoding="utf-8") as fh:
            config = yaml.safe_load(fh)
        (config_file.parent / "logs").mkdir(exist_ok=True)
        logging.config.dictConfig(config)
    except Exception:
        # Fallback used when YAML is missing or invalid
        logging.basicConfig(
            level=logging.INFO,
            format="%(asctime)s %(levelname)-8s %(name)s: %(message)s",
            stream=sys.stdout,
        )

__all__ = ["setup_logging"]

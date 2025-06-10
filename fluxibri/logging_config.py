# fluxibri/logging_config.py
"""Logging bootstrapper based on ``logging.yml``.

Loads the YAML file to configure all log handlers and formats.
"""

from __future__ import annotations

import logging
import logging.config
import sys
from pathlib import Path

import yaml


def setup_logging(level: str | int | None = None) -> None:
    """Load ``logging.yml`` and configure the logger.

    ``level`` can override the root log level.  Both the YAML-based
    configuration and the basic fallback respect this value.
    """
    config_file = Path(__file__).resolve().parent.parent / "logging.yml"
    try:
        with config_file.open("r", encoding="utf-8") as fh:
            config = yaml.safe_load(fh)
        (config_file.parent / "logs").mkdir(exist_ok=True)
        if level is not None:
            config.setdefault("root", {}).update({"level": level})
        logging.config.dictConfig(config)
    except yaml.YAMLError:
        # Fallback used when the YAML is invalid
        logging.basicConfig(
            level=level or logging.INFO,
            format="%(asctime)s %(levelname)-8s %(name)s: %(message)s",
            stream=sys.stdout,
        )
    except Exception:
        # Re-raise unexpected errors like missing files or permission issues
        raise


__all__ = ["setup_logging"]

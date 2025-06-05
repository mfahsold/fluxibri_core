
from __future__ import annotations

import logging
import os
from pathlib import Path


from fluxibri import init_logging_and_metrics
from fluxibri.common.settings import Settings
from fluxibri.llm_service.worker_small import worker_small_main
from scripts.download_models import _download


_LOG = logging.getLogger(__name__)


def _ensure_model() -> None:
    cfg = Settings()
    dest = Path(cfg.SMALL_MODEL_PATH)
    if dest.exists():
        return
    repo = os.environ.get("SMALL_MODEL_REPO")
    if not repo:
        _LOG.warning("SMALL_MODEL_REPO not set – cannot auto-download model")
        return
    _LOG.info("Downloading %s to %s", repo, dest)
    _download(repo, dest)


def main() -> None:
    init_logging_and_metrics()
    _ensure_model()
    worker_small_main()


if __name__ == "__main__":
    main()

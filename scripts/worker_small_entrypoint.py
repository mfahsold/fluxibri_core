
from __future__ import annotations

import logging
import os
import argparse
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


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser("worker_small entrypoint")
    parser.add_argument("--threads", type=int, default=None)
    args = parser.parse_args(argv)

    threads = args.threads
    if threads is None:
        env_val = os.environ.get("WORKER_THREADS")
        if env_val:
            try:
                threads = int(env_val)
            except ValueError:
                _LOG.warning("Invalid WORKER_THREADS=%s", env_val)

    init_logging_and_metrics()
    _ensure_model()
    worker_small_main(threads=threads)


if __name__ == "__main__":
    main()

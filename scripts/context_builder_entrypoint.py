from __future__ import annotations

import logging
import time

from fluxibri import init_logging_and_metrics
from fluxibri.context_builder.llama_index_builder import LlamaIndexBuilder

_LOG = logging.getLogger(__name__)


def main() -> None:
    init_logging_and_metrics()
    builder = LlamaIndexBuilder()
    builder.build_index()
    _LOG.info("Context index built; entering idle loop")
    while True:
        time.sleep(3600)


if __name__ == "__main__":
    main()

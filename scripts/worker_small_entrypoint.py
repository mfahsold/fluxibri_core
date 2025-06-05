#!/usr/bin/env python
from fluxibri import init_logging_and_metrics
from fluxibri.llm_service.worker_small import worker_small_main


def main() -> None:
    init_logging_and_metrics()
    worker_small_main()


if __name__ == "__main__":
    main()

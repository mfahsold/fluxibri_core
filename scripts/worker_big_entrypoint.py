#!/usr/bin/env python
from fluxibri import init_logging_and_metrics
from fluxibri.llm_service.worker_big import worker_big_main


def main() -> None:
    init_logging_and_metrics()
    worker_big_main()


if __name__ == "__main__":
    main()

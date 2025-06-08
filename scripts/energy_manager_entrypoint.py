from __future__ import annotations

import logging
import time

from fluxibri import init_logging_and_metrics
from fluxibri.energy.manager import get_energy_status

_LOG = logging.getLogger(__name__)


def main() -> None:
    init_logging_and_metrics()
    while True:
        status = get_energy_status()
        _LOG.info("Energy mode: %s", status)
        time.sleep(30)


if __name__ == "__main__":
    main()

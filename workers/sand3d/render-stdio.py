"""Receive one length-prefixed source over SSH and return isolated artifacts."""

import signal
import struct
import subprocess
import sys

from protocol import SOURCE_MAX
from render_local import interrupt, render


def main():
    signal.signal(signal.SIGTERM, interrupt)
    stream = sys.stdin.buffer
    try:
        # Distinguish source completion from cancellation, which closes stdin.
        prefix = stream.read(4)
        size = struct.unpack('>I', prefix)[0] if len(prefix) == 4 else 0
        if not 0 < size <= SOURCE_MAX:
            raise ValueError('Invalid Sand3D source size.')
        source = stream.read(size)
        if len(source) != size:
            raise ValueError('Incomplete Sand3D source.')
        signal.alarm(0)
        sys.stdout.buffer.write(render(source, control=stream))
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as error:
        print(str(error), file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    signal.signal(signal.SIGALRM, interrupt)
    signal.alarm(10)
    sys.exit(main())

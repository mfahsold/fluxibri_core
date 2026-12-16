"""Send Sand3D source to the configured SSH worker and save its artifacts."""

import argparse
from pathlib import Path
import re
import signal
import struct
import subprocess
import sys

from protocol import DEADLINE_S, SOURCE_MAX, exchange, read_file, save_result, stop
from render_local import interrupt

REMOTE_COMMAND = 'exec python3 -Es "$HOME/.local/share/fluxibri/sand3d/render-stdio.py"'


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--key', type=Path)
    parser.add_argument('target')
    parser.add_argument('source', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    if not re.fullmatch(r'(?:[A-Za-z0-9_][A-Za-z0-9_.-]*@)?[A-Za-z0-9][A-Za-z0-9_.-]*', args.target):
        parser.error('Choose an SSH hostname or user@hostname from the operator configuration.')
    command = ['ssh', '-T', '-o', 'BatchMode=yes', '-o', 'StrictHostKeyChecking=yes',
               '-o', 'ConnectTimeout=6', '-o', 'ServerAliveInterval=10', '-o', 'ServerAliveCountMax=2',
               '-o', 'ForwardAgent=no', '-o', 'ClearAllForwardings=yes']
    if args.key:
        command.extend(['-o', 'IdentitiesOnly=yes', '-i', str(args.key.expanduser())])
    command.extend([args.target, REMOTE_COMMAND])
    signal.signal(signal.SIGTERM, interrupt)
    try:
        source = read_file(args.source, SOURCE_MAX)
        process = subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
        try:
            reply = exchange(process, struct.pack('>I', len(source)) + source, keep_input=True, timeout=DEADLINE_S + 15)
            save_result(args.output, reply)
        finally:
            stop(process)
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as error:
        print(str(error), file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())

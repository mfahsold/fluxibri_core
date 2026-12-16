"""Run the Blender process inside an installed, restricted Linux container."""

import argparse
import os
from pathlib import Path
import re
import signal
import subprocess
import sys
import uuid

from protocol import SOURCE_MAX, exchange, read_file, save_result, stop

IMAGE = 'fluxibri-sand3d:blender5.2.3-sand3d1.7.0'


def interrupt(_signal, _frame):
    raise InterruptedError('The renderer was cancelled.')


def render(source, control=None):
    configured_image = os.environ.get('FLUXIBRI_SAND3D_IMAGE', IMAGE)
    image = subprocess.check_output(['docker', 'image', 'inspect', '--format', '{{.Id}}', '--', configured_image],
                                    text=True, timeout=8).strip()
    if not re.fullmatch(r'sha256:[a-f0-9]{64}', image):
        raise ValueError('Docker did not resolve an installed renderer image ID.')
    name = 'fluxibri-sand3d-' + uuid.uuid4().hex
    command = [
        'docker', 'run', '--name', name, '--rm', '--pull', 'never', '--interactive',
        '--network', 'none', '--read-only', '--user', '65532:65532',
        '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges:true',
        '--pids-limit', '96', '--cpus', '2', '--memory', '1536m', '--memory-swap', '1536m',
        '--ulimit', 'core=0:0', '--log-driver', 'none',
        '--tmpfs', '/tmp:rw,noexec,nosuid,nodev,size=96m,mode=1777', image,
    ]
    process = subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
    completed = False
    try:
        result = exchange(process, source, control=control)
        completed = True
        return result
    finally:
        try:
            if not completed:
                subprocess.run(['docker', 'rm', '--force', name], timeout=6, check=False,
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        finally:
            stop(process)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('source', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    signal.signal(signal.SIGTERM, interrupt)
    try:
        save_result(args.output, render(read_file(args.source, SOURCE_MAX)))
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as error:
        print(str(error), file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())

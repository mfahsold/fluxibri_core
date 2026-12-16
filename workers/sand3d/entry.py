"""Accept only source over stdin and publish bounded artifacts over stdout."""

from pathlib import Path
import subprocess
import sys
import tempfile

from protocol import GLB_MAX, PNG_MAX, SOURCE_MAX, pack, read_file


def main():
    source = sys.stdin.buffer.read(SOURCE_MAX + 1)
    if not source or len(source) > SOURCE_MAX:
        raise ValueError('Missing or oversized Sand3D source.')
    with tempfile.TemporaryDirectory(prefix='sand3d-', dir='/tmp') as folder:
        folder = Path(folder)
        (folder / 'source.py').write_bytes(source)
        with (folder / 'blender.log').open('wb') as log:
            subprocess.run([
                '/usr/bin/blender', '--background', '--factory-startup', '--offline-mode', '--disable-autoexec', '--threads', '2',
                '--python-exit-code', '1', '--python', '/opt/fluxibri/blender_job.py', '--', str(folder),
            ], cwd=folder, stdin=subprocess.DEVNULL, stdout=log, stderr=log, timeout=130, check=True)
        sys.stdout.buffer.write(pack(read_file(folder / 'model.glb', GLB_MAX), read_file(folder / 'preview.png', PNG_MAX)))


if __name__ == '__main__':
    main()

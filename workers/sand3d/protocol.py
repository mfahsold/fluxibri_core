"""Bounded framing for the container and SSH Sand3D renderer."""

import json
import math
import os
from pathlib import Path
import selectors
import stat
import struct
import subprocess
import time
import zlib

SOURCE_MAX = 256 * 1024
GLB_MAX = 4 * 1024 * 1024
PNG_MAX = 2 * 1024 * 1024
FRAME = struct.Struct('>4sII')
MAGIC = b'F3D1'
REPLY_MAX = FRAME.size + GLB_MAX + PNG_MAX
DEADLINE_S = 150


def read_file(path, limit):
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    with os.fdopen(fd, 'rb') as handle:
        if not stat.S_ISREG(os.fstat(fd).st_mode):
            raise ValueError('Expected a regular renderer file.')
        data = handle.read(limit + 1)
    if not data or len(data) > limit:
        raise ValueError('Missing or oversized renderer file.')
    return data


def _embedded(value):
    if isinstance(value, dict):
        if 'uri' in value:
            raise ValueError('The model contains a resource URI.')
        for item in value.values():
            _embedded(item)
    elif isinstance(value, list):
        for item in value:
            _embedded(item)


def validate_glb(data):
    if len(data) < 28 or len(data) > GLB_MAX:
        raise ValueError('The GLB size is invalid.')
    magic, version, length, json_length, chunk = struct.unpack_from('<4sIII4s', data)
    end = 20 + json_length
    if (magic, version, length, chunk) != (b'glTF', 2, len(data), b'JSON') or json_length % 4 or end + 8 > len(data):
        raise ValueError('The GLB header is invalid.')
    binary_length, chunk = struct.unpack_from('<I4s', data, end)
    if chunk != b'BIN\0' or binary_length % 4 or end + 8 + binary_length != len(data):
        raise ValueError('The GLB geometry buffer is invalid.')
    gltf = json.loads(data[20:end])
    if not isinstance(gltf, dict) or gltf.get('asset', {}).get('version') != '2.0':
        raise ValueError('The GLB glTF version is invalid.')
    _embedded(gltf)
    buffers = gltf.get('buffers')
    if not isinstance(buffers, list) or len(buffers) != 1:
        raise ValueError('The GLB requires one embedded geometry buffer.')
    used = buffers[0].get('byteLength')
    if type(used) is not int or used <= 0 or not 0 <= binary_length - used <= 3:
        raise ValueError('The GLB buffer length is invalid.')
    for view in gltf.get('bufferViews', []):
        offset, length = view.get('byteOffset', 0), view.get('byteLength')
        if (view.get('buffer') != 0 or type(offset) is not int or type(length) is not int
                or offset < 0 or length <= 0 or offset + length > used):
            raise ValueError('A GLB buffer view falls outside its embedded geometry.')
    meshes = gltf.get('meshes', [])
    accessors = gltf.get('accessors', [])
    if not meshes or not gltf.get('scenes'):
        raise ValueError('The GLB contains no mesh scene.')
    for mesh in meshes:
        if not mesh.get('primitives'):
            raise ValueError('The GLB contains an empty mesh.')
        for primitive in mesh['primitives']:
            index = primitive.get('attributes', {}).get('POSITION')
            if type(index) is not int or not 0 <= index < len(accessors):
                raise ValueError('The GLB contains a primitive without positions.')
            access = accessors[index]
            lo, hi = access.get('min'), access.get('max')
            if (access.get('type') != 'VEC3' or access.get('componentType') != 5126
                    or type(access.get('count')) is not int or access['count'] < 3
                    or not isinstance(lo, list) or not isinstance(hi, list) or len(lo) != 3 or len(hi) != 3
                    or any(type(x) not in (int, float) or not math.isfinite(x) for x in lo + hi)
                    or any(a > b for a, b in zip(lo, hi))):
                raise ValueError('The GLB has invalid mesh bounds.')
    return gltf


def validate_png(data):
    if not 45 <= len(data) <= PNG_MAX or not data.startswith(b'\x89PNG\r\n\x1a\n'):
        raise ValueError('The preview is not a bounded PNG.')
    size, tag, width, height = struct.unpack_from('>I4sII', data, 8)
    if (size, tag) != (13, b'IHDR') or not (1 <= width <= 1024 and 1 <= height <= 1024):
        raise ValueError('The preview dimensions are invalid.')
    offset = 8
    has_data = False
    while offset + 12 <= len(data):
        size, tag = struct.unpack_from('>I4s', data, offset)
        end = offset + 8 + size
        if end + 4 > len(data) or zlib.crc32(data[offset + 4:end]) != struct.unpack_from('>I', data, end)[0]:
            break
        offset = end + 4
        has_data |= tag == b'IDAT'
        if tag == b'IEND' and size == 0 and offset == len(data) and has_data:
            return
    raise ValueError('The preview PNG is incomplete or invalid.')


def pack(glb, png):
    validate_glb(glb)
    validate_png(png)
    return FRAME.pack(MAGIC, len(glb), len(png)) + glb + png


def unpack(reply):
    if len(reply) < FRAME.size:
        raise ValueError('The renderer did not send a complete reply.')
    magic, glb_size, png_size = FRAME.unpack_from(reply)
    if magic != MAGIC or not (0 < glb_size <= GLB_MAX and 0 < png_size <= PNG_MAX) or len(reply) != FRAME.size + glb_size + png_size:
        raise ValueError('The renderer returned an invalid reply frame.')
    glb = reply[FRAME.size:FRAME.size + glb_size]
    png = reply[FRAME.size + glb_size:]
    validate_glb(glb)
    validate_png(png)
    return glb, png


def save_result(output, reply):
    glb, png = unpack(reply)
    output = Path(output)
    if not output.is_dir() or output.is_symlink() or any(output.iterdir()):
        raise ValueError('The renderer needs an empty private output directory.')
    for name, data in (('model.glb', glb), ('preview.png', png)):
        path = output / name
        with os.fdopen(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), 'wb') as handle:
            handle.write(data)


def exchange(process, payload, *, keep_input=False, control=None, timeout=DEADLINE_S):
    """Send the input while bounding the full reply and the helper lifetime."""
    deadline = time.monotonic() + timeout
    sent = 0
    reply = bytearray()
    with selectors.DefaultSelector() as selector:
        selector.register(process.stdout, selectors.EVENT_READ)
        if payload is not None:
            os.set_blocking(process.stdin.fileno(), False)
            selector.register(process.stdin, selectors.EVENT_WRITE)
        if control is not None:
            selector.register(control, selectors.EVENT_READ)
        while selector.get_map():
            left = deadline - time.monotonic()
            if left <= 0:
                raise TimeoutError('The renderer exceeded its time limit.')
            for key, _ in selector.select(left):
                target = key.fileobj
                if target is control:
                    raise InterruptedError('The renderer caller disconnected.')
                if target is process.stdin:
                    try:
                        sent += os.write(target.fileno(), payload[sent:sent + 65536])
                    except BrokenPipeError:
                        sent = len(payload)
                    except BlockingIOError:
                        continue
                    if sent == len(payload):
                        selector.unregister(target)
                        if not keep_input:
                            target.close()
                else:
                    block = os.read(target.fileno(), min(65536, REPLY_MAX + 1 - len(reply)))
                    if not block:
                        returncode = process.wait(timeout=max(0.1, deadline - time.monotonic()))
                        if returncode != 0:
                            raise RuntimeError('The isolated renderer failed.')
                        return bytes(reply)
                    reply.extend(block)
                    if len(reply) > REPLY_MAX:
                        raise ValueError('The renderer reply is oversized.')
    raise RuntimeError('The renderer did not return a reply.')


def stop(process):
    if process.poll() is None:
        process.terminate()
        try:
            process.wait(timeout=6)
        except subprocess.TimeoutExpired:
            process.kill()
            process.wait(timeout=2)
    if process.stdin is not None:
        process.stdin.close()
    if process.stdout is not None:
        process.stdout.close()

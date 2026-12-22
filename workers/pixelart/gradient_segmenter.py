"""Conservative mask for images on a pale, gently varying background.

This is a colour heuristic, not semantic segmentation: light foreground that
touches the image border and matches the background may be removed. It refuses
obviously unsuitable corners and empty masks, but cannot detect every mistake.
Inspect output before use. Input and output are local image file paths.
"""

from __future__ import annotations

import argparse
from collections import deque
import sys

from PIL import Image, UnidentifiedImageError


def gradient_mask(image: Image.Image) -> Image.Image:
    """Return a binary foreground mask, raising ValueError when unsuitable."""
    if image.width < 8 or image.height < 8:
        raise ValueError("Image is too small to estimate a background")
    small = image.convert("RGB")
    small.thumbnail((384, 384), Image.Resampling.NEAREST)
    width, height = small.size
    if width < 8 or height < 8:
        raise ValueError("Image aspect ratio is unsuitable for background estimation")
    pixels = small.load()
    corners = [pixels[0, 0], pixels[width - 1, 0],
               pixels[0, height - 1], pixels[width - 1, height - 1]]
    if (any(min(color) < 160 or max(color) - min(color) > 24 for color in corners)
            or any(max(c[i] for c in corners) - min(c[i] for c in corners) > 72
                   for i in range(3))):
        raise ValueError("Corners do not resemble a light neutral background")

    # Each pixel is compared with the bilinear interpolation of the corners,
    # not just its neighbour: an arbitrary gradual drift cannot flood a subject.
    candidates = bytearray(width * height)
    for y in range(height):
        fy = y / (height - 1)
        for x in range(width):
            fx = x / (width - 1)
            weights = ((1 - fx) * (1 - fy), fx * (1 - fy),
                       (1 - fx) * fy, fx * fy)
            color = pixels[x, y]
            if all(abs(color[c] - sum(corners[i][c] * weights[i]
                                      for i in range(4))) <= 24 for c in range(3)):
                candidates[y * width + x] = 1

    # Only pixels connected to the outside can be background. Interior light
    # details surrounded by a dark subject remain in the foreground mask.
    visited = bytearray(width * height)
    pending = deque()
    def enqueue(index):
        if candidates[index] and not visited[index]:
            visited[index] = 1
            pending.append(index)
    for x in range(width):
        enqueue(x)
        enqueue((height - 1) * width + x)
    for y in range(height):
        enqueue(y * width)
        enqueue(y * width + width - 1)
    while pending:
        index = pending.popleft()
        x, y = index % width, index // width
        if x:
            enqueue(index - 1)
        if x + 1 < width:
            enqueue(index + 1)
        if y:
            enqueue(index - width)
        if y + 1 < height:
            enqueue(index + width)

    background = sum(visited)
    total = width * height
    if background < total * 0.02 or background > total * 0.98:
        raise ValueError("Could not distinguish foreground from background")
    mask = Image.frombytes("L", small.size, bytes(0 if v else 255 for v in visited))
    return mask.resize(image.size, Image.Resampling.NEAREST)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input", help="input image")
    parser.add_argument("output", help="output grayscale PNG mask")
    args = parser.parse_args(argv)
    try:
        with Image.open(args.input) as source:
            mask = gradient_mask(source)
        mask.save(args.output, format="PNG")
    except (OSError, ValueError, UnidentifiedImageError) as error:
        print(f"Cannot estimate background: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

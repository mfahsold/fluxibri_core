#!/usr/bin/env python3
"""Generate bounded local PDF/OCR fixtures and benchmark ``documents.extract``.

The fixtures are created in a temporary directory outside the repository and
removed afterwards. Text PDFs are generated with the standard library. A
scanned PDF is generated with Pillow when it is available. Nothing is
uploaded and no model call is made.
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import sys
import tempfile
import time
import zlib


ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))

from fluxibri import documents  # noqa: E402


def text_pdf(pages: int, lines: int, *, compress: bool = False) -> bytes:
    """Build a small multi-page text PDF with optional Flate content streams."""
    objects = [b"<< /Type /Catalog /Pages 2 0 R >>", b""]

    def add(body: bytes) -> int:
        objects.append(body)
        return len(objects)

    font = add(b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
    kids = []
    for page in range(pages):
        commands = []
        for line in range(lines):
            text = ("Page %d line %d: Invoice 2026-%04d total %d EUR"
                    % (page + 1, line + 1, page + 1, (line + 1) * 7))
            text = text.replace("\\", "\\\\").replace("(", "\\(").replace(")", "\\)")
            commands.append("BT /F1 10 Tf 36 %d Td (%s) Tj ET"
                            % (780 - line * 12, text))
        raw = "\n".join(commands).encode("utf-8")
        extra = b""
        if compress:
            raw = zlib.compress(raw)
            extra = b" /Filter /FlateDecode"
        content = add(b"<< /Length %d%s >>\nstream\n" % (len(raw), extra)
                      + raw + b"\nendstream")
        page_object = add(
            ("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] "
             "/Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>"
             % (font, content)).encode()
        )
        kids.append(page_object)
    objects[1] = ("<< /Type /Pages /Kids [%s] /Count %d >>"
                  % (" ".join("%d 0 R" % kid for kid in kids), pages)).encode()
    output = b"%PDF-1.4\n"
    offsets = [0]
    for number, body in enumerate(objects, 1):
        offsets.append(len(output))
        output += ("%d 0 obj\n" % number).encode() + body + b"\nendobj\n"
    xref = len(output)
    output += ("xref\n0 %d\n0000000000 65535 f \n" % (len(objects) + 1)).encode()
    for offset in offsets[1:]:
        output += ("%010d 00000 n \n" % offset).encode()
    output += ("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n"
               % (len(objects) + 1, xref)).encode()
    return output


def scanned_pdf(pages: int) -> bytes | None:
    """Build a text-bearing raster PDF for the local OCR fallback if possible."""
    try:
        from PIL import Image, ImageDraw, ImageFont
    except ImportError:
        return None
    font_path = "/System/Library/Fonts/Supplemental/Arial.ttf"
    if not Path(font_path).is_file():
        font_path = "/System/Library/Fonts/Helvetica.ttc"
    try:
        font = ImageFont.truetype(font_path, 80)
    except (OSError, ValueError):
        return None
    images = []
    for page in range(pages):
        image = Image.new("RGB", (1240, 1754), "white")
        draw = ImageDraw.Draw(image)
        draw.text((100, 200), "INVOICE 2026 PAGE %d" % (page + 1),
                  fill="black", font=font)
        draw.text((100, 400), "TOTAL 42 EUR", fill="black", font=font)
        images.append(image)
    import io
    buffer = io.BytesIO()
    images[0].save(buffer, format="PDF", save_all=True,
                   append_images=images[1:], resolution=150)
    return buffer.getvalue()


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--json", action="store_true", help="print JSON")
    args = parser.parse_args(argv)
    cases = [
        ("short-text", "text", lambda: text_pdf(1, 5)),
        ("long-text", "text", lambda: text_pdf(50, 30)),
        ("dense-text", "text", lambda: text_pdf(100, 45, compress=True)),
        ("extreme-text", "text", lambda: text_pdf(500, 5, compress=True)),
        ("scanned-2p", "ocr", lambda: scanned_pdf(2)),
    ]
    rows = []
    with tempfile.TemporaryDirectory(prefix="fluxibri-pdf-bench-") as temporary:
        folder = Path(temporary)
        for name, kind, build in cases:
            payload = build()
            if payload is None:
                rows.append({"case": name, "kind": kind, "skipped": "fixture helper unavailable"})
                continue
            path = folder / (name + ".pdf")
            path.write_bytes(payload)
            started = time.monotonic()
            try:
                result = documents.extract(str(path), pages_limit=0, char_limit=4000)
                error = None
            except documents.DocumentError as exc:
                result = None
                error = str(exc)
            elapsed = time.monotonic() - started
            row = {
                "case": name,
                "kind": kind,
                "bytes": len(payload),
                "seconds": round(elapsed, 3),
            }
            if result is None:
                row["error"] = error
            else:
                row.update({
                    "engine": result["engine"],
                    "pages": result["pages"],
                    "pages_read": result["pages_read"],
                    "chars": result["chars"],
                    "segments": len(result["segments"]),
                    "truncated": result["truncated"],
                    "has_invoice": "Invoice" in result["text"] or "INVOICE" in result["text"],
                })
            rows.append(row)
    if args.json:
        print(json.dumps(rows, ensure_ascii=False, indent=2))
    else:
        for row in rows:
            if "error" in row:
                print("%-14s ERROR %s" % (row["case"], row["error"]))
            elif "skipped" in row:
                print("%-14s skipped (%s)" % (row["case"], row["skipped"]))
            else:
                print("%-14s %-18s bytes=%-7d pages=%s/%s chars=%-7d segments=%-2d %.3fs%s"
                      % (row["case"], row["engine"], row["bytes"], row["pages_read"],
                         row["pages"], row["chars"], row["segments"],
                         row["seconds"], " truncated" if row["truncated"] else ""))
    return 0 if all("error" not in row for row in rows) else 1


if __name__ == "__main__":
    raise SystemExit(main())

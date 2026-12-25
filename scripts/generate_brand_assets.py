#!/usr/bin/env python3
"""Deterministically render Fluxibri raster brand assets and macOS AppIcon.icns.

Uses native macOS AppKit / CoreGraphics + iconutil so zero third-party Python
packages are required and every Bezier curve matches the vector SVG identity.
"""
from __future__ import annotations

from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

REPO = Path(__file__).resolve().parents[1]

SWIFT_RENDERER = r"""
import AppKit
import CoreGraphics
import Foundation

func color(_ r: CGFloat, _ g: CGFloat, _ b: CGFloat, _ a: CGFloat = 1.0) -> NSColor {
    return NSColor(srgbRed: r / 255.0, green: g / 255.0, blue: b / 255.0, alpha: a)
}

/// Draw the Fluxibri Solar Hummingbird emblem inside a 64x64 logical coordinate space
/// (top-left origin flipped so coordinates match docs/assets/logo.svg 1:1).
func drawEmblem(in ctx: CGContext, size: CGFloat, includeContainer: Bool, macOSInset: Bool) {
    ctx.saveGState()
    // Flip to top-left 64x64 SVG coordinate system
    ctx.translateBy(x: 0, y: size)
    ctx.scaleBy(x: size / 64.0, y: -size / 64.0)

    let cs = CGColorSpace(name: CGColorSpace.sRGB)!

    if includeContainer {
        let inset: CGFloat = macOSInset ? 6.2 : 2.0
        let box = CGRect(x: inset, y: inset, width: 64.0 - inset * 2.0, height: 64.0 - inset * 2.0)
        let radius: CGFloat = macOSInset ? 13.8 : 15.0
        let bgPath = CGPath(roundedRect: box, cornerWidth: radius, cornerHeight: radius, transform: nil)

        if macOSInset {
            ctx.saveGState()
            ctx.setShadow(
                offset: CGSize(width: 0, height: 1.4),
                blur: 3.2,
                color: color(3, 12, 16, 0.48).cgColor
            )
            ctx.addPath(bgPath)
            ctx.setFillColor(color(11, 37, 44).cgColor)
            ctx.fillPath()
            ctx.restoreGState()
        }

        ctx.saveGState()
        ctx.addPath(bgPath)
        ctx.clip()

        let bgGrad = CGGradient(
            colorsSpace: cs,
            colors: [
                color(20, 66, 76).cgColor,
                color(11, 37, 44).cgColor,
                color(6, 21, 26).cgColor,
            ] as CFArray,
            locations: [0.0, 0.55, 1.0]
        )!
        ctx.drawLinearGradient(
            bgGrad,
            start: CGPoint(x: 8, y: 6),
            end: CGPoint(x: 56, y: 58),
            options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
        )

        let glowGrad = CGGradient(
            colorsSpace: cs,
            colors: [
                color(251, 191, 36, 0.30).cgColor,
                color(20, 184, 166, 0.10).cgColor,
                color(7, 24, 29, 0.0).cgColor,
            ] as CFArray,
            locations: [0.0, 0.62, 1.0]
        )!
        ctx.drawRadialGradient(
            glowGrad,
            startCenter: CGPoint(x: 39, y: 23),
            startRadius: 1.0,
            endCenter: CGPoint(x: 38, y: 25),
            endRadius: 25.0,
            options: []
        )
        ctx.restoreGState()

        ctx.saveGState()
        ctx.addPath(bgPath)
        ctx.setStrokeColor(color(94, 234, 212, 0.36).cgColor)
        ctx.setLineWidth(macOSInset ? 1.1 : 1.4)
        ctx.strokePath()
        ctx.restoreGState()
    }

    if macOSInset {
        ctx.translateBy(x: 32, y: 32)
        ctx.scaleBy(x: 0.86, y: 0.86)
        ctx.translateBy(x: -32, y: -32)
    }

    // 1. Solar arc / Powergate admission ring
    let arcPath = CGMutablePath()
    // Center (32, 33), radius 18.5; arc from lower-left around top to right
    arcPath.addArc(
        center: CGPoint(x: 31.2, y: 32.8),
        radius: 18.2,
        startAngle: 2.52,
        endAngle: 0.15,
        clockwise: false
    )
    ctx.saveGState()
    ctx.addPath(arcPath)
    ctx.setLineCap(.round)
    ctx.setLineWidth(2.8)
    ctx.replacePathWithStrokedPath()
    ctx.clip()
    let sunGrad = CGGradient(
        colorsSpace: cs,
        colors: [
            color(245, 158, 11).cgColor,
            color(251, 191, 36).cgColor,
            color(254, 240, 138).cgColor,
        ] as CFArray,
        locations: [0.0, 0.55, 1.0]
    )!
    ctx.drawLinearGradient(
        sunGrad,
        start: CGPoint(x: 14, y: 46),
        end: CGPoint(x: 49, y: 15),
        options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
    )
    ctx.restoreGState()

    // 2. Four-point solar spark
    let spark = CGMutablePath()
    spark.move(to: CGPoint(x: 52.0, y: 15.2))
    spark.addLine(to: CGPoint(x: 53.4, y: 18.6))
    spark.addLine(to: CGPoint(x: 56.8, y: 20.0))
    spark.addLine(to: CGPoint(x: 53.4, y: 21.4))
    spark.addLine(to: CGPoint(x: 52.0, y: 24.8))
    spark.addLine(to: CGPoint(x: 50.6, y: 21.4))
    spark.addLine(to: CGPoint(x: 47.2, y: 20.0))
    spark.addLine(to: CGPoint(x: 50.6, y: 18.6))
    spark.closeSubpath()
    ctx.saveGState()
    ctx.addPath(spark)
    ctx.setFillColor(color(254, 240, 138).cgColor)
    ctx.fillPath()
    ctx.restoreGState()

    // 3. Secondary solar-lit upper wing
    let upperWing = CGMutablePath()
    upperWing.move(to: CGPoint(x: 21.0, y: 12.5))
    upperWing.addCurve(
        to: CGPoint(x: 35.2, y: 26.2),
        control1: CGPoint(x: 28.5, y: 14.0),
        control2: CGPoint(x: 33.8, y: 19.2)
    )
    upperWing.addLine(to: CGPoint(x: 26.5, y: 26.8))
    upperWing.addCurve(
        to: CGPoint(x: 21.0, y: 12.5),
        control1: CGPoint(x: 23.2, y: 21.5),
        control2: CGPoint(x: 21.4, y: 17.2)
    )
    upperWing.closeSubpath()
    ctx.saveGState()
    ctx.addPath(upperWing)
    ctx.clip()
    let amberWingGrad = CGGradient(
        colorsSpace: cs,
        colors: [
            color(254, 240, 138).cgColor,
            color(251, 191, 36).cgColor,
            color(217, 119, 6).cgColor,
        ] as CFArray,
        locations: [0.0, 0.52, 1.0]
    )!
    ctx.drawLinearGradient(
        amberWingGrad,
        start: CGPoint(x: 18, y: 12),
        end: CGPoint(x: 35, y: 28),
        options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
    )
    ctx.restoreGState()

    // 4. Primary swept hummingbird wing
    let mainWing = CGMutablePath()
    mainWing.move(to: CGPoint(x: 10.5, y: 17.5))
    mainWing.addCurve(
        to: CGPoint(x: 34.8, y: 28.6),
        control1: CGPoint(x: 19.5, y: 17.2),
        control2: CGPoint(x: 28.5, y: 21.4)
    )
    mainWing.addLine(to: CGPoint(x: 25.4, y: 34.4))
    mainWing.addCurve(
        to: CGPoint(x: 10.5, y: 17.5),
        control1: CGPoint(x: 18.2, y: 30.2),
        control2: CGPoint(x: 13.2, y: 24.4)
    )
    mainWing.closeSubpath()
    ctx.saveGState()
    ctx.addPath(mainWing)
    ctx.clip()
    let wingGrad = CGGradient(
        colorsSpace: cs,
        colors: [
            color(94, 234, 212).cgColor,
            color(20, 184, 166).cgColor,
            color(15, 118, 110).cgColor,
        ] as CFArray,
        locations: [0.0, 0.5, 1.0]
    )!
    ctx.drawLinearGradient(
        wingGrad,
        start: CGPoint(x: 10, y: 16),
        end: CGPoint(x: 38, y: 36),
        options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
    )
    ctx.restoreGState()

    // 5. Hummingbird head, breast, and streamlined body
    let body = CGMutablePath()
    body.move(to: CGPoint(x: 34.5, y: 22.8))
    body.addCurve(
        to: CGPoint(x: 42.3, y: 28.2),
        control1: CGPoint(x: 38.2, y: 22.6),
        control2: CGPoint(x: 41.4, y: 24.8)
    )
    body.addCurve(
        to: CGPoint(x: 38.6, y: 37.8),
        control1: CGPoint(x: 42.9, y: 30.8),
        control2: CGPoint(x: 41.7, y: 34.2)
    )
    body.addLine(to: CGPoint(x: 30.5, y: 46.8))
    body.addLine(to: CGPoint(x: 27.6, y: 41.2))
    body.addCurve(
        to: CGPoint(x: 34.5, y: 22.8),
        control1: CGPoint(x: 28.8, y: 35.2),
        control2: CGPoint(x: 30.8, y: 27.4)
    )
    body.closeSubpath()
    ctx.saveGState()
    ctx.addPath(body)
    ctx.clip()
    let bodyGrad = CGGradient(
        colorsSpace: cs,
        colors: [
            color(45, 212, 191).cgColor,
            color(13, 148, 136).cgColor,
            color(17, 94, 89).cgColor,
        ] as CFArray,
        locations: [0.0, 0.6, 1.0]
    )!
    ctx.drawLinearGradient(
        bodyGrad,
        start: CGPoint(x: 36, y: 22),
        end: CGPoint(x: 28, y: 48),
        options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
    )
    ctx.restoreGState()

    // 6. Faceted tail feathers
    let tail = CGMutablePath()
    tail.move(to: CGPoint(x: 27.8, y: 40.8))
    tail.addLine(to: CGPoint(x: 17.5, y: 50.5))
    tail.addLine(to: CGPoint(x: 24.8, y: 49.4))
    tail.addLine(to: CGPoint(x: 22.6, y: 53.5))
    tail.addLine(to: CGPoint(x: 31.2, y: 46.2))
    tail.closeSubpath()
    ctx.saveGState()
    ctx.addPath(tail)
    ctx.setFillColor(color(45, 212, 191).cgColor)
    ctx.fillPath()
    ctx.restoreGState()

    // 7. Needle beak
    let beak = CGMutablePath()
    beak.move(to: CGPoint(x: 41.6, y: 25.8))
    beak.addLine(to: CGPoint(x: 50.2, y: 21.8))
    beak.addLine(to: CGPoint(x: 42.1, y: 28.3))
    beak.closeSubpath()
    ctx.saveGState()
    ctx.addPath(beak)
    ctx.setFillColor(color(254, 240, 138).cgColor)
    ctx.fillPath()
    ctx.restoreGState()

    // 8. Eye + specular highlight
    ctx.saveGState()
    ctx.setFillColor(color(7, 24, 29).cgColor)
    ctx.fillEllipse(in: CGRect(x: 36.85, y: 25.15, width: 2.7, height: 2.7))
    ctx.setFillColor(NSColor.white.cgColor)
    ctx.fillEllipse(in: CGRect(x: 38.1, y: 25.6, width: 1.0, height: 1.0))
    ctx.restoreGState()

    ctx.restoreGState()
}

func writePNG(width: Int, height: Int, opaque: Bool = false, to url: URL, draw: (CGContext) -> Void) throws {
    let rep = NSBitmapImageRep(
        bitmapDataPlanes: nil,
        pixelsWide: width,
        pixelsHigh: height,
        bitsPerSample: 8,
        samplesPerPixel: opaque ? 3 : 4,
        hasAlpha: !opaque,
        isPlanar: false,
        colorSpaceName: .deviceRGB,
        bytesPerRow: 0,
        bitsPerPixel: 0
    )!
    NSGraphicsContext.saveGraphicsState()
    let nsCtx = NSGraphicsContext(bitmapImageRep: rep)!
    NSGraphicsContext.current = nsCtx
    draw(nsCtx.cgContext)
    NSGraphicsContext.restoreGraphicsState()
    guard let data = rep.representation(using: .png, properties: [:]) else {
        throw NSError(domain: "FluxibriBrand", code: 1)
    }
    try data.write(to: url)
}

func drawSocialCard(ctx: CGContext) {
    let w: CGFloat = 1200
    let h: CGFloat = 630
    let cs = CGColorSpace(name: CGColorSpace.sRGB)!

    let _ = cs
    // Crisp obsidian-teal base (compresses cleanly under 90 KB for OpenGraph & inline previews)
    ctx.setFillColor(color(7, 22, 27).cgColor)
    ctx.fill(CGRect(x: 0, y: 0, width: w, height: h))

    // Stepped concentric solar aura discs top-right
    for (r, a) in [(CGFloat(360), CGFloat(0.035)), (CGFloat(250), CGFloat(0.045)), (CGFloat(150), CGFloat(0.065))] {
        ctx.setFillColor(color(245, 158, 11, a).cgColor)
        ctx.fillEllipse(in: CGRect(x: 1040 - r, y: 500 - r, width: r * 2, height: r * 2))
    }
    for (r, a) in [(CGFloat(300), CGFloat(0.04)), (CGFloat(180), CGFloat(0.055))] {
        ctx.setFillColor(color(20, 184, 166, a).cgColor)
        ctx.fillEllipse(in: CGRect(x: 170 - r, y: 450 - r, width: r * 2, height: r * 2))
    }



    // Inner glass frame
    let cardRect = CGRect(x: 48, y: 48, width: w - 96, height: h - 96)
    let cardPath = CGPath(roundedRect: cardRect, cornerWidth: 28, cornerHeight: 28, transform: nil)
    ctx.saveGState()
    ctx.addPath(cardPath)
    ctx.setFillColor(color(11, 33, 40, 0.68).cgColor)
    ctx.fillPath()
    ctx.addPath(cardPath)
    ctx.setStrokeColor(color(94, 234, 212, 0.24).cgColor)
    ctx.setLineWidth(1.5)
    ctx.strokePath()
    ctx.restoreGState()

    // Decorative right-side solar horizon rings
    ctx.saveGState()
    ctx.addPath(cardPath)
    ctx.clip()
    for (r, alpha) in [(CGFloat(210), CGFloat(0.16)), (CGFloat(290), CGFloat(0.10)), (CGFloat(370), CGFloat(0.06))] {
        ctx.setStrokeColor(color(251, 191, 36, alpha).cgColor)
        ctx.setLineWidth(1.5)
        ctx.strokeEllipse(in: CGRect(x: 1030 - r, y: 315 - r, width: r * 2, height: r * 2))
    }
    ctx.restoreGState()

    // Emblem at top-left inside frame (CoreGraphics unflipped y: bottom=0, top=630)
    ctx.saveGState()
    ctx.translateBy(x: 96, y: 410)
    drawEmblem(in: ctx, size: 124, includeContainer: true, macOSInset: false)
    ctx.restoreGState()

    // Eyebrow pill next to emblem
    let pillRect = CGRect(x: 244, y: 486, width: 326, height: 34)
    let pillPath = CGPath(roundedRect: pillRect, cornerWidth: 17, cornerHeight: 17, transform: nil)
    ctx.saveGState()
    ctx.addPath(pillPath)
    ctx.setFillColor(color(245, 158, 11, 0.14).cgColor)
    ctx.fillPath()
    ctx.addPath(pillPath)
    ctx.setStrokeColor(color(251, 191, 36, 0.42).cgColor)
    ctx.setLineWidth(1.0)
    ctx.strokePath()
    ctx.restoreGState()

    let eyebrowAttrs: [NSAttributedString.Key: Any] = [
        .font: NSFont.systemFont(ofSize: 13.5, weight: .bold),
        .foregroundColor: color(253, 230, 138),
        .kern: 1.6,
    ]
    NSString(string: "☀  SOLAR-POWERED LOCAL AI").draw(at: CGPoint(x: 262, y: 494), withAttributes: eyebrowAttrs)

    // Main brand title
    let titleStr = NSMutableAttributedString(
        string: "Flux",
        attributes: [
            .font: NSFont.systemFont(ofSize: 66, weight: .heavy),
            .foregroundColor: color(243, 250, 252),
            .kern: -1.4,
        ]
    )
    titleStr.append(NSAttributedString(
        string: "ibri",
        attributes: [
            .font: NSFont.systemFont(ofSize: 66, weight: .heavy),
            .foregroundColor: color(94, 234, 212),
            .kern: -1.4,
        ]
    ))
    titleStr.draw(at: CGPoint(x: 242, y: 404))

    // Headline statement
    let headline = "Private AI across your home devices — governed by live rooftop sunshine."
    headline.draw(
        in: CGRect(x: 96, y: 298, width: 980, height: 84),
        withAttributes: [
            .font: NSFont.systemFont(ofSize: 30, weight: .bold),
            .foregroundColor: color(236, 246, 249),
        ]
    )

    // Subtitle
    let subtitle = "Zero cloud fallback · Native Apple MLX, NVIDIA CUDA, Snapdragon Hexagon NPU & Raspberry Pi AX8850 · Rust Powergate & 7 Lean 4 proof suites"
    let para = NSMutableParagraphStyle()
    para.lineSpacing = 5
    subtitle.draw(
        in: CGRect(x: 96, y: 214, width: 980, height: 72),
        withAttributes: [
            .font: NSFont.systemFont(ofSize: 20, weight: .medium),
            .foregroundColor: color(158, 188, 198),
            .paragraphStyle: para,
        ]
    )

    // Bottom capability chips
    let chips = [
        ("Rust Powergate :8091", "6.1 MB RSS · Fail-Closed"),
        ("Heterogeneous Fleet", "Gemma 4 · Qwen 3.5 · Qwen 4"),
        ("Voice, Vision & 3D", "Split Audio · Cutouts · GLB"),
        ("Formally Verified", "7 Lean 4 Suites · MIT"),
    ]
    var chipX: CGFloat = 96
    for (top, bottom) in chips {
        let cw: CGFloat = 242
        let ch: CGFloat = 76
        let rect = CGRect(x: chipX, y: 96, width: cw, height: ch)
        let path = CGPath(roundedRect: rect, cornerWidth: 14, cornerHeight: 14, transform: nil)
        ctx.saveGState()
        ctx.addPath(path)
        ctx.setFillColor(color(16, 48, 57, 0.82).cgColor)
        ctx.fillPath()
        ctx.addPath(path)
        ctx.setStrokeColor(color(45, 212, 191, 0.28).cgColor)
        ctx.setLineWidth(1.0)
        ctx.strokePath()
        ctx.restoreGState()

        NSString(string: top).draw(
            at: CGPoint(x: chipX + 16, y: 140),
            withAttributes: [
                .font: NSFont.systemFont(ofSize: 15, weight: .bold),
                .foregroundColor: color(241, 248, 250),
            ]
        )
        NSString(string: bottom).draw(
            at: CGPoint(x: chipX + 16, y: 114),
            withAttributes: [
                .font: NSFont.systemFont(ofSize: 13, weight: .medium),
                .foregroundColor: color(94, 234, 212),
            ]
        )
        chipX += cw + 14
    }
}

let args = CommandLine.arguments
let iconsetDir = URL(fileURLWithPath: args[1])
let faviconPath = URL(fileURLWithPath: args[2])
let socialPath = URL(fileURLWithPath: args[3])

let iconSlices: [(String, Int)] = [
    ("icon_16x16.png", 16),
    ("icon_16x16@2x.png", 32),
    ("icon_32x32.png", 32),
    ("icon_32x32@2x.png", 64),
    ("icon_128x128.png", 128),
    ("icon_128x128@2x.png", 256),
    ("icon_256x256.png", 256),
    ("icon_256x256@2x.png", 512),
    ("icon_512x512.png", 512),
    ("icon_512x512@2x.png", 1024),
]

for (filename, px) in iconSlices {
    try writePNG(width: px, height: px, to: iconsetDir.appendingPathComponent(filename)) { ctx in
        drawEmblem(in: ctx, size: CGFloat(px), includeContainer: true, macOSInset: true)
    }
}

try writePNG(width: 64, height: 64, to: faviconPath) { ctx in
    drawEmblem(in: ctx, size: 64, includeContainer: true, macOSInset: false)
}

try writePNG(width: 1200, height: 630, to: socialPath) { ctx in
    drawSocialCard(ctx: ctx)
}
"""




def quantize_png_256(path: Path) -> None:
    """Pack an opaque brand PNG into 256-color PLTE (<60 KB) using pure stdlib."""
    import collections
    import struct
    import zlib

    data = path.read_bytes()
    assert data[:8] == b"\x89PNG\r\n\x1a\n"
    pos = 8
    ihdr = None
    idat_parts = []
    while pos < len(data):
        length, ctype = struct.unpack(">I4s", data[pos : pos + 8])
        chunk = data[pos + 8 : pos + 8 + length]
        pos += 12 + length
        if ctype == b"IHDR":
            ihdr = chunk
        elif ctype == b"IDAT":
            idat_parts.append(chunk)
        elif ctype == b"IEND":
            break
    assert ihdr is not None
    w, h, depth, ctype_id, _, _, _ = struct.unpack(">IIBBBBB", ihdr)
    if depth != 8 or ctype_id not in (2, 6):
        return
    raw = zlib.decompress(b"".join(idat_parts))
    bpp = 3 if ctype_id == 2 else 4
    stride = w * bpp
    prev = bytearray(stride)
    off = 0
    pixels: list[tuple[int, int, int]] = []
    for _ in range(h):
        f = raw[off]
        cur = bytearray(raw[off + 1 : off + 1 + stride])
        off += 1 + stride
        if f == 1:
            for i in range(bpp, stride):
                cur[i] = (cur[i] + cur[i - bpp]) & 0xFF
        elif f == 2:
            for i in range(stride):
                cur[i] = (cur[i] + prev[i]) & 0xFF
        elif f == 3:
            for i in range(stride):
                a = cur[i - bpp] if i >= bpp else 0
                cur[i] = (cur[i] + ((a + prev[i]) >> 1)) & 0xFF
        elif f == 4:
            for i in range(stride):
                a = cur[i - bpp] if i >= bpp else 0
                b = prev[i]
                c = prev[i - bpp] if i >= bpp else 0
                p = a + b - c
                pa, pb, pc = abs(p - a), abs(p - b), abs(p - c)
                pr = a if (pa <= pb and pa <= pc) else (b if pb <= pc else c)
                cur[i] = (cur[i] + pr) & 0xFF
        for x in range(0, stride, bpp):
            pixels.append((cur[x] & 0xFC, cur[x + 1] & 0xFC, cur[x + 2] & 0xFC))
        prev = cur

    counts = collections.Counter(pixels)
    palette: list[tuple[int, int, int]] = []
    for color_rgb, _ in counts.most_common():
        if len(palette) < 256:
            if all(
                abs(color_rgb[0] - p[0]) + abs(color_rgb[1] - p[1]) + abs(color_rgb[2] - p[2]) >= 10
                for p in palette
            ):
                palette.append(color_rgb)
        else:
            break
    if len(palette) < 256:
        for color_rgb, _ in counts.most_common():
            if len(palette) >= 256:
                break
            if color_rgb not in palette:
                palette.append(color_rgb)

    cache: dict[tuple[int, int, int], int] = {p: idx for idx, p in enumerate(palette)}

    def nearest(c: tuple[int, int, int]) -> int:
        hit = cache.get(c)
        if hit is not None:
            return hit
        best_i = 0
        best_d = 1_000_000
        r, g, b = c
        for idx, (pr, pg, pb) in enumerate(palette):
            d = (r - pr) * (r - pr) + (g - pg) * (g - pg) + (b - pb) * (b - pb)
            if d < best_d:
                best_d = d
                best_i = idx
        cache[c] = best_i
        return best_i

    scan = bytearray()
    idx_pos = 0
    for _ in range(h):
        scan.append(0)
        for _ in range(w):
            scan.append(nearest(pixels[idx_pos]))
            idx_pos += 1

    plte = b"".join(bytes(c) for c in palette)
    idat = zlib.compress(bytes(scan), level=9)

    def mk_chunk(tag: bytes, body: bytes) -> bytes:
        crc = zlib.crc32(tag + body) & 0xFFFFFFFF
        return struct.pack(">I4s", len(body), tag) + body + struct.pack(">I", crc)

    out_ihdr = struct.pack(">IIBBBBB", w, h, 8, 3, 0, 0, 0)
    out = (
        b"\x89PNG\r\n\x1a\n"
        + mk_chunk(b"IHDR", out_ihdr)
        + mk_chunk(b"PLTE", plte)
        + mk_chunk(b"IDAT", idat)
        + mk_chunk(b"IEND", b"")
    )
    path.write_bytes(out)


def main() -> int:
    if not shutil.which("swiftc") or not shutil.which("iconutil"):
        print("Requires macOS command-line tools (swiftc and iconutil).", file=sys.stderr)
        return 1
    assets_dir = REPO / "app" / "Assets"
    assets_dir.mkdir(parents=True, exist_ok=True)
    icns_path = assets_dir / "AppIcon.icns"
    favicon_path = REPO / "docs" / "assets" / "favicon.png"
    social_path = REPO / "docs" / "assets" / "social-card.png"

    with tempfile.TemporaryDirectory(prefix="fluxibri-brand-") as tmp:
        tmp_dir = Path(tmp)
        swift_src = tmp_dir / "render.swift"
        binary = tmp_dir / "render"
        iconset = tmp_dir / "AppIcon.iconset"
        iconset.mkdir()
        swift_src.write_text(SWIFT_RENDERER, encoding="utf-8")
        subprocess.run(
            ["swiftc", "-O", str(swift_src), "-o", str(binary), "-framework", "AppKit", "-framework", "CoreGraphics"],
            check=True,
        )
        subprocess.run([str(binary), str(iconset), str(favicon_path), str(social_path)], check=True)
        subprocess.run(["iconutil", "-c", "icns", str(iconset), "-o", str(icns_path)], check=True)

    quantize_png_256(social_path)
    print(f"generated: {icns_path} ({icns_path.stat().st_size} bytes)")
    print(f"generated: {favicon_path} ({favicon_path.stat().st_size} bytes)")
    print(f"generated: {social_path} ({social_path.stat().st_size} bytes)")
    return 0


if __name__ == "__main__":
    sys.exit(main())

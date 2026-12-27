#!/usr/bin/env python3
"""Deterministically generate all Fluxibri vector & raster brand assets.

Single source of truth for the Fluxibri v2 "Solar Hummingbird" identity in the Minimalist Studio Glossy palette (design/tokens.json):
  - docs/assets/logo.svg                        (64x64 G2-squircle master emblem)
  - docs/assets/brand/fluxibri-mark.svg         (64x64 standalone free-floating hummingbird mark)
  - docs/assets/brand/fluxibri-banner.svg       (1200x300 Minimalist Studio Glossy hero banner, vector-outlined)
  - docs/assets/favicon.svg                     (64x64 optical small-size vector favicon)
  - docs/assets/favicon.png                     (64x64 Retina PNG favicon)
  - docs/assets/brand/fluxibri-wordmark-light.svg (bespoke vector-path logotype for light UI/README)
  - docs/assets/brand/fluxibri-wordmark-dark.svg  (bespoke vector-path logotype for dark UI/README)
  - docs/assets/social-card.png                 (1200x630 OpenGraph card, <60 KB)
  - app/Assets/AppIcon.icns                     (10-slice Retina macOS bundle icon)

Uses native macOS AppKit / CoreGraphics / CoreText + iconutil so zero third-party
Python packages are required and every Bezier curve & vector letterform is 100%
identical across web, GitHub README, MkDocs, and macOS desktop.
"""
from __future__ import annotations

import json
import re
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

REPO = Path(__file__).resolve().parents[1]

TOKENS_DATA = json.loads((REPO / "design" / "tokens.json").read_text(encoding="utf-8"))
TOKENS = TOKENS_DATA["colors"]
GRADIENTS = TOKENS_DATA["gradients"]


def gradient_stops_xml(grad_name: str, *, opacity: float | None = None) -> str:
    """Emit SVG <stop> tags for a named gradient from design/tokens.json."""
    stops = GRADIENTS[grad_name]["stops"]
    denom = max(len(stops) - 1, 1)
    op = f' stop-opacity="{opacity:g}"' if opacity is not None else ""
    lines = []
    for idx, name in enumerate(stops):
        pct = round(idx * 100.0 / denom, 1)
        lines.append(f'      <stop offset="{pct:g}%" stop-color="@{name}@"{op}/>')
    return "\n".join(lines)


def _rgb(name: str) -> tuple[int, int, int]:
    h = TOKENS[name].lstrip("#")
    return (int(h[0:2], 16), int(h[2:4], 16), int(h[4:6], 16))


def _mix(a: tuple[int, int, int], b: tuple[int, int, int], t: float) -> tuple[int, int, int]:
    return tuple(round(x + (y - x) * t) for x, y in zip(a, b))  # type: ignore[return-value]


def resolve_color(spec: str) -> tuple[int, int, int]:
    """Resolve a palette spec built from design/tokens.json colour names.

    ``name`` is a token; ``name:wNN`` / ``name:kNN`` mix NN% toward paper / ink;
    ``a~b:NN`` mixes NN% from token a toward token b.
    """
    base, _, arg = spec.partition(":")
    if "~" in base:
        a, b = base.split("~")
        return _mix(_rgb(a), _rgb(b), int(arg) / 100)
    if arg[:1] == "w":
        return _mix(_rgb(base), _rgb("paper"), int(arg[1:]) / 100)
    if arg[:1] == "k":
        return _mix(_rgb(base), _rgb("ink"), int(arg[1:]) / 100)
    return _rgb(base)


def paint(text: str) -> str:
    """Replace @spec@ with #rrggbb and $spec$ with 'r, g, b' placeholders."""

    def hexa(m: re.Match) -> str:
        return "#%02x%02x%02x" % resolve_color(m[1])

    def comp(m: re.Match) -> str:
        return "%d, %d, %d" % resolve_color(m[1])

    text = re.sub(r"@([a-z0-9~:-]+)@", hexa, text)
    return re.sub(r"\$([a-z0-9~:-]+)\$", comp, text)


SWIFT_RENDERER = r"""
import AppKit
import CoreGraphics
import CoreText
import Foundation

func color(_ r: CGFloat, _ g: CGFloat, _ b: CGFloat, _ a: CGFloat = 1.0) -> NSColor {
    return NSColor(srgbRed: r / 255.0, green: g / 255.0, blue: b / 255.0, alpha: a)
}

/// Build a continuous-curvature G2 superellipse squircle path inside a 64x64 canvas.
func squirclePath(inset: CGFloat) -> CGPath {
    let minV = inset
    let maxV = 64.0 - inset
    let mid: CGFloat = 32.0
    let half = mid - inset
    // Control offsets matching Apple's continuous-curvature icon superellipse (1:1 with logo.svg)
    let c1 = half * 0.5833
    let c2 = half * 0.8067
    let edge = half * 0.9033

    let p = CGMutablePath()
    p.move(to: CGPoint(x: mid, y: minV))
    p.addCurve(
        to: CGPoint(x: mid + edge, y: minV + (half - edge)),
        control1: CGPoint(x: mid + c1, y: minV),
        control2: CGPoint(x: mid + c2, y: minV)
    )
    p.addCurve(
        to: CGPoint(x: maxV, y: mid),
        control1: CGPoint(x: maxV, y: mid - c2),
        control2: CGPoint(x: maxV, y: mid - c1)
    )
    p.addCurve(
        to: CGPoint(x: mid + edge, y: maxV - (half - edge)),
        control1: CGPoint(x: maxV, y: mid + c1),
        control2: CGPoint(x: maxV, y: mid + c2)
    )
    p.addCurve(
        to: CGPoint(x: mid, y: maxV),
        control1: CGPoint(x: mid + c2, y: maxV),
        control2: CGPoint(x: mid + c1, y: maxV)
    )
    p.addCurve(
        to: CGPoint(x: mid - edge, y: maxV - (half - edge)),
        control1: CGPoint(x: mid - c1, y: maxV),
        control2: CGPoint(x: mid - c2, y: maxV)
    )
    p.addCurve(
        to: CGPoint(x: minV, y: mid),
        control1: CGPoint(x: minV, y: mid + c2),
        control2: CGPoint(x: minV, y: mid + c1)
    )
    p.addCurve(
        to: CGPoint(x: mid - edge, y: minV + (half - edge)),
        control1: CGPoint(x: minV, y: mid - c1),
        control2: CGPoint(x: minV, y: mid - c2)
    )
    p.addCurve(
        to: CGPoint(x: mid, y: minV),
        control1: CGPoint(x: mid - c2, y: minV),
        control2: CGPoint(x: mid - c1, y: minV)
    )
    p.closeSubpath()
    return p
}

/// Draw the Fluxibri v2 Solar Hummingbird emblem inside a 64x64 logical coordinate space
/// (top-left origin flipped so coordinates match docs/assets/logo.svg 1:1).
func drawEmblem(
    in ctx: CGContext,
    size: CGFloat,
    includeContainer: Bool,
    macOSInset: Bool,
    smallOptical: Bool
) {
    ctx.saveGState()
    ctx.translateBy(x: 0, y: size)
    ctx.scaleBy(x: size / 64.0, y: -size / 64.0)

    let cs = CGColorSpace(name: CGColorSpace.sRGB)!

    if includeContainer {
        let inset: CGFloat = macOSInset ? 6.0 : 2.0
        let bgPath = squirclePath(inset: inset)

        if macOSInset {
            ctx.saveGState()
            ctx.setShadow(
                offset: CGSize(width: 0, height: 1.5),
                blur: 3.4,
                color: color($ink$, 0.50).cgColor
            )
            ctx.addPath(bgPath)
            ctx.setFillColor(color($ink-2$).cgColor)
            ctx.fillPath()
            ctx.restoreGState()
        }

        ctx.saveGState()
        ctx.addPath(bgPath)
        ctx.clip()

        let bgGrad = CGGradient(
            colorsSpace: cs,
            colors: [
                color($ink-2~violet:30$).cgColor,
                color($ink-2$).cgColor,
                color($ink$).cgColor,
            ] as CFArray,
            locations: [0.0, 0.48, 1.0]
        )!
        ctx.drawLinearGradient(
            bgGrad,
            start: CGPoint(x: 54, y: 8),
            end: CGPoint(x: 10, y: 58),
            options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
        )

        let auraGrad = CGGradient(
            colorsSpace: cs,
            colors: [
                color($yellow$, 0.34).cgColor,
                color($cyan~violet:35$, 0.12).cgColor,
                color($ink$, 0.0).cgColor,
            ] as CFArray,
            locations: [0.0, 0.48, 1.0]
        )!
        ctx.drawRadialGradient(
            auraGrad,
            startCenter: CGPoint(x: 51, y: 17),
            startRadius: 0.5,
            endCenter: CGPoint(x: 48, y: 19),
            endRadius: 32.0,
            options: []
        )

        if !smallOptical {
            ctx.setStrokeColor(color($cyan:w30$, 0.075).cgColor)
            ctx.setLineWidth(0.75)
            ctx.strokeEllipse(in: CGRect(x: 32.5 - 24.2, y: 32.5 - 24.2, width: 48.4, height: 48.4))
        }
        ctx.restoreGState()

        // Dual-tone specular glass rim (warm solar gold top-right -> cool aqua bottom-left)
        let rimPath = squirclePath(inset: inset + 0.55)
        ctx.saveGState()
        ctx.addPath(rimPath)
        ctx.setLineWidth(macOSInset ? 1.05 : 1.15)
        ctx.replacePathWithStrokedPath()
        ctx.clip()
        let rimGrad = CGGradient(
            colorsSpace: cs,
            colors: [
                color($yellow:w40$, 0.56).cgColor,
                color($cyan$, 0.34).cgColor,
                color($cyan~violet:35$, 0.20).cgColor,
            ] as CFArray,
            locations: [0.0, 0.46, 1.0]
        )!
        ctx.drawLinearGradient(
            rimGrad,
            start: CGPoint(x: 56, y: 6),
            end: CGPoint(x: 8, y: 58),
            options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
        )
        ctx.restoreGState()
    }

    if macOSInset {
        ctx.translateBy(x: 32, y: 32)
        ctx.scaleBy(x: 0.85, y: 0.85)
        ctx.translateBy(x: -32, y: -32)
    }

    // 1. Tapered Solar-Gate Horizon Crescent (zero wing intersections)
    let crescent = CGMutablePath()
    if smallOptical {
        crescent.move(to: CGPoint(x: 26.5, y: 53.2))
        crescent.addCurve(
            to: CGPoint(x: 55.0, y: 34.5),
            control1: CGPoint(x: 39.8, y: 56.0),
            control2: CGPoint(x: 52.3, y: 47.6)
        )
        crescent.addCurve(
            to: CGPoint(x: 53.8, y: 20.6),
            control1: CGPoint(x: 56.0, y: 29.6),
            control2: CGPoint(x: 55.5, y: 24.8)
        )
        crescent.addCurve(
            to: CGPoint(x: 51.9, y: 21.1),
            control1: CGPoint(x: 53.4, y: 19.6),
            control2: CGPoint(x: 51.8, y: 20.0)
        )
        crescent.addCurve(
            to: CGPoint(x: 52.0, y: 34.0),
            control1: CGPoint(x: 52.9, y: 25.0),
            control2: CGPoint(x: 53.1, y: 29.4)
        )
        crescent.addCurve(
            to: CGPoint(x: 27.0, y: 51.2),
            control1: CGPoint(x: 49.3, y: 44.8),
            control2: CGPoint(x: 38.4, y: 51.8)
        )
        crescent.closeSubpath()
    } else {
        crescent.move(to: CGPoint(x: 26.8, y: 52.8))
        crescent.addCurve(
            to: CGPoint(x: 54.5, y: 34.6),
            control1: CGPoint(x: 39.4, y: 55.4),
            control2: CGPoint(x: 51.8, y: 47.4)
        )
        crescent.addCurve(
            to: CGPoint(x: 53.6, y: 20.6),
            control1: CGPoint(x: 55.5, y: 29.8),
            control2: CGPoint(x: 55.1, y: 24.8)
        )
        crescent.addCurve(
            to: CGPoint(x: 52.5, y: 20.9),
            control1: CGPoint(x: 53.3, y: 19.9),
            control2: CGPoint(x: 52.4, y: 20.1)
        )
        crescent.addCurve(
            to: CGPoint(x: 52.5, y: 34.1),
            control1: CGPoint(x: 53.5, y: 24.9),
            control2: CGPoint(x: 53.6, y: 29.5)
        )
        crescent.addCurve(
            to: CGPoint(x: 27.1, y: 51.6),
            control1: CGPoint(x: 49.8, y: 45.2),
            control2: CGPoint(x: 38.6, y: 52.4)
        )
        crescent.addCurve(
            to: CGPoint(x: 26.8, y: 52.8),
            control1: CGPoint(x: 26.4, y: 51.5),
            control2: CGPoint(x: 26.2, y: 52.6)
        )
        crescent.closeSubpath()
    }
    ctx.saveGState()
    ctx.addPath(crescent)
    ctx.clip()
    let coronaGrad = CGGradient(
        colorsSpace: cs,
        colors: [
            color($pink$, smallOptical ? 0.65 : 0.38).cgColor,
            color($orange$).cgColor,
            color($yellow$).cgColor,
            color($yellow:w50$).cgColor,
        ] as CFArray,
        locations: [0.0, 0.36, 0.76, 1.0]
    )!
    ctx.drawLinearGradient(
        coronaGrad,
        start: CGPoint(x: 27, y: 53),
        end: CGPoint(x: 54, y: 19),
        options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
    )
    ctx.restoreGState()

    if !smallOptical {
        let zenith = CGMutablePath()
        zenith.move(to: CGPoint(x: 32.6, y: 11.3))
        zenith.addCurve(
            to: CGPoint(x: 48.4, y: 13.1),
            control1: CGPoint(x: 38.0, y: 9.9),
            control2: CGPoint(x: 43.6, y: 10.7)
        )
        zenith.addCurve(
            to: CGPoint(x: 47.9, y: 14.1),
            control1: CGPoint(x: 48.7, y: 13.4),
            control2: CGPoint(x: 48.4, y: 14.2)
        )
        zenith.addCurve(
            to: CGPoint(x: 32.6, y: 11.3),
            control1: CGPoint(x: 43.3, y: 12.0),
            control2: CGPoint(x: 37.9, y: 11.2)
        )
        zenith.closeSubpath()
        ctx.saveGState()
        ctx.addPath(zenith)
        ctx.setFillColor(color($yellow:w40$, 0.62).cgColor)
        ctx.fillPath()
        ctx.restoreGState()
    }

    // 2. Solar Nectar Core & 4-Point Flare at (53.4, 15.4) — clean 2.3px air gap from bill tip (49.0, 18.6)
    let sx: CGFloat = 53.4
    let sy: CGFloat = 15.4
    let sr: CGFloat = smallOptical ? 4.3 : 3.8
    let sw: CGFloat = smallOptical ? 1.25 : 0.95
    if !smallOptical {
        ctx.saveGState()
        ctx.setFillColor(color($yellow$, 0.22).cgColor)
        ctx.fillEllipse(in: CGRect(x: sx - 4.4, y: sy - 4.4, width: 8.8, height: 8.8))
        ctx.restoreGState()
    }
    let star = CGMutablePath()
    star.move(to: CGPoint(x: sx, y: sy - sr))
    star.addLine(to: CGPoint(x: sx + sw, y: sy - sw))
    star.addLine(to: CGPoint(x: sx + sr, y: sy))
    star.addLine(to: CGPoint(x: sx + sw, y: sy + sw))
    star.addLine(to: CGPoint(x: sx, y: sy + sr))
    star.addLine(to: CGPoint(x: sx - sw, y: sy + sw))
    star.addLine(to: CGPoint(x: sx - sr, y: sy))
    star.addLine(to: CGPoint(x: sx - sw, y: sy - sw))
    star.closeSubpath()
    ctx.saveGState()
    ctx.addPath(star)
    ctx.setFillColor(color($yellow:w50$).cgColor)
    ctx.fillPath()
    if !smallOptical {
        ctx.setFillColor(NSColor.white.cgColor)
        ctx.fillEllipse(in: CGRect(x: sx - 1.4, y: sy - 1.4, width: 2.8, height: 2.8))
    }
    ctx.restoreGState()

    // 3. Far Solar-Lit Upper Wing
    let upperWing = CGMutablePath()
    upperWing.move(to: CGPoint(x: 34.0, y: 24.8))
    upperWing.addCurve(
        to: CGPoint(x: 19.4, y: 10.0),
        control1: CGPoint(x: 30.8, y: 17.0),
        control2: CGPoint(x: 25.8, y: 12.0)
    )
    upperWing.addCurve(
        to: CGPoint(x: 30.4, y: 27.2),
        control1: CGPoint(x: 20.5, y: 16.4),
        control2: CGPoint(x: 24.2, y: 22.4)
    )
    upperWing.addCurve(
        to: CGPoint(x: 34.0, y: 24.8),
        control1: CGPoint(x: 31.8, y: 26.5),
        control2: CGPoint(x: 33.0, y: 25.7)
    )
    upperWing.closeSubpath()
    ctx.saveGState()
    ctx.addPath(upperWing)
    ctx.clip()
    let amberWingGrad = CGGradient(
        colorsSpace: cs,
        colors: [
            color($yellow:w80$).cgColor,
            color($yellow$).cgColor,
            color($pink$).cgColor,
        ] as CFArray,
        locations: [0.0, 0.48, 1.0]
    )!
    ctx.drawLinearGradient(
        amberWingGrad,
        start: CGPoint(x: 19, y: 10),
        end: CGPoint(x: 34, y: 27),
        options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
    )
    ctx.restoreGState()

    // 4. Forked Scissored Tail Plumes
    if !smallOptical {
        let tailLow = CGMutablePath()
        tailLow.move(to: CGPoint(x: 28.6, y: 39.8))
        tailLow.addCurve(
            to: CGPoint(x: 19.6, y: 54.2),
            control1: CGPoint(x: 25.0, y: 44.8),
            control2: CGPoint(x: 22.0, y: 49.6)
        )
        tailLow.addCurve(
            to: CGPoint(x: 31.6, y: 42.6),
            control1: CGPoint(x: 24.4, y: 51.4),
            control2: CGPoint(x: 28.4, y: 47.4)
        )
        tailLow.closeSubpath()
        ctx.saveGState()
        ctx.addPath(tailLow)
        ctx.clip()
        let tlGrad = CGGradient(
            colorsSpace: cs,
            colors: [color($violet:k25$).cgColor, color($cyan$).cgColor] as CFArray,
            locations: [0.0, 1.0]
        )!
        ctx.drawLinearGradient(tlGrad, start: CGPoint(x: 31, y: 42), end: CGPoint(x: 20, y: 54), options: [.drawsBeforeStartLocation, .drawsAfterEndLocation])
        ctx.restoreGState()
    }

    let tailHigh = CGMutablePath()
    tailHigh.move(to: CGPoint(x: 27.8, y: 38.2))
    tailHigh.addCurve(
        to: CGPoint(x: 14.2, y: 49.6),
        control1: CGPoint(x: 22.6, y: 42.0),
        control2: CGPoint(x: 17.8, y: 45.8)
    )
    tailHigh.addCurve(
        to: CGPoint(x: 30.8, y: 41.8),
        control1: CGPoint(x: 20.2, y: 48.0),
        control2: CGPoint(x: 25.8, y: 45.4)
    )
    tailHigh.closeSubpath()
    ctx.saveGState()
    ctx.addPath(tailHigh)
    ctx.clip()
    let thGrad = CGGradient(
        colorsSpace: cs,
        colors: [color($cyan~violet:60$).cgColor, color($cyan:w30$).cgColor] as CFArray,
        locations: [0.0, 1.0]
    )!
    ctx.drawLinearGradient(thGrad, start: CGPoint(x: 30, y: 40), end: CGPoint(x: 14, y: 50), options: [.drawsBeforeStartLocation, .drawsAfterEndLocation])
    ctx.restoreGState()

    // 5. Streamlined Hummingbird Crown, Continuous Needle Bill & S-Curved Torso
    let body = CGMutablePath()
    body.move(to: CGPoint(x: 32.8, y: 24.0))
    body.addCurve(
        to: CGPoint(x: 41.0, y: 21.1),
        control1: CGPoint(x: 34.0, y: 20.2),
        control2: CGPoint(x: 38.0, y: 19.0)
    )
    body.addCurve(
        to: CGPoint(x: 43.8, y: 21.2),
        control1: CGPoint(x: 41.9, y: 21.7),
        control2: CGPoint(x: 42.6, y: 21.8)
    )
    body.addCurve(
        to: CGPoint(x: 49.0, y: 18.6),
        control1: CGPoint(x: 45.5, y: 20.3),
        control2: CGPoint(x: 47.3, y: 19.3)
    )
    body.addCurve(
        to: CGPoint(x: 43.1, y: 23.8),
        control1: CGPoint(x: 47.1, y: 20.1),
        control2: CGPoint(x: 45.0, y: 21.9)
    )
    body.addCurve(
        to: CGPoint(x: 39.8, y: 36.2),
        control1: CGPoint(x: 43.9, y: 27.2),
        control2: CGPoint(x: 43.0, y: 32.0)
    )
    body.addCurve(
        to: CGPoint(x: 27.6, y: 43.2),
        control1: CGPoint(x: 36.8, y: 40.2),
        control2: CGPoint(x: 32.4, y: 42.8)
    )
    body.addCurve(
        to: CGPoint(x: 27.3, y: 37.4),
        control1: CGPoint(x: 26.8, y: 41.6),
        control2: CGPoint(x: 26.7, y: 39.6)
    )
    body.addCurve(
        to: CGPoint(x: 32.8, y: 24.0),
        control1: CGPoint(x: 28.6, y: 32.8),
        control2: CGPoint(x: 30.4, y: 27.8)
    )
    body.closeSubpath()

    ctx.saveGState()
    ctx.addPath(body)
    ctx.clip()
    let bodyGrad = CGGradient(
        colorsSpace: cs,
        colors: [
            color($cyan:w30$).cgColor,
            color($cyan~violet:35$).cgColor,
            color($violet:k40$).cgColor,
        ] as CFArray,
        locations: [0.0, 0.46, 1.0]
    )!
    ctx.drawLinearGradient(
        bodyGrad,
        start: CGPoint(x: 39, y: 20),
        end: CGPoint(x: 26, y: 45),
        options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
    )
    ctx.restoreGState()

    // Sun-kissed needle bill overlay
    let bill = CGMutablePath()
    bill.move(to: CGPoint(x: 41.2, y: 21.2))
    bill.addCurve(
        to: CGPoint(x: 43.8, y: 21.2),
        control1: CGPoint(x: 42.0, y: 21.7),
        control2: CGPoint(x: 42.7, y: 21.8)
    )
    bill.addCurve(
        to: CGPoint(x: 49.0, y: 18.6),
        control1: CGPoint(x: 45.5, y: 20.3),
        control2: CGPoint(x: 47.3, y: 19.3)
    )
    bill.addCurve(
        to: CGPoint(x: 43.1, y: 23.8),
        control1: CGPoint(x: 47.1, y: 20.1),
        control2: CGPoint(x: 45.0, y: 21.9)
    )
    bill.addCurve(
        to: CGPoint(x: 41.2, y: 21.2),
        control1: CGPoint(x: 42.4, y: 23.0),
        control2: CGPoint(x: 41.7, y: 22.1)
    )
    bill.closeSubpath()
    ctx.saveGState()
    ctx.addPath(bill)
    ctx.clip()
    let billGrad = CGGradient(
        colorsSpace: cs,
        colors: [
            color($yellow:w80$).cgColor,
            color($yellow$).cgColor,
            color($cyan~violet:35$).cgColor,
        ] as CFArray,
        locations: [0.0, 0.58, 1.0]
    )!
    ctx.drawLinearGradient(billGrad, start: CGPoint(x: 49, y: 18.6), end: CGPoint(x: 41.2, y: 23.2), options: [.drawsBeforeStartLocation, .drawsAfterEndLocation])
    ctx.restoreGState()

    // 6. Iridescent Ruby-Gold Solar Gorget (Throat & Hovering Chest)
    let gorget = CGMutablePath()
    gorget.move(to: CGPoint(x: 43.1, y: 23.8))
    gorget.addCurve(
        to: CGPoint(x: 40.1, y: 35.6),
        control1: CGPoint(x: 43.9, y: 27.1),
        control2: CGPoint(x: 43.0, y: 31.5)
    )
    gorget.addCurve(
        to: CGPoint(x: 35.2, y: 29.7),
        control1: CGPoint(x: 37.5, y: 34.9),
        control2: CGPoint(x: 35.5, y: 32.7)
    )
    gorget.addCurve(
        to: CGPoint(x: 40.5, y: 23.7),
        control1: CGPoint(x: 34.9, y: 26.7),
        control2: CGPoint(x: 37.1, y: 24.3)
    )
    gorget.addCurve(
        to: CGPoint(x: 43.1, y: 23.8),
        control1: CGPoint(x: 41.5, y: 23.5),
        control2: CGPoint(x: 42.4, y: 23.6)
    )
    gorget.closeSubpath()
    ctx.saveGState()
    ctx.addPath(gorget)
    ctx.clip()
    let gorgetGrad = CGGradient(
        colorsSpace: cs,
        colors: [
            color($yellow:w80$).cgColor,
            color($yellow$).cgColor,
            color($orange$).cgColor,
        ] as CFArray,
        locations: [0.0, 0.45, 1.0]
    )!
    ctx.drawLinearGradient(gorgetGrad, start: CGPoint(x: 43, y: 24), end: CGPoint(x: 35, y: 35), options: [.drawsBeforeStartLocation, .drawsAfterEndLocation])
    ctx.restoreGState()

    // 7. Secondary Inner Feather Fan (omitted at 16px smallOptical grade for silhouette clarity)
    if !smallOptical {
        let wingSec = CGMutablePath()
        wingSec.move(to: CGPoint(x: 33.6, y: 29.2))
        wingSec.addCurve(
            to: CGPoint(x: 13.6, y: 28.8),
            control1: CGPoint(x: 26.4, y: 28.0),
            control2: CGPoint(x: 19.4, y: 27.8)
        )
        wingSec.addCurve(
            to: CGPoint(x: 30.8, y: 36.4),
            control1: CGPoint(x: 17.6, y: 33.2),
            control2: CGPoint(x: 23.8, y: 36.0)
        )
        wingSec.addCurve(
            to: CGPoint(x: 33.6, y: 29.2),
            control1: CGPoint(x: 32.4, y: 34.1),
            control2: CGPoint(x: 33.4, y: 31.7)
        )
        wingSec.closeSubpath()
        ctx.saveGState()
        ctx.addPath(wingSec)
        ctx.clip()
        let wsGrad = CGGradient(
            colorsSpace: cs,
            colors: [
                color($cyan:w30$).cgColor,
                color($cyan~violet:60$).cgColor,
                color($violet:k25$).cgColor,
            ] as CFArray,
            locations: [0.0, 0.55, 1.0]
        )!
        ctx.drawLinearGradient(wsGrad, start: CGPoint(x: 14, y: 28), end: CGPoint(x: 33, y: 36), options: [.drawsBeforeStartLocation, .drawsAfterEndLocation])
        ctx.restoreGState()
    }

    // 8. Primary Swept Hero Wing + subtle separation shadow + specular leading-edge highlight
    let wingPri = CGMutablePath()
    wingPri.move(to: CGPoint(x: 34.6, y: 26.8))
    wingPri.addCurve(
        to: CGPoint(x: 8.2, y: 17.0),
        control1: CGPoint(x: 26.2, y: 20.6),
        control2: CGPoint(x: 17.2, y: 17.3)
    )
    wingPri.addCurve(
        to: CGPoint(x: 28.2, y: 33.1),
        control1: CGPoint(x: 11.6, y: 24.0),
        control2: CGPoint(x: 18.4, y: 29.8)
    )
    wingPri.addCurve(
        to: CGPoint(x: 34.6, y: 26.8),
        control1: CGPoint(x: 31.2, y: 31.7),
        control2: CGPoint(x: 33.4, y: 29.5)
    )
    wingPri.closeSubpath()

    if !smallOptical {
        ctx.saveGState()
        ctx.translateBy(x: 0, y: 0.9)
        ctx.addPath(wingPri)
        ctx.setFillColor(color($ink$, 0.32).cgColor)
        ctx.fillPath()
        ctx.restoreGState()
    }

    ctx.saveGState()
    ctx.addPath(wingPri)
    ctx.clip()
    let wpGrad = CGGradient(
        colorsSpace: cs,
        colors: [
            color($cyan:w50$).cgColor,
            color($cyan$).cgColor,
            color($violet$).cgColor,
        ] as CFArray,
        locations: [0.0, 0.45, 1.0]
    )!
    ctx.drawLinearGradient(wpGrad, start: CGPoint(x: 8, y: 16), end: CGPoint(x: 35, y: 33), options: [.drawsBeforeStartLocation, .drawsAfterEndLocation])
    ctx.restoreGState()

    if !smallOptical {
        let rim = CGMutablePath()
        rim.move(to: CGPoint(x: 8.7, y: 17.2))
        rim.addCurve(
            to: CGPoint(x: 34.2, y: 26.7),
            control1: CGPoint(x: 17.3, y: 17.6),
            control2: CGPoint(x: 25.9, y: 20.9)
        )
        ctx.saveGState()
        ctx.addPath(rim)
        ctx.setStrokeColor(color($cyan:w80$, 0.58).cgColor)
        ctx.setLineWidth(0.65)
        ctx.setLineCap(.round)
        ctx.strokePath()
        ctx.restoreGState()
    }

    // 9. Expressive Obsidian Eye + Orbital Ring + Pinpoint Catchlight
    ctx.saveGState()
    let er: CGFloat = smallOptical ? 1.55 : 1.42
    ctx.setFillColor(color($ink$).cgColor)
    ctx.fillEllipse(in: CGRect(x: 38.6 - er, y: 22.7 - er, width: er * 2, height: er * 2))
    if !smallOptical {
        ctx.setStrokeColor(color($cyan:w80$, 0.38).cgColor)
        ctx.setLineWidth(0.35)
        ctx.strokeEllipse(in: CGRect(x: 38.6 - 1.64, y: 22.7 - 1.64, width: 3.28, height: 3.28))
        ctx.setFillColor(NSColor.white.cgColor)
        ctx.fillEllipse(in: CGRect(x: 39.05 - 0.52, y: 22.3 - 0.52, width: 1.04, height: 1.04))
    }
    ctx.restoreGState()

    ctx.restoreGState()
}

/// Convert a CGPath (in CoreText bottom-left glyph coordinates) into a compact SVG path `d`
/// placed at `(originX, baselineY)` in SVG top-left coordinates.
func cgPathToSVG(_ path: CGPath, originX: CGFloat, baselineY: CGFloat, decimals: Int = 2) -> String {
    var parts: [String] = []
    let formatSpec = decimals == 1 ? "%.1f" : "%.2f"
    func fmt(_ v: CGFloat) -> String {
        let s = String(format: formatSpec, Double(v))
        if decimals == 1 {
            return s.hasSuffix(".0") ? String(s.dropLast(2)) : s
        }
        if s.hasSuffix(".00") { return String(s.dropLast(3)) }
        if s.hasSuffix("0") { return String(s.dropLast(1)) }
        return s
    }
    path.applyWithBlock { ptr in
        let el = ptr.pointee
        let pts = el.points
        switch el.type {
        case .moveToPoint:
            parts.append("M\(fmt(originX + pts[0].x)) \(fmt(baselineY - pts[0].y))")
        case .addLineToPoint:
            parts.append("L\(fmt(originX + pts[0].x)) \(fmt(baselineY - pts[0].y))")
        case .addQuadCurveToPoint:
            parts.append("Q\(fmt(originX + pts[0].x)) \(fmt(baselineY - pts[0].y)) \(fmt(originX + pts[1].x)) \(fmt(baselineY - pts[1].y))")
        case .addCurveToPoint:
            parts.append("C\(fmt(originX + pts[0].x)) \(fmt(baselineY - pts[0].y)) \(fmt(originX + pts[1].x)) \(fmt(baselineY - pts[1].y)) \(fmt(originX + pts[2].x)) \(fmt(baselineY - pts[2].y))")
        case .closeSubpath:
            parts.append("Z")
        @unknown default:
            break
        }
    }
    return parts.joined(separator: " ")
}

struct WordmarkMetrics: Codable {
    let fluxPath: String
    let ibriPath: String
    let sparkX: Double
    let sparkY: Double
    let totalWidth: Double
}

struct TextOutline: Codable {
    let path: String
    let width: Double
}

struct BrandVectorMetrics: Codable {
    let wordmark: WordmarkMetrics
    let wordmarkSubtitle: TextOutline
    let bannerWordmark: WordmarkMetrics
    let bannerTagline: TextOutline
}

/// Extract deterministic SVG vector outlines for any CoreText string so GitHub's SVG
/// sandbox renders identical typography with zero font fallback.
func extractTextOutline(
    _ text: String,
    originX: CGFloat,
    baselineY: CGFloat,
    fontSize: CGFloat,
    weight: NSFont.Weight,
    kern: CGFloat = 0.0,
    decimals: Int = 1
) -> TextOutline {
    let font = NSFont.systemFont(ofSize: fontSize, weight: weight)
    let ctFont = font as CTFont
    let attr = NSAttributedString(
        string: text,
        attributes: [.font: font, .kern: kern as NSNumber]
    )
    let line = CTLineCreateWithAttributedString(attr)
    let runs = CTLineGetGlyphRuns(line) as! [CTRun]
    let combined = CGMutablePath()
    var maxRight: CGFloat = 0
    for run in runs {
        let count = CTRunGetGlyphCount(run)
        let runAttrs = CTRunGetAttributes(run) as NSDictionary
        let runFont = (runAttrs[kCTFontAttributeName as String] as! CTFont?) ?? ctFont
        var glyphs = [CGGlyph](repeating: 0, count: count)
        var positions = [CGPoint](repeating: .zero, count: count)
        CTRunGetGlyphs(run, CFRangeMake(0, count), &glyphs)
        CTRunGetPositions(run, CFRangeMake(0, count), &positions)
        for i in 0..<count {
            if let gp = CTFontCreatePathForGlyph(runFont, glyphs[i], nil) {
                let pos = positions[i]
                let b = gp.boundingBoxOfPath
                combined.addPath(gp, transform: CGAffineTransform(translationX: pos.x, y: pos.y))
                maxRight = max(maxRight, pos.x + b.origin.x + b.size.width)
            }
        }
    }
    return TextOutline(
        path: cgPathToSVG(combined, originX: originX, baselineY: baselineY, decimals: decimals),
        width: Double(maxRight)
    )
}

/// Extract deterministic SVG vector outlines for `Flux` + `ıbri` (dotless first i)
/// plus the exact sub-pixel center `(sparkX, sparkY)` for the custom Solar Spark tittle.
func extractWordmark(originX: CGFloat, baselineY: CGFloat, fontSize: CGFloat, kern: CGFloat) -> (WordmarkMetrics, CGPath, CGPath, CGPoint) {
    let font = NSFont.systemFont(ofSize: fontSize, weight: .heavy)
    let ctFont = font as CTFont
    // "Flux\u{0131}bri": glyphs 0..3 = "Flux", glyphs 4..7 = "ıbri"
    let attr = NSAttributedString(
        string: "Flux\u{0131}bri",
        attributes: [.font: font, .kern: kern as NSNumber]
    )
    let line = CTLineCreateWithAttributedString(attr)
    let runs = CTLineGetGlyphRuns(line) as! [CTRun]
    let fluxCG = CGMutablePath()
    let ibriCG = CGMutablePath()
    var sparkCenter = CGPoint(x: originX + 92.0, y: baselineY - 31.0)
    var tittleCenterYAboveBaseline: CGFloat = fontSize * 0.675
    var maxRight: CGFloat = 0

    // Measure standard 'i' tittle vertical center from glyph[7] vs dotless glyph[4]
    var dotlessTop: CGFloat = 0
    var dottedTop: CGFloat = 0
    var stemCenterX: CGFloat = 0

    var idxGlobal = 0
    for run in runs {
        let count = CTRunGetGlyphCount(run)
        var glyphs = [CGGlyph](repeating: 0, count: count)
        var positions = [CGPoint](repeating: .zero, count: count)
        CTRunGetGlyphs(run, CFRangeMake(0, count), &glyphs)
        CTRunGetPositions(run, CFRangeMake(0, count), &positions)
        for i in 0..<count {
            if let gp = CTFontCreatePathForGlyph(ctFont, glyphs[i], nil) {
                let pos = positions[i]
                let b = gp.boundingBoxOfPath
                let t = CGAffineTransform(translationX: pos.x, y: pos.y)
                if idxGlobal < 4 {
                    fluxCG.addPath(gp, transform: t)
                } else {
                    ibriCG.addPath(gp, transform: t)
                }
                if idxGlobal == 4 {
                    dotlessTop = b.origin.y + b.size.height
                    stemCenterX = pos.x + b.origin.x + b.size.width * 0.5
                }
                if idxGlobal == 7 {
                    dottedTop = b.origin.y + b.size.height
                }
                maxRight = max(maxRight, pos.x + b.origin.x + b.size.width)
            }
            idxGlobal += 1
        }
    }
    if dottedTop > dotlessTop + 2.0 {
        // Place the Solar Spark tittle aligned optically with the second 'i' tittle center
        let tittleRadius = (dottedTop - dotlessTop) * 0.34
        tittleCenterYAboveBaseline = dottedTop - tittleRadius
    }
    sparkCenter = CGPoint(x: originX + stemCenterX, y: baselineY - tittleCenterYAboveBaseline)
    let metrics = WordmarkMetrics(
        fluxPath: cgPathToSVG(fluxCG, originX: originX, baselineY: baselineY),
        ibriPath: cgPathToSVG(ibriCG, originX: originX, baselineY: baselineY),
        sparkX: Double(sparkCenter.x),
        sparkY: Double(sparkCenter.y),
        totalWidth: Double(maxRight)
    )
    return (metrics, fluxCG, ibriCG, CGPoint(x: stemCenterX, y: tittleCenterYAboveBaseline))
}

func writePNG(width: Int, height: Int, to url: URL, draw: (CGContext) -> Void) throws {
    let rep = NSBitmapImageRep(
        bitmapDataPlanes: nil,
        pixelsWide: width,
        pixelsHigh: height,
        bitsPerSample: 8,
        samplesPerPixel: 4,
        hasAlpha: true,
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

    // Minimalist Studio Glossy base: ink-2 field with soft, overlapping colour glows (no hard edges, no drips)
    ctx.setFillColor(color($ink-2$).cgColor)
    ctx.fill(CGRect(x: 0, y: 0, width: w, height: h))
    let glowSpace = CGColorSpace(name: CGColorSpace.sRGB)!
    func glow(_ cx: CGFloat, _ cy: CGFloat, _ r: CGFloat, _ c: NSColor, _ a: CGFloat) {
        let rgb = c.usingColorSpace(.sRGB)!
        let hot = NSColor(srgbRed: rgb.redComponent, green: rgb.greenComponent, blue: rgb.blueComponent, alpha: a).cgColor
        let off = NSColor(srgbRed: rgb.redComponent, green: rgb.greenComponent, blue: rgb.blueComponent, alpha: 0).cgColor
        let g = CGGradient(colorsSpace: glowSpace, colors: [hot, off] as CFArray, locations: [0, 1])!
        ctx.drawRadialGradient(g, startCenter: CGPoint(x: cx, y: cy), startRadius: 0,
                               endCenter: CGPoint(x: cx, y: cy), endRadius: r, options: [])
    }
    glow(1120, 600, 560, color($pink$), 0.62)
    glow(80, 40, 560, color($cyan$), 0.52)
    glow(560, 330, 520, color($violet$), 0.46)
    glow(1150, 30, 420, color($lime$), 0.30)

    // Inner framed glass card
    let cardRect = CGRect(x: 48, y: 48, width: w - 96, height: h - 96)
    let cardPath = CGPath(roundedRect: cardRect, cornerWidth: 28, cornerHeight: 28, transform: nil)
    ctx.saveGState()
    ctx.addPath(cardPath)
    ctx.setFillColor(color($ink-2$, 0.80).cgColor)
    ctx.fillPath()
    ctx.addPath(cardPath)
    ctx.setStrokeColor(color($cyan:w30$, 0.25).cgColor)
    ctx.setLineWidth(1.5)
    ctx.strokePath()
    ctx.restoreGState()

    // Decorative right-side solar telemetry horizon rings
    ctx.saveGState()
    ctx.addPath(cardPath)
    ctx.clip()
    for (r, alpha) in [(CGFloat(210), CGFloat(0.17)), (CGFloat(290), CGFloat(0.11)), (CGFloat(370), CGFloat(0.06))] {
        ctx.setStrokeColor(color($yellow$, alpha).cgColor)
        ctx.setLineWidth(1.5)
        ctx.strokeEllipse(in: CGRect(x: 1040 - r, y: 315 - r, width: r * 2, height: r * 2))
    }
    ctx.restoreGState()

    // v2 Solar Hummingbird Emblem at top-left inside frame (CoreGraphics bottom-left y)
    ctx.saveGState()
    ctx.translateBy(x: 96, y: 406)
    drawEmblem(in: ctx, size: 128, includeContainer: true, macOSInset: false, smallOptical: false)
    ctx.restoreGState()

    // Eyebrow pill next to emblem
    let pillRect = CGRect(x: 248, y: 492, width: 328, height: 34)
    let pillPath = CGPath(roundedRect: pillRect, cornerWidth: 17, cornerHeight: 17, transform: nil)
    ctx.saveGState()
    ctx.addPath(pillPath)
    ctx.setFillColor(color($orange$, 0.14).cgColor)
    ctx.fillPath()
    ctx.addPath(pillPath)
    ctx.setStrokeColor(color($yellow$, 0.44).cgColor)
    ctx.setLineWidth(1.0)
    ctx.strokePath()
    ctx.restoreGState()

    let eyebrowAttrs: [NSAttributedString.Key: Any] = [
        .font: NSFont.systemFont(ofSize: 13.5, weight: .bold),
        .foregroundColor: color($yellow:w40$),
        .kern: 1.6,
    ]
    NSString(string: "\u{2600}  SOLAR-POWERED LOCAL AI").draw(at: CGPoint(x: 266, y: 500), withAttributes: eyebrowAttrs)

    // Bespoke vector logotype ("Flux" + "ıbri" + 4-point Solar Spark tittle!)
    let (_, fluxCG, ibriCG, localSpark) = extractWordmark(originX: 0, baselineY: 0, fontSize: 68, kern: -1.45)
    ctx.saveGState()
    ctx.translateBy(x: 246, y: 416)
    ctx.addPath(fluxCG)
    ctx.setFillColor(color($paper$).cgColor)
    ctx.fillPath()
    ctx.addPath(ibriCG)
    ctx.setFillColor(color($cyan:w30$).cgColor)
    ctx.fillPath()
    // 4-point Solar Spark tittle centered over dotless 'ı'
    let sx = localSpark.x
    let sy = localSpark.y + 1.0
    let sr: CGFloat = 7.2
    let sw: CGFloat = 2.0
    let spark = CGMutablePath()
    spark.move(to: CGPoint(x: sx, y: sy + sr))
    spark.addLine(to: CGPoint(x: sx + sw, y: sy + sw))
    spark.addLine(to: CGPoint(x: sx + sr, y: sy))
    spark.addLine(to: CGPoint(x: sx + sw, y: sy - sw))
    spark.addLine(to: CGPoint(x: sx, y: sy - sr))
    spark.addLine(to: CGPoint(x: sx - sw, y: sy - sw))
    spark.addLine(to: CGPoint(x: sx - sr, y: sy))
    spark.addLine(to: CGPoint(x: sx - sw, y: sy + sw))
    spark.closeSubpath()
    ctx.addPath(spark)
    ctx.setFillColor(color($yellow$).cgColor)
    ctx.fillPath()
    ctx.restoreGState()

    // Headline statement
    let headline = "Private AI across your home devices \u{2014} governed by live rooftop sunshine."
    headline.draw(
        in: CGRect(x: 96, y: 296, width: 980, height: 84),
        withAttributes: [
            .font: NSFont.systemFont(ofSize: 30, weight: .bold),
            .foregroundColor: color($paper$),
        ]
    )

    // Subtitle
    let subtitle = "Fast, private, yours \u{00B7} Native Apple MLX, NVIDIA CUDA, Snapdragon Hexagon NPU & Raspberry Pi AX8850 \u{00B7} Rust Powergate & 7 Lean 4 proof suites"
    let para = NSMutableParagraphStyle()
    para.lineSpacing = 5
    subtitle.draw(
        in: CGRect(x: 96, y: 212, width: 980, height: 72),
        withAttributes: [
            .font: NSFont.systemFont(ofSize: 20, weight: .medium),
            .foregroundColor: color($paper:k20$),
            .paragraphStyle: para,
        ]
    )

    // Bottom capability chips
    let chips = [
        ("Rust Powergate :8091", "6.1 MB RSS \u{00B7} Fail-Closed"),
        ("Heterogeneous Fleet", "Pluggable MLX \u{00B7} GGUF \u{00B7} NPU"),
        ("Voice, Vision & 3D", "Split Audio \u{00B7} Cutouts \u{00B7} GLB"),
        ("Formally Verified", "7 Lean 4 Suites \u{00B7} MIT"),
    ]
    var chipX: CGFloat = 96
    for (top, bottom) in chips {
        let cw: CGFloat = 242
        let ch: CGFloat = 76
        let rect = CGRect(x: chipX, y: 96, width: cw, height: ch)
        let path = CGPath(roundedRect: rect, cornerWidth: 14, cornerHeight: 14, transform: nil)
        ctx.saveGState()
        ctx.addPath(path)
        ctx.setFillColor(color($ink-2~violet:25$, 0.84).cgColor)
        ctx.fillPath()
        ctx.addPath(path)
        ctx.setStrokeColor(color($cyan$, 0.28).cgColor)
        ctx.setLineWidth(1.0)
        ctx.strokePath()
        ctx.restoreGState()

        NSString(string: top).draw(
            at: CGPoint(x: chipX + 16, y: 140),
            withAttributes: [
                .font: NSFont.systemFont(ofSize: 15, weight: .bold),
                .foregroundColor: color($paper$),
            ]
        )
        NSString(string: bottom).draw(
            at: CGPoint(x: chipX + 16, y: 114),
            withAttributes: [
                .font: NSFont.systemFont(ofSize: 13, weight: .medium),
                .foregroundColor: color($cyan:w30$),
            ]
        )
        chipX += cw + 14
    }
}

let args = CommandLine.arguments
let iconsetDir = URL(fileURLWithPath: args[1])
let faviconPath = URL(fileURLWithPath: args[2])
let socialPath = URL(fileURLWithPath: args[3])
let wordmarkJsonPath = URL(fileURLWithPath: args[4])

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
    let small = px <= 32
    try writePNG(width: px, height: px, to: iconsetDir.appendingPathComponent(filename)) { ctx in
        drawEmblem(in: ctx, size: CGFloat(px), includeContainer: true, macOSInset: true, smallOptical: small)
    }
}

try writePNG(width: 64, height: 64, to: faviconPath) { ctx in
    drawEmblem(in: ctx, size: 64, includeContainer: true, macOSInset: false, smallOptical: true)
}

try writePNG(width: 1200, height: 630, to: socialPath) { ctx in
    drawSocialCard(ctx: ctx)
}

let (wmMetrics, _, _, _) = extractWordmark(originX: 120.0, baselineY: 60.0, fontSize: 52.0, kern: -1.30)
let wmSub = extractTextOutline(
    "Local AI at the rhythm of your sun \u{00B7} fast, private, yours",
    originX: 122.0,
    baselineY: 98.0,
    fontSize: 18.5,
    weight: .semibold,
    kern: -0.15,
    decimals: 1
)
let (bannerWm, _, _, _) = extractWordmark(originX: 282.0, baselineY: 148.0, fontSize: 112.0, kern: -2.40)
let bannerTag = extractTextOutline(
    "Local AI at the rhythm of your sun \u{00B7} fast, private, yours",
    originX: 286.0,
    baselineY: 224.0,
    fontSize: 35.0,
    weight: .semibold,
    kern: -0.35,
    decimals: 1
)
let allVectors = BrandVectorMetrics(
    wordmark: wmMetrics,
    wordmarkSubtitle: wmSub,
    bannerWordmark: bannerWm,
    bannerTagline: bannerTag
)
let jsonData = try JSONEncoder().encode(allVectors)
try jsonData.write(to: wordmarkJsonPath)
"""


def build_emblem_inner_svg(prefix: str, *, include_container: bool, small_optical: bool) -> tuple[str, str]:
    """Return `(defs_xml, body_xml)` for the 64x64 Fluxibri v2 Solar Hummingbird mark."""
    p = prefix
    defs = [
        f'    <linearGradient id="{p}-corona" x1="27" y1="53" x2="54" y2="19" gradientUnits="userSpaceOnUse">',
        f'      <stop offset="0%" stop-color="@pink@" stop-opacity="{"0.65" if small_optical else "0.38"}"/>',
        '      <stop offset="36%" stop-color="@orange@"/>',
        '      <stop offset="76%" stop-color="@yellow@"/>',
        '      <stop offset="100%" stop-color="@yellow:w50@"/>',
        '    </linearGradient>',
        f'    <linearGradient id="{p}-wing-sun" x1="19" y1="10" x2="34" y2="27" gradientUnits="userSpaceOnUse">',
        '      <stop offset="0%" stop-color="@yellow:w80@"/>',
        '      <stop offset="48%" stop-color="@yellow@"/>',
        '      <stop offset="100%" stop-color="@pink@"/>',
        '    </linearGradient>',
        f'    <linearGradient id="{p}-wing-main" x1="8" y1="16" x2="35" y2="33" gradientUnits="userSpaceOnUse">',
        '      <stop offset="0%" stop-color="@cyan:w50@"/>',
        '      <stop offset="45%" stop-color="@cyan@"/>',
        '      <stop offset="100%" stop-color="@violet@"/>',
        '    </linearGradient>',
        f'    <linearGradient id="{p}-body" x1="39" y1="20" x2="26" y2="45" gradientUnits="userSpaceOnUse">',
        '      <stop offset="0%" stop-color="@cyan:w30@"/>',
        '      <stop offset="46%" stop-color="@cyan~violet:35@"/>',
        '      <stop offset="100%" stop-color="@violet:k40@"/>',
        '    </linearGradient>',
        f'    <linearGradient id="{p}-gorget" x1="43" y1="24" x2="35" y2="35" gradientUnits="userSpaceOnUse">',
        '      <stop offset="0%" stop-color="@yellow:w80@"/>',
        '      <stop offset="45%" stop-color="@yellow@"/>',
        '      <stop offset="100%" stop-color="@orange@"/>',
        '    </linearGradient>',
        f'    <linearGradient id="{p}-bill" x1="49" y1="18.6" x2="41.2" y2="23.2" gradientUnits="userSpaceOnUse">',
        '      <stop offset="0%" stop-color="@yellow:w80@"/>',
        '      <stop offset="58%" stop-color="@yellow@"/>',
        '      <stop offset="100%" stop-color="@cyan~violet:35@"/>',
        '    </linearGradient>',
        f'    <linearGradient id="{p}-tail-hi" x1="30" y1="40" x2="14" y2="50" gradientUnits="userSpaceOnUse">',
        '      <stop offset="0%" stop-color="@cyan~violet:60@"/>',
        '      <stop offset="100%" stop-color="@cyan:w30@"/>',
        '    </linearGradient>',
    ]
    if not small_optical:
        defs.extend([
            f'    <linearGradient id="{p}-wing-sec" x1="14" y1="28" x2="33" y2="36" gradientUnits="userSpaceOnUse">',
            '      <stop offset="0%" stop-color="@cyan:w30@"/>',
            '      <stop offset="55%" stop-color="@cyan~violet:60@"/>',
            '      <stop offset="100%" stop-color="@violet:k25@"/>',
            '    </linearGradient>',
            f'    <linearGradient id="{p}-tail-lo" x1="31" y1="42" x2="20" y2="54" gradientUnits="userSpaceOnUse">',
            '      <stop offset="0%" stop-color="@violet:k25@"/>',
            '      <stop offset="100%" stop-color="@cyan@"/>',
            '    </linearGradient>',
        ])
    if include_container:
        defs.extend([
            f'    <linearGradient id="{p}-bg" x1="54" y1="8" x2="10" y2="58" gradientUnits="userSpaceOnUse">',
            '      <stop offset="0%" stop-color="@ink-2~violet:30@"/>',
            '      <stop offset="48%" stop-color="@ink-2@"/>',
            '      <stop offset="100%" stop-color="@ink@"/>',
            '    </linearGradient>',
            f'    <linearGradient id="{p}-rim" x1="56" y1="6" x2="8" y2="58" gradientUnits="userSpaceOnUse">',
            '      <stop offset="0%" stop-color="@yellow:w40@" stop-opacity="0.56"/>',
            '      <stop offset="46%" stop-color="@cyan@" stop-opacity="0.34"/>',
            '      <stop offset="100%" stop-color="@cyan~violet:35@" stop-opacity="0.20"/>',
            '    </linearGradient>',
            f'    <radialGradient id="{p}-aura" cx="50" cy="18" r="31" gradientUnits="userSpaceOnUse">',
            '      <stop offset="0%" stop-color="@yellow@" stop-opacity="0.34"/>',
            '      <stop offset="48%" stop-color="@cyan~violet:35@" stop-opacity="0.12"/>',
            '      <stop offset="100%" stop-color="@ink@" stop-opacity="0"/>',
            '    </radialGradient>',
            f'    <clipPath id="{p}-sq">',
            '      <path d="M 32 2 C 49.5 2 56.2 2 59.1 4.9 C 62 7.8 62 14.5 62 32 C 62 49.5 62 56.2 59.1 59.1 C 56.2 62 49.5 62 32 62 C 14.5 62 7.8 62 4.9 59.1 C 2 56.2 2 49.5 2 32 C 2 14.5 2 7.8 4.9 4.9 C 7.8 2 14.5 2 32 2 Z"/>',
            '    </clipPath>',
        ])

    body: list[str] = []
    if include_container:
        body.extend([
            f'  <g clip-path="url(#{p}-sq)">',
            f'    <rect width="64" height="64" fill="url(#{p}-bg)"/>',
            f'    <circle cx="48" cy="19" r="31" fill="url(#{p}-aura)"/>',
        ])
        if not small_optical:
            body.append('    <circle cx="32.5" cy="32.5" r="24.2" fill="none" stroke="@cyan:w30@" stroke-opacity="0.075" stroke-width="0.75"/>')
        body.extend([
            '  </g>',
            f'  <path d="M 32 2.55 C 49.18 2.55 55.76 2.55 58.6 5.4 C 61.45 8.24 61.45 14.82 61.45 32 C 61.45 49.18 61.45 55.76 58.6 58.6 C 55.76 61.45 49.18 61.45 32 61.45 C 14.82 61.45 8.24 61.45 5.4 58.6 C 2.55 55.76 2.55 49.18 2.55 32 C 2.55 14.82 2.55 8.24 5.4 5.4 C 8.24 2.55 14.82 2.55 32 2.55 Z" fill="none" stroke="url(#{p}-rim)" stroke-width="1.15"/>',
        ])

    if small_optical:
        body.append(
            f'  <path d="M 26.5 53.2 C 39.8 56.0 52.3 47.6 55.0 34.5 C 56.0 29.6 55.5 24.8 53.8 20.6 C 53.4 19.6 51.8 20.0 51.9 21.1 C 52.9 25.0 53.1 29.4 52.0 34.0 C 49.3 44.8 38.4 51.8 27.0 51.2 Z" fill="url(#{p}-corona)"/>'
        )
        body.append(
            '  <path d="M 53.4 11.1 L 54.65 14.15 L 57.7 15.4 L 54.65 16.65 L 53.4 19.7 L 52.15 16.65 L 49.1 15.4 L 52.15 14.15 Z" fill="@yellow:w50@"/>'
        )
    else:
        body.extend([
            f'  <path d="M 26.8 52.8 C 39.4 55.4 51.8 47.4 54.5 34.6 C 55.5 29.8 55.1 24.8 53.6 20.6 C 53.3 19.9 52.4 20.1 52.5 20.9 C 53.5 24.9 53.6 29.5 52.5 34.1 C 49.8 45.2 38.6 52.4 27.1 51.6 C 26.4 51.5 26.2 52.6 26.8 52.8 Z" fill="url(#{p}-corona)"/>',
            '  <path d="M 32.6 11.3 C 38.0 9.9 43.6 10.7 48.4 13.1 C 48.7 13.4 48.4 14.2 47.9 14.1 C 43.3 12.0 37.9 11.2 32.6 11.3 Z" fill="@yellow:w40@" fill-opacity="0.62"/>',
            '  <circle cx="53.4" cy="15.4" r="4.4" fill="@yellow@" fill-opacity="0.22"/>',
            '  <path d="M 53.4 11.6 L 54.35 14.45 L 57.2 15.4 L 54.35 16.35 L 53.4 19.2 L 52.45 16.35 L 49.6 15.4 L 52.45 14.45 Z" fill="@yellow:w50@"/>',
            '  <circle cx="53.4" cy="15.4" r="1.4" fill="#FFFFFF"/>',
        ])

    body.append(
        f'  <path d="M 34.0 24.8 C 30.8 17.0 25.8 12.0 19.4 10.0 C 20.5 16.4 24.2 22.4 30.4 27.2 C 31.8 26.5 33.0 25.7 34.0 24.8 Z" fill="url(#{p}-wing-sun)"/>'
    )
    if not small_optical:
        body.append(
            f'  <path d="M 28.6 39.8 C 25.0 44.8 22.0 49.6 19.6 54.2 C 24.4 51.4 28.4 47.4 31.6 42.6 Z" fill="url(#{p}-tail-lo)"/>'
        )
    body.extend([
        f'  <path d="M 27.8 38.2 C 22.6 42.0 17.8 45.8 14.2 49.6 C 20.2 48.0 25.8 45.4 30.8 41.8 Z" fill="url(#{p}-tail-hi)"/>',
        f'  <path d="M 32.8 24.0 C 34.0 20.2 38.0 19.0 41.0 21.1 C 41.9 21.7 42.6 21.8 43.8 21.2 C 45.5 20.3 47.3 19.3 49.0 18.6 C 47.1 20.1 45.0 21.9 43.1 23.8 C 43.9 27.2 43.0 32.0 39.8 36.2 C 36.8 40.2 32.4 42.8 27.6 43.2 C 26.8 41.6 26.7 39.6 27.3 37.4 C 28.6 32.8 30.4 27.8 32.8 24.0 Z" fill="url(#{p}-body)"/>',
        f'  <path d="M 41.2 21.2 C 42.0 21.7 42.7 21.8 43.8 21.2 C 45.5 20.3 47.3 19.3 49.0 18.6 C 47.1 20.1 45.0 21.9 43.1 23.8 C 42.4 23.0 41.7 22.1 41.2 21.2 Z" fill="url(#{p}-bill)"/>',
        f'  <path d="M 43.1 23.8 C 43.9 27.1 43.0 31.5 40.1 35.6 C 37.5 34.9 35.5 32.7 35.2 29.7 C 34.9 26.7 37.1 24.3 40.5 23.7 C 41.5 23.5 42.4 23.6 43.1 23.8 Z" fill="url(#{p}-gorget)"/>',
    ])
    if not small_optical:
        body.extend([
            f'  <path d="M 33.6 29.2 C 26.4 28.0 19.4 27.8 13.6 28.8 C 17.6 33.2 23.8 36.0 30.8 36.4 C 32.4 34.1 33.4 31.7 33.6 29.2 Z" fill="url(#{p}-wing-sec)"/>',
            '  <path d="M 34.6 26.8 C 26.2 20.6 17.2 17.3 8.2 17.0 C 11.6 24.0 18.4 29.8 28.2 33.1 C 31.2 31.7 33.4 29.5 34.6 26.8 Z" fill="@ink@" fill-opacity="0.32" transform="translate(0, 0.9)"/>',
        ])
    body.append(
        f'  <path d="M 34.6 26.8 C 26.2 20.6 17.2 17.3 8.2 17.0 C 11.6 24.0 18.4 29.8 28.2 33.1 C 31.2 31.7 33.4 29.5 34.6 26.8 Z" fill="url(#{p}-wing-main)"/>'
    )
    if not small_optical:
        body.extend([
            '  <path d="M 8.7 17.2 C 17.3 17.6 25.9 20.9 34.2 26.7" fill="none" stroke="@cyan:w80@" stroke-opacity="0.58" stroke-width="0.65" stroke-linecap="round"/>',
            '  <circle cx="38.6" cy="22.7" r="1.42" fill="@ink@"/>',
            '  <circle cx="38.6" cy="22.7" r="1.64" fill="none" stroke="@cyan:w80@" stroke-opacity="0.38" stroke-width="0.35"/>',
            '  <circle cx="39.05" cy="22.3" r="0.52" fill="#FFFFFF"/>',
        ])
    else:
        body.append('  <circle cx="38.6" cy="22.7" r="1.55" fill="@ink@"/>')

    return "\n".join(defs), "\n".join(body)


def _build_emblem_svg(prefix: str, *, include_container: bool, small_optical: bool, label: str) -> str:
    defs_xml, body_xml = build_emblem_inner_svg(
        prefix, include_container=include_container, small_optical=small_optical
    )
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" width="64" height="64" role="img" aria-label="{label}">\n'
        f'  <defs>\n{defs_xml}\n  </defs>\n'
        f'{body_xml}\n'
        '</svg>\n'
    )


def _spark_diamond_path(sx: float, sy: float, sr: float, sw: float) -> str:
    return (
        f"M {sx:.2f} {sy - sr:.2f} "
        f"L {sx + sw:.2f} {sy - sw:.2f} "
        f"L {sx + sr:.2f} {sy:.2f} "
        f"L {sx + sw:.2f} {sy + sw:.2f} "
        f"L {sx:.2f} {sy + sr:.2f} "
        f"L {sx - sw:.2f} {sy + sw:.2f} "
        f"L {sx - sr:.2f} {sy:.2f} "
        f"L {sx - sw:.2f} {sy - sw:.2f} Z"
    )


def _build_wordmark_svg(all_metrics: dict, *, dark: bool) -> str:
    metrics = all_metrics["wordmark"]
    sub = all_metrics["wordmarkSubtitle"]
    p = "fwd" if dark else "fwl"
    defs_xml, body_xml = build_emblem_inner_svg(p, include_container=True, small_optical=False)
    indented_body = "\n".join("  " + line for line in body_xml.splitlines())

    flux_fill = "@paper@" if dark else "@ink@"
    ibri_grad = (
        f'    <linearGradient id="{p}-ibri" x1="221" y1="22" x2="294" y2="60" gradientUnits="userSpaceOnUse">\n'
        f'      <stop offset="0%" stop-color="{"@cyan@" if dark else "@violet@"}"/>\n'
        f'      <stop offset="100%" stop-color="{"@lime@" if dark else "@pink:k25@"}"/>\n'
        '    </linearGradient>'
    )
    spark_grad = (
        f'    <linearGradient id="{p}-spark" x1="{metrics["sparkX"] - 5:.1f}" y1="{metrics["sparkY"] + 5:.1f}" '
        f'x2="{metrics["sparkX"] + 5:.1f}" y2="{metrics["sparkY"] - 5:.1f}" gradientUnits="userSpaceOnUse">\n'
        f'      <stop offset="0%" stop-color="{"@orange@" if dark else "@pink@"}"/>\n'
        f'      <stop offset="55%" stop-color="{"@yellow@" if dark else "@orange@"}"/>\n'
        f'      <stop offset="100%" stop-color="{"@yellow:w80@" if dark else "@pink:k15@"}"/>\n'
        '    </linearGradient>'
    )
    rule_grad = (
        f'    <linearGradient id="{p}-rule" x1="122" y1="0" x2="352" y2="0" gradientUnits="userSpaceOnUse">\n'
        f'{gradient_stops_xml("rainbow")}\n'
        '    </linearGradient>'
    )
    sub_fill = "@paper~cyan:18@" if dark else "@ink-2~violet:25@"
    spark_path = _spark_diamond_path(float(metrics["sparkX"]), float(metrics["sparkY"]) - 0.7, 5.8, 1.65)
    rule_w = max(210.0, float(metrics["totalWidth"]))
    vb_w = max(512, int(122 + float(sub["width"]) + 24))

    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {vb_w} 116" width="{vb_w}" height="116" role="img" aria-label="Fluxibri — Local AI at the rhythm of your sun · fast, private, yours">\n'
        '  <defs>\n'
        f'{defs_xml}\n'
        f'{ibri_grad}\n'
        f'{spark_grad}\n'
        f'{rule_grad}\n'
        '  </defs>\n\n'
        '  <!-- Master v2 Solar Hummingbird Emblem (96x96 at x=8, y=10) -->\n'
        '  <g transform="translate(8, 10) scale(1.5)">\n'
        f'{indented_body}\n'
        '  </g>\n\n'
        '  <!-- CoreText Vector-Outlined Logotype ("Flux" + "ıbri" + 4-point Solar Spark tittle) -->\n'
        f'  <path d="{metrics["fluxPath"]}" fill="{flux_fill}"/>\n'
        f'  <path d="{metrics["ibriPath"]}" fill="url(#{p}-ibri)"/>\n'
        f'  <path d="{spark_path}" fill="url(#{p}-spark)"/>\n\n'
        '  <!-- Full-Spectrum Rainbow Rule & Mobile-Legible Vector-Outlined Subtitle (18.5px) -->\n'
        f'  <rect x="122" y="70" width="{rule_w:.1f}" height="3.5" rx="1.75" fill="url(#{p}-rule)"/>\n'
        f'  <path d="{sub["path"]}" fill="{sub_fill}"/>\n'
        '</svg>\n'
    )


def _build_banner_svg(all_metrics: dict) -> str:
    wm = all_metrics["bannerWordmark"]
    tag = all_metrics["bannerTagline"]
    p = "fxb"
    defs_xml, body_xml = build_emblem_inner_svg(p, include_container=True, small_optical=False)
    indented_body = "\n".join("  " + line for line in body_xml.splitlines())

    sx = float(wm["sparkX"])
    sy = float(wm["sparkY"]) - 1.4
    spark_path = _spark_diamond_path(sx, sy, 12.2, 3.4)
    rule_w = max(410.0, float(wm["totalWidth"]))

    return (
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1200 300" width="1200" height="300" role="img" aria-label="Fluxibri — Local AI at the rhythm of your sun · fast, private, yours">\n'
        '  <defs>\n'
        f'{defs_xml}\n'
        '    <clipPath id="fxb-frame">\n'
        '      <rect width="1200" height="300" rx="28"/>\n'
        '    </clipPath>\n'
        '    <!-- Full-spectrum Minimalist Studio Glossy blended colour fields (no drips) -->\n'
        '    <radialGradient id="fxb-melt-pink" cx="82%" cy="32%" r="52%">\n'
        '      <stop offset="0%" stop-color="@pink@" stop-opacity="0.86"/>\n'
        '      <stop offset="55%" stop-color="@pink@" stop-opacity="0.34"/>\n'
        '      <stop offset="100%" stop-color="@pink@" stop-opacity="0"/>\n'
        '    </radialGradient>\n'
        '    <radialGradient id="fxb-melt-orange" cx="63%" cy="8%" r="44%">\n'
        '      <stop offset="0%" stop-color="@orange@" stop-opacity="0.64"/>\n'
        '      <stop offset="60%" stop-color="@orange@" stop-opacity="0.20"/>\n'
        '      <stop offset="100%" stop-color="@orange@" stop-opacity="0"/>\n'
        '    </radialGradient>\n'
        '    <radialGradient id="fxb-melt-yellow" cx="95%" cy="10%" r="38%">\n'
        '      <stop offset="0%" stop-color="@yellow@" stop-opacity="0.62"/>\n'
        '      <stop offset="100%" stop-color="@yellow@" stop-opacity="0"/>\n'
        '    </radialGradient>\n'
        '    <radialGradient id="fxb-melt-cyan-r" cx="76%" cy="98%" r="44%">\n'
        '      <stop offset="0%" stop-color="@cyan@" stop-opacity="0.72"/>\n'
        '      <stop offset="60%" stop-color="@cyan@" stop-opacity="0.24"/>\n'
        '      <stop offset="100%" stop-color="@cyan@" stop-opacity="0"/>\n'
        '    </radialGradient>\n'
        '    <radialGradient id="fxb-melt-lime" cx="96%" cy="92%" r="36%">\n'
        '      <stop offset="0%" stop-color="@lime@" stop-opacity="0.68"/>\n'
        '      <stop offset="60%" stop-color="@lime@" stop-opacity="0.20"/>\n'
        '      <stop offset="100%" stop-color="@lime@" stop-opacity="0"/>\n'
        '    </radialGradient>\n'
        '    <radialGradient id="fxb-melt-cyan" cx="10%" cy="96%" r="56%">\n'
        '      <stop offset="0%" stop-color="@cyan@" stop-opacity="0.74"/>\n'
        '      <stop offset="58%" stop-color="@cyan@" stop-opacity="0.26"/>\n'
        '      <stop offset="100%" stop-color="@cyan@" stop-opacity="0"/>\n'
        '    </radialGradient>\n'
        '    <radialGradient id="fxb-melt-violet" cx="44%" cy="50%" r="54%">\n'
        '      <stop offset="0%" stop-color="@violet@" stop-opacity="0.68"/>\n'
        '      <stop offset="100%" stop-color="@violet@" stop-opacity="0"/>\n'
        '    </radialGradient>\n'
        '    <!-- Readability scrim keeps AA/AAA contrast behind text while edges glow -->\n'
        '    <linearGradient id="fxb-scrim" x1="0%" y1="0%" x2="100%" y2="0%">\n'
        '      <stop offset="0%" stop-color="@ink@" stop-opacity="0.52"/>\n'
        '      <stop offset="48%" stop-color="@ink@" stop-opacity="0.46"/>\n'
        '      <stop offset="78%" stop-color="@ink@" stop-opacity="0.26"/>\n'
        '      <stop offset="100%" stop-color="@ink@" stop-opacity="0.04"/>\n'
        '    </linearGradient>\n'
        '    <!-- Glossy specular highlight (smooth glass arc, no drips) -->\n'
        '    <linearGradient id="fxb-gloss" x1="0%" y1="0%" x2="0%" y2="100%">\n'
        '      <stop offset="0%" stop-color="@paper@" stop-opacity="0.22"/>\n'
        '      <stop offset="45%" stop-color="@paper@" stop-opacity="0.05"/>\n'
        '      <stop offset="100%" stop-color="@paper@" stop-opacity="0"/>\n'
        '    </linearGradient>\n'
        '    <radialGradient id="fxb-emblem-halo" cx="146" cy="150" r="126" gradientUnits="userSpaceOnUse">\n'
        '      <stop offset="0%" stop-color="@cyan@" stop-opacity="0.40"/>\n'
        '      <stop offset="55%" stop-color="@pink@" stop-opacity="0.18"/>\n'
        '      <stop offset="100%" stop-color="@ink@" stop-opacity="0"/>\n'
        '    </radialGradient>\n'
        '    <linearGradient id="fxb-rainbow" x1="0%" y1="0%" x2="100%" y2="0%">\n'
        f'{gradient_stops_xml("rainbow")}\n'
        '    </linearGradient>\n'
        '    <linearGradient id="fxb-ibri" x1="499" y1="68" x2="655" y2="148" gradientUnits="userSpaceOnUse">\n'
        '      <stop offset="0%" stop-color="@cyan@"/>\n'
        '      <stop offset="52%" stop-color="@lime@"/>\n'
        '      <stop offset="100%" stop-color="@yellow@"/>\n'
        '    </linearGradient>\n'
        f'    <linearGradient id="fxb-spark" x1="{sx - 12:.1f}" y1="{sy + 12:.1f}" x2="{sx + 12:.1f}" y2="{sy - 12:.1f}" gradientUnits="userSpaceOnUse">\n'
        '      <stop offset="0%" stop-color="@pink@"/>\n'
        '      <stop offset="45%" stop-color="@orange@"/>\n'
        '      <stop offset="82%" stop-color="@yellow@"/>\n'
        '      <stop offset="100%" stop-color="@paper@"/>\n'
        '    </linearGradient>\n'
        f'    <radialGradient id="fxb-spark-glow" cx="{sx:.1f}" cy="{sy:.1f}" r="22" gradientUnits="userSpaceOnUse">\n'
        '      <stop offset="0%" stop-color="@yellow@" stop-opacity="0.52"/>\n'
        '      <stop offset="100%" stop-color="@yellow@" stop-opacity="0"/>\n'
        '    </radialGradient>\n'
        '  </defs>\n\n'
        '  <g clip-path="url(#fxb-frame)">\n'
        '    <rect width="1200" height="300" fill="@ink-2@"/>\n'
        '    <rect width="1200" height="300" fill="url(#fxb-melt-violet)"/>\n'
        '    <rect width="1200" height="300" fill="url(#fxb-melt-cyan)"/>\n'
        '    <rect width="1200" height="300" fill="url(#fxb-melt-orange)"/>\n'
        '    <rect width="1200" height="300" fill="url(#fxb-melt-pink)"/>\n'
        '    <rect width="1200" height="300" fill="url(#fxb-melt-yellow)"/>\n'
        '    <rect width="1200" height="300" fill="url(#fxb-melt-cyan-r)"/>\n'
        '    <rect width="1200" height="300" fill="url(#fxb-melt-lime)"/>\n'
        '    <rect width="1200" height="300" fill="url(#fxb-scrim)"/>\n'
        '    <ellipse cx="600" cy="14" rx="760" ry="138" fill="url(#fxb-gloss)"/>\n'
        '    <circle cx="1085" cy="150" r="102" fill="none" stroke="@paper@" stroke-opacity="0.18" stroke-width="1.5"/>\n'
        '    <circle cx="1085" cy="150" r="168" fill="none" stroke="@yellow@" stroke-opacity="0.15" stroke-width="1.5"/>\n'
        '    <circle cx="1085" cy="150" r="236" fill="none" stroke="@cyan@" stroke-opacity="0.11" stroke-width="1.5"/>\n'
        '    <rect x="0" y="0" width="1200" height="6" fill="url(#fxb-rainbow)"/>\n'
        '  </g>\n'
        '  <rect x="1.25" y="1.25" width="1197.5" height="297.5" rx="26.75" fill="none" stroke="url(#fxb-rainbow)" stroke-opacity="0.88" stroke-width="2.5"/>\n\n'
        '  <!-- Master v2 Solar Hummingbird Emblem (200x200 at x=46, y=50) -->\n'
        '  <circle cx="146" cy="150" r="126" fill="url(#fxb-emblem-halo)"/>\n'
        '  <g transform="translate(46, 50) scale(3.125)">\n'
        f'{indented_body}\n'
        '  </g>\n\n'
        '  <!-- CoreText Vector-Outlined Wordmark ("Flux" + "ıbri" + Solar Spark tittle) -->\n'
        f'  <path d="{wm["fluxPath"]}" fill="@ink@" fill-opacity="0.38" transform="translate(0, 3)"/>\n'
        f'  <path d="{wm["ibriPath"]}" fill="@ink@" fill-opacity="0.38" transform="translate(0, 3)"/>\n'
        f'  <path d="{wm["fluxPath"]}" fill="@paper@"/>\n'
        f'  <path d="{wm["ibriPath"]}" fill="url(#fxb-ibri)"/>\n'
        f'  <circle cx="{sx:.1f}" cy="{sy:.1f}" r="22" fill="url(#fxb-spark-glow)"/>\n'
        f'  <path d="{spark_path}" fill="url(#fxb-spark)"/>\n\n'
        '  <!-- Full-Spectrum Rainbow Accent Bar & CoreText Vector-Outlined 35px Tagline -->\n'
        f'  <rect x="286" y="168" width="{rule_w:.1f}" height="5.5" rx="2.75" fill="url(#fxb-rainbow)"/>\n'
        f'  <path d="{tag["path"]}" fill="@ink@" fill-opacity="0.45" transform="translate(0, 2)"/>\n'
        f'  <path d="{tag["path"]}" fill="@paper@"/>\n'
        '</svg>\n'
    )


def build_emblem_svg(*args, **kwargs) -> str:
    return paint(_build_emblem_svg(*args, **kwargs))


def build_wordmark_svg(*args, **kwargs) -> str:
    return paint(_build_wordmark_svg(*args, **kwargs))


def build_banner_svg(*args, **kwargs) -> str:
    return paint(_build_banner_svg(*args, **kwargs))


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
    brand_dir = REPO / "docs" / "assets" / "brand"
    brand_dir.mkdir(parents=True, exist_ok=True)

    icns_path = assets_dir / "AppIcon.icns"
    logo_svg_path = REPO / "docs" / "assets" / "logo.svg"
    mark_svg_path = brand_dir / "fluxibri-mark.svg"
    banner_svg_path = brand_dir / "fluxibri-banner.svg"
    favicon_svg_path = REPO / "docs" / "assets" / "favicon.svg"
    favicon_png_path = REPO / "docs" / "assets" / "favicon.png"
    wordmark_light_path = brand_dir / "fluxibri-wordmark-light.svg"
    wordmark_dark_path = brand_dir / "fluxibri-wordmark-dark.svg"
    social_path = REPO / "docs" / "assets" / "social-card.png"

    with tempfile.TemporaryDirectory(prefix="fluxibri-brand-") as tmp:
        tmp_dir = Path(tmp)
        swift_src = tmp_dir / "render.swift"
        binary = tmp_dir / "render"
        iconset = tmp_dir / "AppIcon.iconset"
        wm_json = tmp_dir / "wordmark.json"
        iconset.mkdir()
        swift_src.write_text(paint(SWIFT_RENDERER), encoding="utf-8")
        subprocess.run(
            [
                "swiftc",
                "-O",
                str(swift_src),
                "-o",
                str(binary),
                "-framework",
                "AppKit",
                "-framework",
                "CoreGraphics",
                "-framework",
                "CoreText",
            ],
            check=True,
        )
        subprocess.run(
            [str(binary), str(iconset), str(favicon_png_path), str(social_path), str(wm_json)],
            check=True,
        )
        subprocess.run(["iconutil", "-c", "icns", str(iconset), "-o", str(icns_path)], check=True)
        wm_metrics = json.loads(wm_json.read_text(encoding="utf-8"))

    logo_svg_path.write_text(
        build_emblem_svg(
            "fx",
            include_container=True,
            small_optical=False,
            label="Fluxibri solar hummingbird mark",
        ),
        encoding="utf-8",
    )
    mark_svg_path.write_text(
        build_emblem_svg(
            "fxm",
            include_container=False,
            small_optical=False,
            label="Fluxibri standalone solar hummingbird mark",
        ),
        encoding="utf-8",
    )
    favicon_svg_path.write_text(
        build_emblem_svg(
            "fv",
            include_container=True,
            small_optical=True,
            label="Fluxibri favicon",
        ),
        encoding="utf-8",
    )
    wordmark_light_path.write_text(build_wordmark_svg(wm_metrics, dark=False), encoding="utf-8")
    wordmark_dark_path.write_text(build_wordmark_svg(wm_metrics, dark=True), encoding="utf-8")
    banner_svg_path.write_text(build_banner_svg(wm_metrics), encoding="utf-8")

    quantize_png_256(social_path)
    for out_file in (
        logo_svg_path,
        mark_svg_path,
        banner_svg_path,
        favicon_svg_path,
        favicon_png_path,
        wordmark_light_path,
        wordmark_dark_path,
        social_path,
        icns_path,
    ):
        print(f"generated: {out_file.relative_to(REPO)} ({out_file.stat().st_size} bytes)")
    return 0


if __name__ == "__main__":
    sys.exit(main())

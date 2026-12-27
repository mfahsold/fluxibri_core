#!/usr/bin/env python3
"""Deterministic generator for the four blog PNGs (Minimalist Studio Glossy look).

Reads colours and gradients from design/tokens.json. Requires Pillow and macOS
system fonts (Helvetica Neue + Menlo; falls back to Helvetica if needed).

Regenerate from repo root:
    python3 scripts/generate_blog_assets.py
"""
import json
import math
import os
from PIL import Image, ImageDraw, ImageFilter, ImageFont

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT_DIR = os.path.join(ROOT, "docs", "assets", "blog")
TOK = json.load(open(os.path.join(ROOT, "design", "tokens.json"), encoding="utf-8"))
C = {k: tuple(int(v[i:i + 2], 16) for i in (1, 3, 5)) for k, v in TOK["colors"].items()}
GRADS = {
    k: [C[s] for s in spec["stops"]]
    for k, spec in TOK.get("gradients", {}).items()
}

W, H, S = 1600, 900, 2
CARD_R = TOK.get("radius", {}).get("card", 20)
MAX_BYTES = 345 * 1024  # strict < 350 KB budget


def mix(a, b, t):
    return tuple(round(a[i] * (1.0 - t) + b[i] * t) for i in range(3))


SOFT_VIOLET = mix(C["violet"], C["paper"], 0.48)
MUTED = mix(C["paper"], C["ink-2"], 0.22)
WARM_YELLOW = mix(C["orange"], C["yellow"], 0.55)
CORAL_GLOW = mix(C["pink"], C["orange"], 0.45)
MINT_GLOW = mix(C["cyan"], C["lime"], 0.42)

RAINBOW = GRADS.get("rainbow", [C["pink"], C["orange"], C["yellow"], C["lime"], C["cyan"], C["violet"], C["pink"]])
MELT = GRADS.get("melt", [C["pink"], C["violet"], C["cyan"], C["lime"]])
WARM = GRADS.get("melt-warm", [C["yellow"], C["orange"], C["pink"]])
COOL = GRADS.get("melt-cool", [C["cyan"], C["violet"], C["pink"]])
MINT = GRADS.get("melt-mint", [C["lime"], C["cyan"]])

FONTS = {
    "sans": ("/System/Library/Fonts/HelveticaNeue.ttc", 0),
    "med": ("/System/Library/Fonts/HelveticaNeue.ttc", 10),
    "bold": ("/System/Library/Fonts/HelveticaNeue.ttc", 1),
    "cbold": ("/System/Library/Fonts/HelveticaNeue.ttc", 4),
    "mono": ("/System/Library/Fonts/Menlo.ttc", 0),
    "monob": ("/System/Library/Fonts/Menlo.ttc", 1),
}
_fc = {}


def font(kind, size):
    key = (kind, size)
    if key not in _fc:
        p, i = FONTS[kind]
        if not os.path.exists(p):
            p = "/System/Library/Fonts/Helvetica.ttc"
            i = 1 if "bold" in kind else 0
        _fc[key] = ImageFont.truetype(p, int(round(size * S)), index=i)
    return _fc[key]


def grad_img(w, h, stops, angle=120):
    """Linear gradient image (w,h) in pixels; stops are RGB tuples."""
    a = math.radians(angle)
    dx, dy = math.sin(a), -math.cos(a)
    L = abs(w * dx) + abs(h * dy) or 1.0
    img = Image.new("RGB", (w, h))
    px = img.load()
    n = len(stops) - 1
    for y in range(h):
        for x in range(w):
            t = ((x - w / 2.0) * dx + (y - h / 2.0) * dy) / L + 0.5
            t = min(max(t, 0.0), 1.0) * n
            i = min(int(t), n - 1)
            px[x, y] = mix(stops[i], stops[i + 1], t - i)
    return img


class Canvas:
    def __init__(self, blobs, top_bar=True):
        base = grad_img(W * S // 8, H * S // 8, [C["ink"], C["ink-2"], C["ink"]], 145)
        self.img = base.resize((W * S, H * S), Image.BILINEAR).convert("RGBA")
        # Rich rainbow corner & ambient melted-light glow fields (no drips)
        layer = Image.new("RGBA", (W * S, H * S), (0, 0, 0, 0))
        d = ImageDraw.Draw(layer)
        for cx, cy, rx, ry, col, al in blobs:
            d.ellipse(
                [(cx - rx) * S, (cy - ry) * S, (cx + rx) * S, (cy + ry) * S],
                fill=col + (al,),
            )
        layer = layer.filter(ImageFilter.GaussianBlur(140 * S // 2))
        self.img = Image.alpha_composite(self.img, layer)
        if top_bar:
            bar = grad_img(W // 2, 6, RAINBOW, 90).resize((W * S, 6 * S), Image.BILINEAR)
            self.img.paste(bar.convert("RGBA"), (0, 0))
        self.d = ImageDraw.Draw(self.img, "RGBA")

    def refresh(self):
        self.d = ImageDraw.Draw(self.img, "RGBA")

    def box(self, b):
        return [round(v * S) for v in b]

    def rrect(self, b, r=16, fill=None, outline=None, width=1):
        x0, y0, x1, y1 = self.box(b)
        w, h = max(x1 - x0, 1), max(y1 - y0, 1)
        layer = Image.new("RGBA", (w + 2, h + 2), (0, 0, 0, 0))
        ImageDraw.Draw(layer).rounded_rectangle(
            [0, 0, w, h], round(r * S), fill=fill, outline=outline, width=round(width * S)
        )
        self.img.alpha_composite(layer, (x0, y0))
        self.refresh()

    def glow(self, b, r, col, blur=16, al=125):
        layer = Image.new("RGBA", self.img.size, (0, 0, 0, 0))
        ImageDraw.Draw(layer).rounded_rectangle(
            self.box(b), round(r * S), outline=col + (al,), width=round(3.5 * S)
        )
        layer = layer.filter(ImageFilter.GaussianBlur(blur * S / 2))
        self.img = Image.alpha_composite(self.img, layer)
        self.refresh()

    def card(self, b, col, r=CARD_R, fill_al=214, glow=True, tint=0.06):
        if glow:
            self.glow(b, r, col)
        bg = mix(C["ink"], col, tint)
        self.rrect(b, r, fill=bg + (fill_al,), outline=col + (242,), width=2)
        # Subtle glossy inner top specular highlight strictly on the straight edge
        hx0, hy0, hx1 = b[0] + r + 2, b[1] + 3, b[2] - r - 2
        if hx1 > hx0:
            self.d.line(self.box([hx0, hy0, hx1, hy0]), fill=C["paper"] + (44,), width=S)

    def text(self, xy, s, kind="med", size=16, fill=None, anchor="ls", track=0, stroke=0):
        fill = fill or C["paper"]
        f = font(kind, size)
        x, y = xy[0] * S, xy[1] * S
        if track:
            total = sum(f.getlength(ch) + track * S for ch in s) - track * S
            if anchor[0] == "r":
                x -= total
            elif anchor[0] == "m":
                x -= total / 2.0
            for ch in s:
                self.d.text((x, y), ch, font=f, fill=fill, anchor="l" + anchor[1])
                x += f.getlength(ch) + track * S
        else:
            kw = {}
            if stroke:
                kw = {"stroke_width": round(stroke * S), "stroke_fill": C["ink"] + (255,)}
            self.d.text((x, y), s, font=f, fill=fill, anchor=anchor, **kw)

    def width(self, s, kind, size, track=0):
        f = font(kind, size)
        if track and s:
            return (sum(f.getlength(ch) + track * S for ch in s) - track * S) / S
        return f.getlength(s) / S

    def gtext(self, xy, s, kind, size, stops, angle=90):
        f = font(kind, size)
        l, t, r, b = f.getbbox(s, anchor="ls")
        w, h = r - l + 8, b - t + 8
        mask = Image.new("L", (w, h), 0)
        ImageDraw.Draw(mask).text((-l + 4, -t + 4), s, font=f, fill=255, anchor="ls")
        g = grad_img(max(w // 4, 2), max(h // 4, 2), stops, angle).resize((w, h), Image.BILINEAR)
        self.img.paste(g.convert("RGBA"), (round(xy[0] * S + l - 4), round(xy[1] * S + t - 4)), mask)
        self.refresh()

    def pill(self, b, label, col, kind="monob", size=13, fill=None, text_col=None, width=1.5):
        self.rrect(b, (b[3] - b[1]) / 2.0, fill=fill or col + (42,), outline=col + (242,), width=width)
        self.text(((b[0] + b[2]) / 2.0, (b[1] + b[3]) / 2.0 + 0.5), label, kind, size, text_col or col, "mm")

    def bar(self, b, stops):
        x0, y0, x1, y1 = [round(v * S) for v in b]
        w, h = max(x1 - x0, 2), max(y1 - y0, 2)
        g = grad_img(max(w // 3, 2), max(h // 3, 2), stops, 90).resize((w, h), Image.BILINEAR).convert("RGBA")
        m = Image.new("L", (w, h), 0)
        ImageDraw.Draw(m).rounded_rectangle([0, 0, w - 1, h - 1], h // 2, fill=255)
        self.img.paste(g, (x0, y0), m)
        self.refresh()

    def wrap_text(self, text, kind, size, max_w):
        words = text.split(" ")
        lines, cur = [], ""
        for w in words:
            cand = f"{cur} {w}".strip()
            if cur and self.width(cand, kind, size) > max_w:
                lines.append(cur)
                cur = w
            else:
                cur = cand
        if cur:
            lines.append(cur)
        return lines

    def draw_runs(self, x, y, max_w, runs, size, lh):
        """Word-wrap styled runs [(text, kind, fill), ...] within max_w."""
        tokens = []
        for txt, kind, fill in runs:
            parts = txt.split(" ")
            for idx, part in enumerate(parts):
                if part:
                    tokens.append((part, kind, fill))
                if idx < len(parts) - 1:
                    tokens.append((" ", kind, fill))
        lines, cur, cw = [], [], 0.0
        for tok, kind, fill in tokens:
            if tok == " " and not cur:
                continue
            tw = self.width(tok, kind, size)
            if tok != " " and cur and cw + tw > max_w:
                while cur and cur[-1][0] == " ":
                    cur.pop()
                lines.append(cur)
                cur, cw = [(tok, kind, fill)], tw
            else:
                cur.append((tok, kind, fill))
                cw += tw
        if cur:
            while cur and cur[-1][0] == " ":
                cur.pop()
            if cur:
                lines.append(cur)
        for i, line in enumerate(lines):
            cx = x
            for tok, kind, fill in line:
                self.text((cx, y + i * lh), tok, kind, size, fill)
                cx += self.width(tok, kind, size)
        return len(lines)

    def save(self, name):
        out = self.img.convert("RGB").resize((W, H), Image.LANCZOS)
        p = os.path.join(OUT_DIR, name)
        # Compute 256-colour adaptive palette, then apply Floyd-Steinberg
        # dithering selectively to colourful gradient/glow pixels while keeping
        # flat dark ink regions crisp and highly compressible (< 350 KB).
        pal = out.quantize(colors=256, method=Image.Quantize.MEDIANCUT, dither=Image.Dither.NONE)
        fs = out.quantize(palette=pal, dither=Image.Dither.FLOYDSTEINBERG)
        rgb_bytes = out.tobytes()
        pal_bytes = pal.tobytes()
        fs_bytes = fs.tobytes()
        for sat_thresh in (45, 75, 105, 999):
            buf = bytearray(pal_bytes)
            if sat_thresh < 999:
                for i in range(len(buf)):
                    off = i * 3
                    r, g, b = rgb_bytes[off], rgb_bytes[off + 1], rgb_bytes[off + 2]
                    hi = r if r >= g and r >= b else (g if g >= b else b)
                    lo = r if r <= g and r <= b else (g if g <= b else b)
                    if hi - lo > sat_thresh:
                        buf[i] = fs_bytes[i]
            hyb = Image.frombytes("P", out.size, bytes(buf))
            hyb.putpalette(pal.getpalette())
            hyb.save(p, optimize=True, compress_level=9)
            sz = os.path.getsize(p)
            if sz < MAX_BYTES:
                print(f"{name}: {sz // 1024} KB ({sz} B, sat>{sat_thresh})")
                break
        assert sz < 350 * 1024, f"{name} exceeded 350 KB ({sz} bytes)"


# Luminous Neon Pop-Melt rainbow glow corners (vivid magenta/violet/coral/cyan/mint;
# never muddy brown/olive; zero drips).
RAINBOW_CORNERS = [
    # Top-left electric violet + hot pink
    (80, 75, 400, 330, C["violet"], 150),
    (380, 15, 310, 210, C["pink"], 95),
    # Top-right electric hot pink + vibrant sunset-coral glow
    (1520, 75, 390, 310, C["pink"], 150),
    (1240, 20, 300, 220, CORAL_GLOW, 100),
    (1570, 270, 240, 220, C["violet"], 85),
    # Bottom-right electric cyan + mint-lime glow
    (1490, 865, 420, 320, C["cyan"], 135),
    (1140, 890, 320, 220, MINT_GLOW, 80),
    # Bottom-left electric pink + cyan + violet glow
    (95, 875, 380, 300, C["pink"], 115),
    (430, 895, 320, 210, C["cyan"], 85),
    # Soft violet ambient bridge in centre
    (800, 460, 360, 290, C["violet"], 60),
]


def draw_brand_icon(c, x, y, s):
    """Composite the Solar Hummingbird AppIcon (falling back to favicon / vector)."""
    c.glow([x, y, x + s, y + s], 18, C["pink"], blur=16, al=160)
    c.rrect([x, y, x + s, y + s], 18, fill=C["ink"] + (255,), outline=C["pink"] + (245,), width=2)
    icon_paths = [
        os.path.join(ROOT, "app", "Assets", "AppIcon.icns"),
        os.path.join(ROOT, "docs", "assets", "favicon.png"),
    ]
    icon = None
    for p in icon_paths:
        if os.path.exists(p):
            try:
                icon = Image.open(p).convert("RGBA")
                break
            except Exception:
                pass
    if icon is not None:
        pad = 3
        sz = round((s - pad * 2) * S)
        im = icon.resize((sz, sz), Image.LANCZOS)
        mask = Image.new("L", (sz, sz), 0)
        ImageDraw.Draw(mask).rounded_rectangle([0, 0, sz - 1, sz - 1], round(15 * S), fill=255)
        c.img.paste(im, (round((x + pad) * S), round((y + pad) * S)), mask)
        c.refresh()
    else:
        g = grad_img(s * S // 2, s * S // 2, MELT, 120).resize((s * S - 24, s * S - 24), Image.BILINEAR)
        m = Image.new("L", g.size, 0)
        dm = ImageDraw.Draw(m)
        w = g.size[0]
        dm.ellipse([w * 0.12, w * 0.30, w * 0.62, w * 0.80], fill=255)
        dm.polygon([(w * 0.45, w * 0.55), (w * 0.95, w * 0.12), (w * 0.70, w * 0.62)], fill=255)
        dm.polygon([(w * 0.18, w * 0.50), (w * 0.02, w * 0.90), (w * 0.40, w * 0.72)], fill=255)
        c.img.paste(g.convert("RGBA"), (round(x * S + 12), round(y * S + 12)), m)
        c.refresh()


# ---------------------------------------------------------------- 1. Vision Hero
def hero():
    c = Canvas(RAINBOW_CORNERS)
    draw_brand_icon(c, 28, 30, 88)
    c.text((134, 48), "FLUXIBRI · SOLAR-AWARE HETEROGENEOUS LOCAL AI", "monob", 15, C["yellow"], "ls", track=1.6)
    c.gtext((134, 90), "Six Native Nodes, One Energy-Governed", "bold", 39, [C["paper"], C["cyan"], C["lime"]], 90)
    c.gtext((134, 130), "Contract", "bold", 39, [C["paper"], C["pink"], C["orange"]], 90)

    # Top-right stat pills (clean 2-line, crisp 15.5pt bold, no dangling middots)
    pills = [
        ([946, 34, 1172, 100], ["6 Physical Nodes", "10 Swarm Slots"], C["yellow"]),
        ([1186, 34, 1368, 100], ["7 Lean 4", "Proof Suites"], C["cyan"]),
        ([1382, 34, 1572, 100], ["MIT License", "Zero Cloud Leak"], C["pink"]),
    ]
    for b, lines, col in pills:
        c.glow(b, 20, col, blur=10, al=85)
        c.rrect(b, 20, fill=mix(C["ink"], col, 0.07) + (218,), outline=col + (240,), width=1.8)
        cx = (b[0] + b[2]) / 2.0
        c.text((cx, b[1] + 22), lines[0], "bold", 15.5, col, "mm")
        c.text((cx, b[1] + 44), lines[1], "bold", 15.5, C["paper"], "mm")

    # Luminous curved connectors
    layer = Image.new("RGBA", c.img.size, (0, 0, 0, 0))
    ld = ImageDraw.Draw(layer)

    def curve(p0, p3, col):
        pts = []
        mx = (p0[0] + p3[0]) / 2.0
        for i in range(41):
            t = i / 40.0
            x = (1 - t) ** 3 * p0[0] + 3 * (1 - t) ** 2 * t * mx + 3 * (1 - t) * t ** 2 * mx + t ** 3 * p3[0]
            y = (1 - t) ** 3 * p0[1] + 3 * (1 - t) ** 2 * t * p0[1] + 3 * (1 - t) * t ** 2 * p3[1] + t ** 3 * p3[1]
            pts.append((x * S, y * S))
        ld.line(pts, fill=col + (230,), width=round(3.5 * S))

    curve((380, 260), (410, 290), C["yellow"])
    curve((380, 495), (410, 495), C["cyan"])
    curve((380, 725), (410, 695), C["pink"])
    curve((764, 430), (794, 265), C["yellow"])
    curve((764, 495), (794, 495), C["cyan"])
    curve((764, 560), (794, 725), C["pink"])
    c.img = Image.alpha_composite(c.img, layer.filter(ImageFilter.GaussianBlur(5 * S)))
    c.img = Image.alpha_composite(c.img, layer)
    c.refresh()

    # Left column (3 tall cards: y=156..834, each 214px high)
    left = [
        ([28, 156, 380, 370], C["yellow"], "LIVE TELEMETRY", "/ENERGY", "Solar, Battery & Tariff",
         "PV generation, household load, SoC floor & freshness checks. Stale or missing signals fail closed."),
        ([28, 388, 380, 602], C["cyan"], "OPEN INTERFACES", "LOCAL", "OpenAI · Voice · ACP · MCP",
         "macOS app, CLI/TUI, split room voice, code editors, coding swarms & native doc/diagram exports."),
        ([28, 620, 380, 834], C["pink"], "FAIL-CLOSED GUARANTEE", "HTTP 503/429", "Explicit Defer & Checkpoint",
         "No silent cloud fallback. Paused jobs save SQLite state and resume with Retry-After when surplus returns."),
    ]
    for b, col, k1, k2, title, body in left:
        c.card(b, col, r=18)
        ksize = 13.5 if (c.width(k1, "monob", 13.5, 0.8) + c.width(k2, "monob", 13.5, 0.5) + 14) <= (b[2] - b[0] - 36) else 12.2
        kt1 = 0.8 if ksize > 13 else 0.3
        kt2 = 0.5 if ksize > 13 else 0.2
        c.text((b[0] + 18, b[1] + 31), k1, "monob", ksize, col, track=kt1)
        c.text((b[2] - 18, b[1] + 31), k2, "monob", ksize, col, "rs", track=kt2)
        assert b[0] + 18 + c.width(k1, "monob", ksize, kt1) + 8 < b[2] - 18 - c.width(k2, "monob", ksize, kt2)
        c.text((b[0] + 18, b[1] + 68), title, "bold", 22.5, C["paper"])
        lines = c.wrap_text(body, "med", 16.5, b[2] - b[0] - 36)
        for i, ln in enumerate(lines):
            c.text((b[0] + 18, b[1] + 102 + i * 24), ln, "med", 16.5, MUTED)

    # Centre column: Powergate (x=410..764, y=156..834, h=678px)
    cb = [410, 156, 764, 834]
    c.card(cb, C["violet"], r=20, tint=0.09)
    c.text((430, 187), "SOLE AUTHORITY", "monob", 12.2, C["pink"], track=0.3)
    c.text((744, 187), "RUST + PYTHON PARITY", "monob", 12.2, C["cyan"], "rs", track=0.3)
    assert 430 + c.width("SOLE AUTHORITY", "monob", 12.2, 0.3) + 10 < 744 - c.width("RUST + PYTHON PARITY", "monob", 12.2, 0.3)
    c.gtext((430, 234), "Powergate", "bold", 36, [C["paper"], C["cyan"], C["lime"]], 90)
    c.text((430, 263), "http://127.0.0.1:8091", "monob", 17, C["lime"])

    feats = [
        [("Energy budget & daily Wh ledger", "med", C["paper"])],
        [("Lean 4 dynamic fleet scheduler", "med", C["paper"])],
        [("Exact worker token-counter fit", "med", C["paper"])],
        [("Non-waking ", "med", C["paper"]), ("WarmProbe", "monob", C["cyan"]), (" (< 2 ms)", "med", C["paper"])],
        [("Voice I/O yield & image exclusivity", "med", C["paper"])],
        [("Plain-language ", "med", C["paper"]), ("system_status", "monob", C["cyan"])],
    ]
    dots = [C["yellow"], C["cyan"], C["lime"], C["pink"], C["orange"], C["cyan"]]
    for i, runs in enumerate(feats):
        y = 285 + i * 65
        c.rrect([430, y, 744, y + 53], 12, fill=C["ink-2"] + (212,), outline=mix(C["ink-2"], dots[i], 0.50) + (255,), width=1.4)
        c.d.ellipse(c.box([444, y + 21, 454, y + 31]), fill=dots[i])
        cx = 466
        for txt, kind, fill in runs:
            c.text((cx, y + 33), txt, kind, 16, fill)
            cx += c.width(txt, kind, 16)

    for bx, big, l1, l2, col in [
        ([430, 688, 581, 812], "6.1 MB", "GATE PEAK", "RSS", C["lime"]),
        ([593, 688, 744, 812], "3,768 rps", "/POWER", "THROUGHPUT", C["pink"]),
    ]:
        c.rrect(bx, 15, fill=C["ink"] + (232,), outline=col + (215,), width=1.6)
        cx = (bx[0] + bx[2]) / 2.0
        c.text((cx, 728), big, "monob", 23.5 if "rps" in big else 26, col, "mm")
        c.text((cx, 765), l1, "bold", 13.5, MUTED, "mm", track=1.0)
        c.text((cx, 785), l2, "bold", 13.5, MUTED, "mm", track=1.0)

    # Right 2x3 Node Grid (each 382 x 214px; pluggable capability roles, no hardcoded model names)
    nodes = [
        ([794, 156, 1176, 370], C["yellow"], "fluxibri-server", "~6W idle · 265W cap", True,
         "Ryzen 7 7800X3D · RX 7900 XT 20 GiB · ROCm 7.2.4",
         [("High-throughput ", "med", MUTED), ("burst text & swarm lane", "bold", C["paper"]),
          (" — ", "med", MUTED), ("pluggable GGUF", "bold", C["paper"]),
          (" across two 16K KV slots on native gfx1100.", "med", MUTED)],
         ":8088 · max_inflight=2", "ROCm llama-server"),
        ([1190, 156, 1572, 370], C["pink"], "Mac Workstation", "~35W burst", False,
         "Apple M2 Pro · 16 GiB Unified Memory",
         [("Multimodal ", "med", MUTED), ("text+vision, media, 3D & 4K cutouts", "bold", C["paper"]),
          (" — ", "med", MUTED), ("pluggable MLX & Metal", "bold", C["paper"]),
          (" local models.", "med", MUTED)],
         ":8090/:8094/:8095/:8096", "MLX · Metal · ANE"),
        ([794, 388, 1176, 602], C["cyan"], "ThinkPad T14s Gen 6", "15–35W", False,
         "Snapdragon X Elite · Hexagon HTP v73 + Oryon",
         [("Multi-HTP ", "med", MUTED), ("NPU & CPU MoE lanes", "bold", C["paper"]),
          (" — ", "med", MUTED), ("pluggable local models", "bold", C["paper"]),
          (" with automatic idle sibling handoff.", "med", MUTED)],
         ":8087/:8098/:8089/:8096", "Hexagon NPU + ARM64"),
        ([1190, 388, 1572, 602], C["lime"], "Jetson Orin Nano Super", "~20W budget", False,
         "NVIDIA CUDA · 8 GiB Unified Memory",
         [("Compact 20 W ", "med", MUTED), ("interactive CUDA lane", "bold", C["paper"]),
          (" — ", "med", MUTED), ("pluggable GGUF", "bold", C["paper"]),
          (" for voice brain & tool calling across two 16K slots.", "med", MUTED)],
         ":8080 · max_inflight=2", "CUDA llama-server"),
        ([794, 620, 1176, 834], C["violet"], "Raspberry Pi 5 · Edge I/O", "~5–20W", False,
         "AX8850 PCIe NPU + Room Audio Pipeline",
         [("5 W ", "bold", C["paper"]), ("AX8850 vision", "bold", C["paper"]),
          (" (528 KiB idle Rust), ", "med", MUTED), ("room ASR & TTS", "bold", C["paper"]),
          (" — pluggable edge vision & speech pipeline.", "med", MUTED)],
         ":8082/:8085/:8086/:8186", "AXCL Rust + Audio"),
        ([1190, 620, 1572, 834], C["orange"], "Raspberry Pi 5 · Worker", "~27W burst", False,
         "16 GiB Cortex-A76 · Dedicated ARM64 Node",
         [("Dedicated ", "med", MUTED), ("edge CPU MoE & swarm lane", "bold", C["paper"]),
          (" — ", "med", MUTED), ("pluggable local models", "bold", C["paper"]),
          (" isolated from room voice I/O.", "med", MUTED)],
         ":8191 · max_inflight=1", "Tarkh v2.4.1 CPU"),
    ]
    for b, col, name, badge, is_new, sub, runs, port, rt in nodes:
        c.card(b, col, r=18)
        bsize = 12.0 if len(badge) > 14 else 12.5
        bw = c.width(badge, "monob", bsize) + 18
        pill_left = b[2] - 16 - bw
        title_max = pill_left - (b[0] + 18) - (56 if is_new else 8)
        tsize = 20.5
        while tsize > 16.5 and c.width(name, "bold", tsize) > title_max:
            tsize -= 0.5
        c.text((b[0] + 18, b[1] + 35), name, "bold", tsize, C["paper"])
        if is_new:
            nx = b[0] + 18 + c.width(name, "bold", tsize) + 7
            c.pill([nx, b[1] + 16, nx + 42, b[1] + 38], "NEW", C["yellow"], "monob", 11, C["yellow"] + (55,))
            assert nx + 42 + 6 <= pill_left
        c.pill([pill_left, b[1] + 14, b[2] - 16, b[1] + 40], badge, col, "monob", bsize, col + (40,))
        sub_sz = 14.0 if c.width(sub, "bold", 14.0) <= (b[2] - b[0] - 36) else 13.2
        c.text((b[0] + 18, b[1] + 64), sub, "bold", sub_sz, mix(col, C["paper"], 0.30))
        c.draw_runs(b[0] + 18, b[1] + 92, b[2] - b[0] - 36, runs, 15.3, 21.5)
        ly = b[3] - 42
        c.d.line(c.box([b[0] + 18, ly, b[2] - 18, ly]), fill=mix(C["ink-2"], col, 0.35) + (255,), width=S)
        fsize = 13.0 if (c.width(port, "monob", 13.0) + c.width(rt, "mono", 13.0) + 14) <= (b[2] - b[0] - 36) else 12.0
        c.text((b[0] + 18, b[3] - 16), port, "monob", fsize, col)
        c.text((b[2] - 18, b[3] - 16), rt, "mono", fsize, MUTED, "rs")

    # Footer (preserves full original text cleanly at 13.8pt)
    c.d.line(c.box([28, 848, 1572, 848]), fill=mix(C["ink-2"], C["violet"], 0.55) + (255,), width=S)
    c.text((28, 878), "Standby Proxies:", "bold", 13.8, C["paper"])
    fx = 28 + c.width("Standby Proxies: ", "bold", 13.8)
    ft = "0.44–0.55 MiB static musl Rust on Linux ARM64 · 0.6–1.7 MiB macOS arm64 · Direct native runtimes (no lowest-common-denominator containers)"
    c.text((fx, 878), ft, "med", 13.8, MUTED)
    gh = "github.com/mfahsold/fluxibri_core"
    assert fx + c.width(ft, "med", 13.8) + 16 < 1572 - c.width(gh, "monob", 13.8)
    c.text((1572, 878), gh, "monob", 13.8, C["lime"], "rs")
    c.save("fluxibri-vision-hero.png")


# ---------------------------------------------------------------- 2. Solar Day
def solar():
    c = Canvas(RAINBOW_CORNERS)
    c.gtext((36, 72), "A Day in a Solar-Aware AI Household", "bold", 48, [C["paper"], C["yellow"], C["orange"], C["pink"]], 90)
    c.text((36, 110), "Powergate adapts model tiers, voice sessions, and background queues to live PV surplus and battery state.", "med", 24, MUTED)

    c.card([36, 136, 1564, 526], C["violet"], r=20, fill_al=220)
    X0, X1, Y0, Y1 = 138, 1518, 466, 198
    px = lambda t: X0 + (t - 6.0) / 16.0 * (X1 - X0)
    py = lambda w: Y0 - w / 1500.0 * (Y0 - Y1)

    for w, col, lab in [(1500, None, "1500W"), (900, C["orange"], "900W"), (300, C["cyan"], "300W"), (0, None, "0W")]:
        c.text((126, py(w) + 6), lab, "monob", 19, col or MUTED, "rs")
        c.d.line(c.box([X0, py(w), X1, py(w)]), fill=(col or C["violet"]) + (220 if col else 80,), width=round(1.5 * S))

    for t in range(6, 23, 2):
        c.d.line(c.box([px(t), Y0, px(t), Y0 + 9]), fill=MUTED + (255,), width=round(1.5 * S))
        c.text((px(t), 504), "%02d:00" % t, "monob", 19, MUTED, "ms")

    def pv(t):
        s = max(0.0, math.sin(math.pi * (t - 6.3) / 13.4)) ** 1.15
        v = 1470.0 * s - 760.0 * math.exp(-((t - 13.33) / 0.16) ** 2)
        return min(max(v, 0.0), 1480.0)

    def load(t):
        return 220.0 + 85.0 * math.exp(-((t - 8.2) / 0.7) ** 2) + 110.0 * math.exp(-((t - 19.1) / 0.8) ** 2)

    ts = [6.0 + i * 16.0 / 400.0 for i in range(401)]
    pts = [(px(t), py(pv(t))) for t in ts]

    # Gradient fill under PV curve (orange -> pink -> violet glow)
    mask = Image.new("L", c.img.size, 0)
    ImageDraw.Draw(mask).polygon(
        [(x * S, y * S) for x, y in pts] + [(X1 * S, Y0 * S), (X0 * S, Y0 * S)],
        fill=105,
    )
    fill_g = grad_img(W // 4, H // 4, [C["yellow"], C["orange"], C["pink"], C["violet"]], 180).resize(c.img.size, Image.BILINEAR).convert("RGBA")
    fill_g.putalpha(mask)
    c.img = Image.alpha_composite(c.img, fill_g)
    c.refresh()

    # Glow + crisp lines for PV & Load
    for col, curve_pts in [(C["orange"], pts), (C["cyan"], [(px(t), py(load(t))) for t in ts])]:
        gl = Image.new("RGBA", c.img.size, (0, 0, 0, 0))
        ImageDraw.Draw(gl).line([(x * S, y * S) for x, y in curve_pts], fill=col + (165,), width=round(8 * S), joint="curve")
        c.img = Image.alpha_composite(c.img, gl.filter(ImageFilter.GaussianBlur(5 * S)))
        c.refresh()
        c.d.line([(x * S, y * S) for x, y in curve_pts], fill=col + (255,), width=round(4.5 * S), joint="curve")

    c.pill([152, 152, 422, 188], "PV Generation (W)", C["orange"], "monob", 19, C["orange"] + (42,))
    c.pill([438, 152, 728, 188], "Household Load (W)", C["cyan"], "monob", 19, C["cyan"] + (38,))
    c.text((1504, py(900) - 10), "900 W (Batch)", "monob", 19.5, C["orange"], "rs")
    c.text((1504, py(300) - 10), "300 W (Voice)", "monob", 19.5, C["cyan"], "rs")

    cards = [
        (36, C["lime"], "08:00  MORNING RAMP", "Small Tier & Fast Edge", "Surplus +180 W",
         "Interactive Q&A admitted on Jetson E2B (20 W) or T14s Hexagon NPU; batch tasks wait cleanly."),
        (422, C["orange"], "12:00  SOLAR PEAK", "Full Fleet + Batch Queue", "Surplus +1,180 W",
         "Mac Gemma 4 12B vision, split Pi+Jetson Voice, MFLUX renders, and queued dossiers run at full speed."),
        (808, C["cyan"], "13:20  CLOUD TRANSIENT", "Graceful Deferral", "Surplus +390 W",
         "Batch scheduler pauses at durable checkpoint (503 Retry-After: 900s); active voice lease finishes turn."),
        (1194, C["pink"], "20:30  NIGHTFALL", "Fail-Closed Guard", "PV 0 W | Battery 84%",
         "Background queue sleeps until sunrise. Bounded interactive text allowed only if battery buffer permits."),
    ]
    for x, col, tag, title, sur, body in cards:
        b = [x, 550, x + 370, 868]
        c.card(b, col, r=18, fill_al=214)
        tw = c.width(tag, "monob", 16.5) + 26
        c.pill([x + 18, 568, x + 18 + tw, 600], tag, col, "monob", 16.5, col + (40,))
        c.text((x + 18, 644), title, "bold", 25, C["paper"])
        c.text((x + 18, 680), sur, "monob", 22, col)
        lines = c.wrap_text(body, "med", 20, 370 - 36)
        for i, ln in enumerate(lines):
            c.text((x + 18, 720 + i * 28), ln, "med", 20, MUTED)

    c.save("fluxibri-solar-day-decisions.png")


# ---------------------------------------------------------------- 3. Powergate Verdict
def verdict():
    c = Canvas(RAINBOW_CORNERS)
    c.gtext((36, 72), "Auditable Verdicts, Never Silent Fallbacks", "bold", 48, [C["paper"], C["cyan"], C["lime"]], 90)
    c.text((36, 110), "Captured live from the production Rust Powergate (:8091) during low afternoon sun (182.7 W surplus).", "med", 24, MUTED)

    G, R, O, T, V, P = C["lime"], C["pink"], WARM_YELLOW, C["cyan"], SOFT_VIOLET, C["paper"]

    def term(b, col, header, hmono_col, lines, dots=False, fsize=19.2, lh=26.5, y0=74):
        c.card(b, col, r=18, fill_al=224)
        c.rrect([b[0] + 2, b[1] + 2, b[2] - 2, b[1] + 48], 16, fill=C["ink-2"] + (255,))
        c.d.rectangle(c.box([b[0] + 3, b[1] + 30, b[2] - 3, b[1] + 48]), fill=C["ink-2"] + (255,))
        c.d.line(c.box([b[0] + 2, b[1] + 48, b[2] - 2, b[1] + 48]), fill=col + (180,), width=round(1.5 * S))
        hx = b[0] + 22
        if dots:
            for i, dc in enumerate([C["pink"], C["yellow"], C["lime"]]):
                cx = b[0] + 28 + i * 24
                c.d.ellipse(c.box([cx - 8, b[1] + 16, cx + 8, b[1] + 32]), fill=dc)
            hx = b[0] + 108
        c.text((hx, b[1] + 32), header[0], "monob", 20, hmono_col)
        if len(header) > 1:
            c.text((hx + c.width(header[0], "monob", 20), b[1] + 32), header[1], "monob", 20, header[2])
        y = b[1] + y0
        for ln in lines:
            x = b[0] + 22
            for t, k in ln:
                c.text((x, y), t, "monob", fsize, k)
                x += c.width(t, "monob", fsize)
            assert x <= b[2] - 14, f"Overflow in terminal: {ln}"
            y += lh
        assert y - lh <= b[3] - 10, f"Vertical overflow in terminal {header}"

    L = [
        [("{", P)],
        [('  "mode"', P), (": ", P), ('"on"', G), (",  ", P), ('"production_ready"', G), (": ", P), ("true", G), (",", P)],
        [('  "signals"', P), (": {", P)],
        [('    "pv_w"', P), (": ", P), ("367.6", O), (", ", P), ('"load_w"', P), (": ", P), ("77.6", O), (",", P)],
        [('    "battery_soc"', P), (": ", P), ("84.8", O), (", ", P), ('"battery_charge_w"', P), (": ", P), ("7.3", O)],
        [("  },", P)],
        [('  "decision"', P), (": {", P)],
        [('    "allowed"', G), (": ", P), ("true", G), (",", P)],
        [('    "job_class"', P), (": ", P), ('"interactive"', P), (",", P)],
        [('    "tier"', G), (": ", P), ('"small"', G), (", ", P), ('"model"', G), (": ", P), ('"gemma4-e2b"', G), (",", P)],
        [('    "max_tokens"', P), (": ", P), ("512", O), (", ", P), ('"surplus_w"', P), (": ", P), ("182.7", O), (",", P)],
        [('    "reason"', G), (": ", P), ('"surplus covers the small model"', G)],
        [("  },", P)],
        [('  "vision"', P), (": {", P)],
        [('    "allowed"', G), (": ", P), ("true", G), (", ", P), ('"min_surplus_w"', G), (": ", P), ("150.0", O), (",", P)],
        [('    "reason"', G), (": ", P), ('"surplus covers a vision turn"', G)],
        [("  },", P)],
        [('  "voice"', P), (": {", P)],
        [('    "allowed"', R), (": ", P), ("false", R), (",", P)],
        [('    "code"', R), (": ", P), ('"insufficient_surplus"', R), (",", P)],
        [('    "reason"', R), (": ", P), ('"surplus 183 W < 300 W voice"', R), (",", P)],
        [('    "retry_after_s"', R), (": ", P), ("120", O)],
        [("  }", P)],
        [("}", P)],
    ]
    term([36, 138, 804, 868], C["violet"], ["curl -s http://localhost:8091/power"], P, L, dots=True, fsize=19.2, lh=27.6, y0=78)

    R2 = [
        [("{", P)],
        [('  "affordable_above_w"', O), (": ", P), ("900.0", O), (",", P)],
        [('  "decision"', P), (": {", P)],
        [('    "allowed"', R), (": ", P), ("false", R), (",", P)],
        [('    "job_class"', P), (": ", P), ('"background"', P), (",", P)],
        [('    "tier"', R), (": ", P), ('"idle"', R), (",", P)],
        [('    "reason"', R), (": ", P), ('"background job waits', R)],
        [('              for batch surplus"', R), (",", P)],
        [('    "retry_after_s"', O), (": ", P), ("900", O), (",", P)],
        [('    "surplus_w"', P), (": ", P), ("182.7", O)],
        [("  }", P)],
        [("}", P)],
    ]
    term([828, 138, 1564, 502], C["pink"], ["GET ", "/power?class=background", O], C["pink"], R2, fsize=20.0, lh=24.8, y0=74)

    L3 = [
        [("gate.request id=r_9f31c2 allowed=true", T)],
        [("  pool=fleet model=gemma4-e2b channel=jetson", P)],
        [("  candidate_count=4 warm=true", T)],
        [("  score=0,0,0,0,0,80,1,0", V)],
        [("  surplus_w=182.7 X-Power-Tokens=512", O)],
        [("", P)],
        [("$ make verify-lean", C["lime"])],
        [("check_powergate:  590 admission + 540 routing ok", T)],
        [("check_fleet:      528 multi-node cases ok", T)],
        [("check_swarm:    3,456 cases / 70,272 steps ok", T)],
        [("check_memory:   6,655 packing cases ok", T)],
    ]
    term([828, 524, 1564, 868], C["cyan"], ["Explainable Fleet Decision Log + Proof Check"], T, L3, fsize=19.2, lh=25.0, y0=76)
    c.save("fluxibri-powergate-verdict.png")


# ---------------------------------------------------------------- 4. Fleet Benchmarks
def bench():
    c = Canvas(RAINBOW_CORNERS)
    c.text((30, 44), "MEASURED PRODUCTION BENCHMARKS · LIVE 6-NODE FLEET", "monob", 15.5, C["yellow"], track=1.8)
    c.gtext((30, 92), "From 6 W Idle GPU & 5 W NPU to 96.6 tok/s Combined Swarm", "bold", 39, [C["paper"], C["cyan"], C["lime"], C["yellow"]], 90)
    c.pill([1228, 54, 1570, 96], "2026-12-25 · Commit ada4dcb89", C["yellow"], "monob", 15.5, C["ink"] + (210,), width=1.8)
    c.d.line(c.box([30, 114, 1570, 114]), fill=mix(C["ink-2"], C["violet"], 0.6) + (255,), width=round(1.5 * S))

    # Left card: Single-Lane Decode Throughput (x=30..926, y=132..838)
    c.card([30, 132, 926, 838], C["violet"], r=20)
    c.text((54, 174), "Single-Lane Decode Throughput (tok/s)", "bold", 22, C["paper"])
    c.text((902, 173), "stream=true · warm steady state", "monob", 15.5, C["cyan"], "rs")
    c.d.line(c.box([54, 190, 902, 190]), fill=mix(C["ink-2"], C["violet"], 0.45) + (255,), width=S)

    # Put brightest studio-glossy stops (yellow / lime / cyan) on the LEFT of bars so bold
    # ink (#0c0f16) in-bar annotations keep strong contrast at mobile widths.
    BAR_MINT = [C["lime"], C["cyan"], C["violet"]]
    BAR_COOL = [C["cyan"], C["pink"], C["violet"]]
    rows = [
        ("fluxibri-server · RX 7900 XT", "Gemma 4 12B Q8_0 · ROCm 7.2.4 · 13.2/20 GiB VRAM", "45.8 tok/s", 45.8, WARM,
         "94 ms warm TTFT · 286.5 tok/s prefill · 213 W avg (6 W idle)", True),
        ("Mac M2 Pro · Metal llama-server", "SmolSwarm-9B Q4_K_XL · 16 GiB Unified", "26.3 tok/s", 26.3, BAR_MINT,
         "0.13 s TTFT", False),
        ("Mac M2 Pro · Unsloth Core MLX", "Gemma 4 12B IT 4-bit · Text + Vision", "22.9 tok/s", 22.9, BAR_MINT,
         "0.37 s TTFT · 5.85 s vision", False),
        ("Jetson Orin Nano Super · CUDA", "Qwen 3.5 4B UD-Q4_K_XL · 2×16K slots", "17.8 tok/s", 17.8, BAR_MINT,
         "0.43 s TTFT · 85.1 prefill", False),
        ("ThinkPad T14s · Oryon CPU MoE*", "Qwen4-35B-A3B AD-IQ2-v3 · SSD-Engram", "12.9 tok/s*", 12.9, BAR_COOL,
         "baseline (4.0 under CDSP)", False),
        ("ThinkPad T14s · Hexagon HTP v73*", "Qwen 3.5 4B (3-HTP, ~15 W) · 9B: 6.8 tok/s", "11.0 tok/s*", 11.0, BAR_COOL,
         "148.5 prefill", False),
        ("Raspberry Pi 5 Worker · Tarkh v2.4.1", "Qwen4-35B-A3B + DFlash2 · 16 GiB · ~27 W", "9.7 tok/s", 9.7, BAR_MINT,
         "0.26 s TTFT", False),
    ]
    bar_x0, bar_x1 = 54, 902
    bar_max = bar_x1 - bar_x0
    for idx, (name, sub, val, v, stops, inbar, is_new) in enumerate(rows):
        y = 222 + idx * 89
        c.text((54, y), name, "bold", 18.5, C["paper"])
        if is_new:
            nx = 54 + c.width(name, "bold", 18.5) + 10
            c.pill([nx, y - 16, nx + 50, y + 3], "NEW", C["yellow"], "monob", 12, C["yellow"] + (48,))
        c.text((902, y), val, "monob", 20.5, C["yellow"], "rs")
        c.text((54, y + 21), sub, "med", 15.0, mix(C["cyan"], C["paper"], 0.38))
        by0, by1 = y + 30, y + 58
        c.rrect([bar_x0, by0, bar_x1, by1], 14, fill=C["ink"] + (235,), outline=mix(C["ink-2"], C["violet"], 0.45) + (255,), width=1.4)
        bw = max(bar_max * (v / 45.8), 36)
        c.bar([bar_x0 + 1, by0 + 1, bar_x0 + bw - 1, by1 - 1], stops)
        tw = c.width(inbar, "monob", 14.5)
        if bw >= tw + 44:
            c.text((bar_x0 + 14, (by0 + by1) / 2.0 + 0.5), inbar, "monob", 14.5, C["ink"], "lm")
        else:
            c.text((bar_x0 + bw + 14, (by0 + by1) / 2.0 + 0.5), inbar, "monob", 14.5, C["paper"], "lm")

    # Right-top card: Parallel Swarm Wave (x=946..1570, y=132..520)
    c.card([946, 132, 1570, 520], C["cyan"], r=20)
    c.text((970, 174), 'Parallel Swarm Wave (model: "swarm")', "bold", 19.5, C["paper"])
    c.text((1546, 173), "5 simultaneous prompts", "monob", 13.5, C["cyan"], "rs")
    assert 970 + c.width('Parallel Swarm Wave (model: "swarm")', "bold", 19.5) + 10 < 1546 - c.width("5 simultaneous prompts", "monob", 13.5)
    for x, big, small, col in [
        (970, "5 / 5", "UNIQUE HOSTS", C["cyan"]),
        (1165, "96.6", "SUM TOK/S", C["lime"]),
        (1360, "0", "ERRORS", C["pink"]),
    ]:
        c.rrect([x, 194, x + 186, 274], 14, fill=C["ink"] + (235,), outline=col + (195,), width=1.6)
        c.text((x + 93, 226), big, "monob", 29, col, "mm")
        c.text((x + 93, 255), small, "bold", 13.5, MUTED, "mm", track=1.0)

    wave = [
        ("rocm", 45.8, "0.20s", WARM),
        ("text (MLX)", 19.4, "13.3s†", BAR_MINT),
        ("jetson", 17.6, "0.51s", BAR_MINT),
        ("pi-worker", 9.7, "1.00s", BAR_MINT),
        ("t14s-cpu", 4.0, "8.98s†", BAR_COOL),
    ]
    for i, (n, v, t, st) in enumerate(wave):
        y = 290 + i * 43
        c.rrect([970, y, 1546, y + 36], 10, fill=C["ink"] + (228,), outline=mix(C["ink-2"], C["violet"], 0.42) + (255,), width=1.2)
        c.text((984, y + 19), n, "monob", 15.5, C["paper"], "lm")
        tx0, tx1 = 1126, 1346
        c.rrect([tx0, y + 10, tx1, y + 26], 8, fill=C["ink-2"] + (255,))
        c.bar([tx0, y + 10, tx0 + max((tx1 - tx0) * (v / 45.8), 16), y + 26], st)
        c.text((1462, y + 19), "%.1f tok/s" % v, "monob", 15.5, C["yellow"], "rm")
        c.text((1536, y + 19), t, "mono", 14.5, MUTED, "rm")

    # Right-bottom card: Rust Control Plane & Edge Specialists (x=946..1570, y=536..838)
    c.card([946, 536, 1570, 838], C["pink"], r=20)
    c.text((970, 576), "Rust Control Plane & Edge Specialists", "bold", 19.5, C["paper"])
    c.text((1546, 575), "zero-cloud overhead", "monob", 13.5, C["lime"], "rs")
    assert 970 + c.width("Rust Control Plane & Edge Specialists", "bold", 19.5) + 10 < 1546 - c.width("zero-cloud overhead", "monob", 13.5)
    specs = [
        ([970, 596, 1251, 706], "POWERGATE (:8091)", "6.1 MB RSS", ["vs 26.1 MB Python", "3,768 rps /power"], C["cyan"]),
        ([1265, 596, 1546, 706], "STANDBY PROXY (MUSL)", "0.44–0.55 MiB", ["0.6–1.7 MiB macOS", "1.4 ms WarmProbe"], C["lime"]),
        ([970, 718, 1251, 822], "PI 5 AX8850 VISION", "0.75 s · 5 W", ["528 KiB idle Rust RSS", "zero GPU wake"], C["pink"]),
        ([1265, 718, 1546, 822], "ROOM VOICE & PRINT", "0.52 s TTS", ["sanoTTS · PxlTshirt", "2K cutout 0.44 s"], C["yellow"]),
    ]
    for b, k, big, sm_lines, col in specs:
        c.rrect(b, 14, fill=C["ink"] + (235,), outline=col + (195,), width=1.6)
        c.text((b[0] + 14, b[1] + 24), k, "monob", 13.5, col, track=0.8)
        c.text((b[0] + 14, b[1] + 56), big, "monob", 25, C["paper"])
        c.text((b[0] + 14, b[1] + 78), sm_lines[0], "med", 14.0, MUTED)
        c.text((b[0] + 14, b[1] + 95), sm_lines[1], "med", 14.0, MUTED)

    # Footer
    c.text((30, 874), "* Prior clean-RAM baseline documented in ", "med", 13.8, MUTED)
    x = 30 + c.width("* Prior clean-RAM baseline documented in ", "med", 13.8)
    c.text((x, 874), "docs/models.md", "monob", 13.6, C["cyan"])
    x += c.width("docs/models.md", "monob", 13.6)
    ft2 = " (T14s Hexagon NPU held by CDSP DMA until root remoteproc reset). † Cold wake / mmap load."
    c.text((x, 874), ft2, "med", 13.8, MUTED)
    gh = "github.com/mfahsold/fluxibri_core"
    assert x + c.width(ft2, "med", 13.8) + 16 < 1570 - c.width(gh, "monob", 13.8)
    c.text((1570, 874), gh, "monob", 13.8, C["lime"], "rs")
    c.save("fluxibri-fleet-benchmarks.png")


if __name__ == "__main__":
    import sys

    targets = {"hero": hero, "solar": solar, "verdict": verdict, "bench": bench}
    selected = sys.argv[1:] or list(targets.keys())
    for key in selected:
        if key not in targets:
            raise SystemExit(f"Unknown target {key!r}; choose from {', '.join(targets)}")
        targets[key]()

#!/usr/bin/env python3
"""Deterministic generator for the four blog PNGs (Neon Pop-Melt look).

Reads colours from design/tokens.json. Needs Pillow and macOS system fonts.
Regenerate:  python3 docs/assets/blog/generate.py
"""
import json
import math
import os
from PIL import Image, ImageDraw, ImageFilter, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
TOK = json.load(open(os.path.join(HERE, "..", "..", "..", "design", "tokens.json")))
C = {k: tuple(int(v[i:i + 2], 16) for i in (1, 3, 5)) for k, v in TOK["colors"].items()}
W, H, S = 1600, 900, 2


def mix(a, b, t):
    return tuple(round(a[i] * (1 - t) + b[i] * t) for i in range(3))


SOFT_VIOLET = mix(C["violet"], C["paper"], 0.42)
MUTED = mix(C["paper"], C["ink-2"], 0.35)
DIM = mix(C["paper"], C["ink-2"], 0.55)

FONTS = {
    "sans": ("/System/Library/Fonts/Helvetica.ttc", 0),
    "bold": ("/System/Library/Fonts/Helvetica.ttc", 1),
    "mono": ("/System/Library/Fonts/Menlo.ttc", 0),
    "monob": ("/System/Library/Fonts/Menlo.ttc", 1),
}
_fc = {}


def font(kind, size):
    key = (kind, size)
    if key not in _fc:
        p, i = FONTS[kind]
        _fc[key] = ImageFont.truetype(p, int(round(size * S)), index=i)
    return _fc[key]


def grad_img(w, h, stops, angle=120):
    """Linear gradient image (w,h) in canvas px; stops are RGB tuples."""
    a = math.radians(angle)
    dx, dy = math.sin(a), -math.cos(a)
    L = abs(w * dx) + abs(h * dy)
    img = Image.new("RGB", (w, h))
    px = img.load()
    n = len(stops) - 1
    for y in range(h):
        for x in range(w):
            t = ((x - w / 2) * dx + (y - h / 2) * dy) / L + 0.5
            t = min(max(t, 0), 1) * n
            i = min(int(t), n - 1)
            px[x, y] = mix(stops[i], stops[i + 1], t - i)
    return img


class Canvas:
    def __init__(self, blobs):
        base = grad_img(W * S // 8, H * S // 8, [C["ink"], C["ink-2"], C["ink"]], 160)
        self.img = base.resize((W * S, H * S), Image.BILINEAR).convert("RGBA")
        layer = Image.new("RGBA", (W * S, H * S), (0, 0, 0, 0))
        d = ImageDraw.Draw(layer)
        for cx, cy, r, col, al in blobs:
            d.ellipse([(cx - r) * S, (cy - r) * S, (cx + r) * S, (cy + r) * S], fill=col + (al,))
        layer = layer.filter(ImageFilter.GaussianBlur(110 * S // 2))
        self.img = Image.alpha_composite(self.img, layer)
        self.d = ImageDraw.Draw(self.img, "RGBA")

    def refresh(self):
        self.d = ImageDraw.Draw(self.img, "RGBA")

    def box(self, b):
        return [round(v * S) for v in b]

    def rrect(self, b, r=16, fill=None, outline=None, width=1):
        x0, y0, x1, y1 = self.box(b)
        layer = Image.new("RGBA", (x1 - x0 + 2, y1 - y0 + 2), (0, 0, 0, 0))
        ImageDraw.Draw(layer).rounded_rectangle([0, 0, x1 - x0, y1 - y0], r * S, fill=fill, outline=outline, width=width * S)
        self.img.alpha_composite(layer, (x0, y0))
        self.refresh()

    def glow(self, b, r, col, blur=14, al=120):
        layer = Image.new("RGBA", self.img.size, (0, 0, 0, 0))
        ImageDraw.Draw(layer).rounded_rectangle(self.box(b), r * S, outline=col + (al,), width=3 * S)
        layer = layer.filter(ImageFilter.GaussianBlur(blur * S / 2))
        self.img = Image.alpha_composite(self.img, layer)
        self.refresh()

    def card(self, b, col, r=18, fill_al=205, glow=True):
        if glow:
            self.glow(b, r, col)
        self.rrect(b, r, fill=C["ink"] + (fill_al,), outline=col + (235,), width=2)

    def text(self, xy, s, kind="sans", size=14, fill=None, anchor="ls", track=0, stroke=0):
        fill = fill or C["paper"]
        f = font(kind, size)
        x, y = xy[0] * S, xy[1] * S
        if track:
            total = sum(f.getlength(ch) + track * S for ch in s) - track * S
            if anchor[0] == "r":
                x -= total
            elif anchor[0] == "m":
                x -= total / 2
            for ch in s:
                self.d.text((x, y), ch, font=f, fill=fill, anchor="l" + anchor[1])
                x += f.getlength(ch) + track * S
        else:
            self.d.text((x, y), s, font=f, fill=fill, anchor=anchor, stroke_width=stroke * S, stroke_fill=C["ink"] + (255,))

    def width(self, s, kind, size):
        return font(kind, size).getlength(s) / S

    def gtext(self, xy, s, kind, size, stops, angle=100):
        f = font(kind, size)
        l, t, r, b = f.getbbox(s, anchor="ls")
        w, h = r - l + 8, b - t + 8
        mask = Image.new("L", (w, h), 0)
        ImageDraw.Draw(mask).text((-l + 4, -t + 4), s, font=f, fill=255, anchor="ls")
        g = grad_img(max(w // 4, 2), max(h // 4, 2), stops, angle).resize((w, h), Image.BILINEAR)
        self.img.paste(g.convert("RGBA"), (round(xy[0] * S + l - 4), round(xy[1] * S + t - 4)), mask)
        self.refresh()

    def pill(self, b, label, col, kind="monob", size=11, fill=None):
        self.rrect(b, (b[3] - b[1]) / 2, fill=fill or col + (40,), outline=col + (230,), width=1)
        self.text(((b[0] + b[2]) / 2, (b[1] + b[3]) / 2 + 0.5), label, kind, size, col, "mm")

    def bar(self, b, stops, track=None):
        self.rrect(b, (b[3] - b[1]) / 2, fill=C["ink"] + (230,), outline=mix(C["ink-2"], C["violet"], 0.35) + (255,))
        x0, y0, x1, y1 = [round(v * S) for v in b]
        w, h = x1 - x0, y1 - y0
        g = grad_img(max(w // 4, 2), max(h // 4, 2), stops, 90).resize((w, h), Image.BILINEAR).convert("RGBA")
        m = Image.new("L", (w, h), 0)
        ImageDraw.Draw(m).rounded_rectangle([0, 0, w - 1, h - 1], h // 2, fill=255)
        self.img.paste(g, (x0, y0), m)
        self.refresh()

    def save(self, name):
        out = self.img.convert("RGB").resize((W, H), Image.LANCZOS)
        p = os.path.join(HERE, name)
        out = out.quantize(colors=256, method=Image.Quantize.MEDIANCUT, dither=Image.Dither.NONE)
        out.save(p, optimize=True)
        print(name, os.path.getsize(p) // 1024, "KB")


MELT = [C["pink"], C["violet"], C["cyan"], C["lime"]]
WARM = [C["yellow"], C["orange"], C["pink"]]
COOL = [C["cyan"], C["violet"], C["pink"]]
MINT = [C["lime"], C["cyan"]]
BLOBS = [
    (80, 60, 330, C["violet"], 120), (1500, 120, 300, C["pink"], 95),
    (1450, 860, 340, C["cyan"], 85), (120, 880, 300, C["pink"], 70),
    (800, 450, 260, C["violet"], 45),
]


def logo(c, x, y, s):
    c.rrect([x, y, x + s, y + s], 16, fill=C["ink"] + (255,), outline=C["pink"] + (255,), width=2)
    g = grad_img(s * S // 2, s * S // 2, MELT, 120).resize((s * S - 24, s * S - 24), Image.BILINEAR)
    m = Image.new("L", g.size, 0)
    dm = ImageDraw.Draw(m)
    w = g.size[0]
    dm.ellipse([w * .12, w * .30, w * .62, w * .80], fill=255)
    dm.polygon([(w * .45, w * .55), (w * .95, w * .12), (w * .70, w * .62)], fill=255)
    dm.polygon([(w * .18, w * .50), (w * .02, w * .90), (w * .40, w * .72)], fill=255)
    c.img.paste(g.convert("RGBA"), (round(x * S + 12), round(y * S + 12)), m)
    c.refresh()


# ---------------------------------------------------------------- hero
def hero():
    c = Canvas(BLOBS)
    logo(c, 52, 58, 70)
    c.text((138, 55), "FLUXIBRI · SOLAR-AWARE HETEROGENEOUS LOCAL AI", "monob", 11.5, C["yellow"], "ls", track=2.4)
    c.gtext((138, 98), "Six Native Nodes, One Energy-Governed", "bold", 38, [C["paper"], mix(C["paper"], C["cyan"], .6), C["lime"]], 90)
    c.gtext((138, 139), "Contract", "bold", 38, [C["paper"], mix(C["paper"], C["pink"], .5)], 90)
    for b, t, col in [([962, 68, 1202, 118], ["6 Physical Nodes · 10 Swarm", "Slots"], C["yellow"]),
                      ([1213, 68, 1371, 118], ["7 Lean 4 Proof", "Suites"], C["cyan"]),
                      ([1383, 68, 1545, 118], ["MIT · Zero Cloud", "Leak"], C["pink"])]:
        c.rrect(b, 25, fill=C["ink"] + (170,), outline=col + (220,), width=1)
        c.text((b[0] + 14, 90), t[0], "bold", 12.5, col)
        c.text((b[0] + 14, 106), t[1], "bold", 12.5, col)

    # connectors
    layer = Image.new("RGBA", c.img.size, (0, 0, 0, 0))
    ld = ImageDraw.Draw(layer)

    def curve(p0, p3, col):
        pts = []
        for i in range(41):
            t = i / 40
            x = (1 - t) ** 3 * p0[0] + 3 * (1 - t) ** 2 * t * (p0[0] + p3[0]) / 2 + 3 * (1 - t) * t ** 2 * (p0[0] + p3[0]) / 2 + t ** 3 * p3[0]
            y = (1 - t) ** 3 * p0[1] + 3 * (1 - t) ** 2 * t * p0[1] + 3 * (1 - t) * t ** 2 * p3[1] + t ** 3 * p3[1]
            pts.append((x * S, y * S))
        ld.line(pts, fill=col + (200,), width=3 * S)
    curve((740, 520), (787, 232), C["yellow"])
    curve((740, 540), (787, 660), C["cyan"])
    curve((363, 620), (411, 540), C["pink"])
    for x0, y0, x1, y1 in [(363, 330, 411, 345)]:
        ld.line([(x0 * S, y0 * S), (x1 * S, y1 * S)], fill=C["violet"] + (200,), width=3 * S)
    c.img = Image.alpha_composite(c.img, layer.filter(ImageFilter.GaussianBlur(5 * S)))
    c.img = Image.alpha_composite(c.img, layer)
    c.refresh()

    # left column
    left = [
        ([55, 260, 363, 397], C["yellow"], "LIVE TELEMETRY", "/ENERGY", "Solar, Battery & Tariff",
         ["PV generation, household load, SoC floor &", "freshness checks. Stale or missing signals", "fail closed."]),
        ([55, 417, 363, 555], C["cyan"], "OPEN INTERFACES", "LOCAL", "OpenAI · Voice · ACP · MCP",
         ["macOS app, CLI/TUI, split room voice, code", "editors, coding swarms & native", "doc/diagram exports."]),
        ([55, 574, 363, 720], C["pink"], "FAIL-CLOSED|GUARANTEE", "HTTP 503 /|429", "Explicit Defer & Checkpoint",
         ["No silent cloud fallback. Paused jobs save", "SQLite state and resume with Retry-After", "when surplus returns."]),
    ]
    for b, col, k1, k2, title, body in left:
        c.card(b, col)
        multi = "|" in k1
        for i, t in enumerate(k1.split("|")):
            c.text((b[0] + 18, b[1] + 24 + i * 12), t, "monob", 10.5, col, track=1.6)
        for i, t in enumerate(k2.split("|")):
            c.text((b[2] - 18, b[1] + 24 + i * 12), t, "monob", 10.5, col, "rs", track=1.2)
        off = 12 if multi else 0
        c.text((b[0] + 18, b[1] + 55 + off), title, "bold", 19, C["paper"])
        for i, ln in enumerate(body):
            c.text((b[0] + 18, b[1] + 78 + off + i * 18), ln, "sans", 12.8, MUTED)

    # centre
    b = [411, 253, 739, 727]
    c.card(b, C["violet"], 20)
    c.text((435, 288), "SOLE AUTHORITY", "monob", 10.5, C["pink"], track=1.6)
    c.text((715, 288), "RUST + PYTHON PARITY", "monob", 10.5, C["pink"], "rs", track=1.2)
    c.gtext((435, 334), "Powergate", "bold", 27, [C["paper"], C["cyan"]], 90)
    c.text((435, 355), "http://127.0.0.1:8091", "monob", 12.5, C["lime"])
    feats = [("Energy budget & daily Wh ledger", None), ("Lean 4 dynamic fleet scheduler", None),
             ("Exact worker token-counter fit", None), ("Non-waking ", "WarmProbe", " (< 2 ms)"),
             ("Voice I/O yield & image exclusivity", None), ("Plain-language ", "system_status", "")]
    dots = [C["yellow"], C["cyan"], C["lime"], C["pink"], C["yellow"], C["cyan"]]
    for i, f in enumerate(feats):
        y = 371 + i * 41
        c.rrect([435, y, 715, y + 31], 10, fill=C["ink-2"] + (200,), outline=mix(C["ink-2"], C["violet"], .45) + (255,))
        c.d.ellipse([c.box([447, y + 12, 454, y + 19])[i2] for i2 in range(4)], fill=dots[i])
        x = 464
        c.text((x, y + 20), f[0], "sans", 13, C["paper"])
        if f[1]:
            x += c.width(f[0], "sans", 13)
            c.text((x, y + 20), f[1], "mono", 12.5, C["cyan"])
            x += c.width(f[1], "mono", 12.5)
            if f[2]:
                c.text((x, y + 20), f[2], "sans", 13, C["paper"])
    for bx, big, small, col in [([435, 624, 569, 703], "6.1 MB", "GATE PEAK RSS", C["lime"]),
                                ([581, 624, 715, 703], "3,768 rps", "/POWER THROUGHPUT", C["pink"])]:
        c.rrect(bx, 14, fill=C["ink"] + (230,), outline=mix(col, C["ink"], .55) + (255,), width=1)
        cx = (bx[0] + bx[2]) / 2
        c.text((cx, 652), big, "monob", 18, col, "mm")
        if "THROUGHPUT" in small:
            c.text((cx, 667), "/POWER", "sans", 10.5, MUTED, "mm", track=1.2)
            c.text((cx, 685), "THROUGHPUT", "sans", 10.5, MUTED, "mm", track=1.2)
        else:
            c.text((cx, 672), small, "sans", 10.5, MUTED, "mm", track=1.6)

    # nodes
    nodes = [
        ([787, 193, 1157, 384], C["yellow"], "fluxibri-server", "~6W idle · 265W cap", "NEW",
         "Ryzen 7 7800X3D · RX 7900 XT 20 GiB · ROCm 7.2.4",
         [("High-throughput burst node serving full ", 0), ("Gemma 4 12B", 1)],
         [("Q8_0", 1), (" with two 16K q8_0 KV slots on native gfx1100.", 0)],
         ":8088 · max_inflight=2", "ROCm llama-server", None),
        ([1175, 193, 1545, 384], C["pink"], "Mac Workstation", "~35W burst", None,
         "Apple M2 Pro · 16 GiB Unified Memory",
         [("Gemma 4 12B", 1), (" text+vision (MLX), ", 0), ("SmolSwarm-9B", 1)],
         [("(Metal), MFLUX image edits, PxlTshirt 4K cutouts &", 0)],
         ":8090 / :8094 / :8095 / :8096", "MLX · Metal · ANE", "Sand3D Blender."),
        ([787, 401, 1157, 578], C["cyan"], "ThinkPad T14s Gen 6", "15–35W", None,
         "Snapdragon X Elite · Hexagon HTP v73 + Oryon",
         [("Multi-HTP NPU lanes (", 0), ("Qwen 3.5 4B", 1), (" & ", 0), ("9B", 1), (", ", 0), ("Qwen4-", 1)],
         [("35B-A3B", 1), (" CPU MoE & Dust 9B with idle sibling handoff.", 0)],
         ":8087 / :8098 / :8089 / :8096", "Hexagon NPU + ARM64", None),
        ([1175, 401, 1545, 578], C["lime"], "Jetson Orin Nano Super", "~20W budget", None,
         "NVIDIA CUDA · 8 GiB Unified Memory",
         [("Low-watt fast interactive ", 0), ("Qwen 3.5 4B", 1), (" (UD-Q4_K_XL),", 0)],
         [("voice brain & tool calling across two 16K slots.", 0)],
         ":8080 · max_inflight=2", "CUDA llama-server", None),
        ([787, 595, 1157, 786], C["violet"], "Raspberry Pi 5 · Edge I/O", "~5–20W", None,
         "AX8850 PCIe NPU + Room Audio Pipeline",
         [("Bare-metal Rust ", 0), ("fluxibri-ax-vision", 2), (" (528 KiB idle),", 0)],
         [("Vosk German ASR & adaptive sanoTTS / Phonon", 0)],
         ":8082 / :8085 / :8086 / :8186", "AXCL Rust + Audio", "synthesis."),
        ([1175, 595, 1545, 786], C["orange"], "Raspberry Pi 5 · Worker", "~27W burst", None,
         "16 GiB Cortex-A76 · Dedicated ARM64 Node",
         [("Standalone ", 0), ("Tarkh v2.4.1", 1), (" speculative MoE worker", 0)],
         [("running ", 0), ("Qwen4-35B-A3B", 1), (" + DFlash2 without touching", 0)],
         ":8191 · max_inflight=1", "Tarkh v2.4.1 CPU", "voice I/O."),
    ]
    for b, col, name, badge, new, sub, l1, l2, port, rt, l3 in nodes:
        c.card(b, col, 18)
        c.text((b[0] + 20, b[1] + 36), name, "bold", 18.5, C["paper"])
        bw = c.width(badge, "monob", 11) + 22
        c.pill([b[2] - 18 - bw, b[1] + 15, b[2] - 18, b[1] + 38], badge, col, fill=col + (35,))
        y = b[1] + 63
        if new:
            c.pill([b[0] + 20, b[1] + 45, b[0] + 62, b[1] + 62], new, C["yellow"], "monob", 9.5)
            y = b[1] + 82
        c.text((b[0] + 20, y), sub, "bold", 12.3, mix(col, C["paper"], .25))
        y += 24

        def run(parts, y):
            x = b[0] + 20
            for t, k in parts:
                kind = ["sans", "bold", "mono"][k]
                c.text((x, y), t, kind, 12.2, C["paper"] if k else MUTED)
                x += c.width(t, kind, 12.2)
        run(l1, y)
        run(l2, y + 18)
        if l3:
            c.text((b[0] + 20, y + 36), l3, "sans", 12.2, MUTED)
        ly = b[3] - 40
        c.d.line(c.box([b[0] + 20, ly - 14, b[2] - 20, ly - 14]), fill=mix(C["ink-2"], col, .3) + (255,), width=S)
        pl = [port]
        if len(port) > 24:
            a = port.split(" / ")
            pl = [" / ".join(a[:2]) + " /", " / ".join(a[2:])]
        rl = [rt]
        if len(port) > 24 or len(rt) > 16:
            rl = [rt[:rt.rindex(" ")], rt[rt.rindex(" ") + 1:]] if len(port) > 24 else [rt]
        for i, t in enumerate(pl):
            c.text((b[0] + 20, ly + 6 + i * 14), t, "mono", 11.5, col)
        for i, t in enumerate(rl):
            c.text((b[2] - 20, ly + 6 + i * 14), t, "mono", 11.5, MUTED, "rs")

    c.d.line(c.box([55, 828, 1545, 828]), fill=mix(C["ink-2"], C["violet"], .5) + (255,), width=S)
    c.text((55, 858), "Standby Proxies:", "bold", 12.3, C["paper"])
    x = 55 + c.width("Standby Proxies: ", "bold", 12.3)
    c.text((x, 858), "0.44–0.55 MiB static musl Rust on Linux ARM64 · 0.6–1.7 MiB macOS arm64 · Direct native runtimes (no lowest-common-denominator containers)", "sans", 12.3, MUTED)
    c.text((1545, 858), "github.com/mfahsold/fluxibri_core", "monob", 12, C["lime"], "rs")
    c.save("fluxibri-vision-hero.png")


# ---------------------------------------------------------------- solar day
def solar():
    c = Canvas([(150, 100, 320, C["violet"], 100), (1500, 80, 260, C["pink"], 80), (800, 870, 300, C["cyan"], 55)])
    bar = grad_img(1600 // 4, 8, MELT, 90).resize((1600 * S, 8 * S))
    c.img.paste(bar.convert("RGBA"), (0, 0))
    c.refresh()
    c.gtext((72, 85), "A Day in a Solar-Aware AI Household", "bold", 46, [C["paper"], C["yellow"], C["pink"]], 90)
    c.text((72, 121), "Powergate adapts model tiers, voice sessions, and background queues to live PV surplus and battery state.", "sans", 22.5, MUTED)
    c.card([73, 163, 1528, 520], C["violet"], 20, 215, False)
    X0, X1, Y0, Y1 = 150, 1481, 466, 200
    px = lambda t: X0 + (t - 6) / 16 * (X1 - X0)
    py = lambda w: Y0 - w / 1500 * (Y0 - Y1)
    for w, col, lab in [(1500, None, "1500W"), (900, C["orange"], "900W"), (300, C["cyan"], "300W"), (0, None, "0W")]:
        c.text((141, py(w) + 5), lab, "mono", 14, MUTED, "rs")
        c.d.line(c.box([X0, py(w), X1, py(w)]), fill=(col or C["violet"]) + (230 if col else 70,), width=S)
    for t in range(6, 23, 2):
        c.d.line(c.box([px(t), Y0, px(t), Y0 + 8]), fill=MUTED + (255,), width=S)
        c.text((px(t) + 4, 497), "%02d:00" % t, "mono", 14.5, MUTED, "ms")

    def pv(t):
        s = max(0, math.sin(math.pi * (t - 6.3) / 13.4)) ** 1.15
        v = 1470 * s - 760 * math.exp(-((t - 13.33) / 0.16) ** 2)
        return min(max(v, 0), 1480)

    def load(t):
        return 220 + 85 * math.exp(-((t - 8.2) / 0.7) ** 2) + 110 * math.exp(-((t - 19.1) / 0.8) ** 2)
    ts = [6 + i * 16 / 400 for i in range(401)]
    pts = [(px(t), py(pv(t))) for t in ts]
    layer = Image.new("RGBA", c.img.size, (0, 0, 0, 0))
    ImageDraw.Draw(layer).polygon([(x * S, y * S) for x, y in pts] + [(X1 * S, Y0 * S), (X0 * S, Y0 * S)], fill=C["orange"] + (70,))
    c.img = Image.alpha_composite(c.img, layer)
    c.refresh()
    for col, curve in [(C["orange"], pts), (C["cyan"], [(px(t), py(load(t))) for t in ts])]:
        c.d.line([(x * S, y * S) for x, y in curve], fill=col + (255,), width=4 * S, joint="curve")
    c.pill([176, 176, 386, 202], "PV Generation (W)", C["orange"], "mono", 14)
    c.pill([396, 176, 618, 202], "Household Load (W)", C["cyan"], "mono", 14)
    c.text((1457, 301), "900 W (Batch)", "mono", 14.5, C["orange"], "rs")
    c.text((1457, 407), "300 W (Voice)", "mono", 14.5, C["cyan"], "rs")
    cards = [
        (73, C["lime"], "08:00  MORNING RAMP", "Small Tier & Fast Edge", "Surplus  +180 W",
         ["Interactive Q&A admitted on Jetson", "E2B (20 W) or T14s Hexagon NPU;", "batch tasks wait cleanly."]),
        (443, C["orange"], "12:00  SOLAR PEAK", "Full Fleet + Batch Queue", "Surplus +1,180 W",
         ["Mac Gemma 4 12B vision, split", "Pi+Jetson Voice, MFLUX renders,", "and queued dossiers run at full speed."]),
        (813, C["cyan"], "13:20  CLOUD TRANSIENT", "Graceful Deferral", "Surplus  +390 W",
         ["Batch scheduler pauses at durable", "checkpoint (503 Retry-After: 900s);", "active voice lease finishes turn."]),
        (1183, C["pink"], "20:30  NIGHTFALL", "Fail-Closed Guard", "PV 0 W | Battery 84%",
         ["Background queue sleeps until", "sunrise. Bounded interactive text", "allowed only if battery buffer permits."]),
    ]
    for x, col, tag, title, sur, body in cards:
        b = [x, 553, x + 345, 852]
        c.card(b, col, 18, 205)
        tw = c.width(tag, "mono", 13.5) + 24
        c.pill([x + 19, 571, x + 19 + tw, 595], tag, col, "mono", 13.5)
        c.text((x + 19, 643), title, "bold", 23, C["paper"])
        c.text((x + 19, 675), sur, "mono", 19, col)
        for i, ln in enumerate(body):
            c.text((x + 19, 710 + i * 25), ln, "sans", 18, MUTED)
    c.save("fluxibri-solar-day-decisions.png")


# ---------------------------------------------------------------- verdict
def verdict():
    c = Canvas([(100, 90, 300, C["violet"], 100), (1500, 150, 260, C["pink"], 70), (1450, 820, 300, C["cyan"], 70)])
    bar = grad_img(1600 // 4, 8, [C["cyan"], C["violet"], C["pink"], C["yellow"]], 90).resize((1600 * S, 8 * S))
    c.img.paste(bar.convert("RGBA"), (0, 0))
    c.refresh()
    c.gtext((72, 80), "Auditable Verdicts, Never Silent Fallbacks", "bold", 46, [C["paper"], C["cyan"], C["lime"]], 90)
    c.text((72, 116), "Captured live from the production Rust Powergate (:8091) during low afternoon sun (182.7 W surplus).", "sans", 22.5, MUTED)
    G, R, O, T, V, P = C["lime"], C["pink"], C["orange"], C["cyan"], SOFT_VIOLET, C["paper"]
    O = mix(C["orange"], C["yellow"], .45)

    def term(b, col, header, hmono_col, lines, red_dots=False, lh=25, y0=77):
        c.card(b, col, 18, 225)
        c.rrect([b[0] + 1, b[1] + 1, b[2] - 1, b[1] + 46], 17, fill=C["ink-2"] + (255,))
        c.d.rectangle(c.box([b[0] + 3, b[1] + 30, b[2] - 3, b[1] + 46]), fill=C["ink-2"] + (255,))
        c.d.line(c.box([b[0] + 2, b[1] + 46, b[2] - 2, b[1] + 46]), fill=col + (140,), width=S)
        hx = b[0] + 24
        if red_dots:
            for i, dc in enumerate([C["pink"], C["yellow"], C["lime"]]):
                cx = b[0] + 29 + i * 22
                c.d.ellipse(c.box([cx - 8, b[1] + 15, cx + 8, b[1] + 31]), fill=dc)
            hx = b[0] + 105
        c.text((hx, b[1] + 29), header[0], "mono", 18, hmono_col)
        if len(header) > 1:
            c.text((hx + c.width(header[0], "mono", 18), b[1] + 29), header[1], "mono", 18, header[2])
        y = b[1] + y0
        for ln in lines:
            x = b[0] + 24
            for t, k in ln:
                c.text((x, y), t, "mono", 17.6, k)
                x += c.width(t, "mono", 17.6)
            y += lh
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
        [('    "tier"', G), (": ", P), ('"small"', G), (",  ", P), ('"model"', G), (": ", P), ('"gemma4-e2b"', G), (",", P)],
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
    term([73, 157, 815, 845], C["violet"], ["curl -s http://localhost:8091/power"], P, L, True)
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
        [('    "surplus_w"', P), (": ", P), ("182.7", P)],
        [("  }", P)],
        [("}", P)],
    ]
    term([857, 157, 1528, 492], C["violet"], ["GET ", "/power?class=background", O], C["pink"], R2, False, 21, 70)
    # keep these two fixed to the original line geometry
    L3 = [
        [("gate.request id=r_9f31c2 allowed=true", T)],
        [("  pool=fleet model=gemma4-e2b channel=jetson", P)],
        [("  candidate_count=4 warm=true", T)],
        [("  score=0,0,0,0,0,80,1,0", V)],
        [("  surplus_w=182.7 X-Power-Tokens=512", O)],
        [("", P)],
        [("$ make verify-lean", T)],
        [("check_powergate:   590 admission + 540 routing ok", T)],
        [("check_fleet:       528 multi-node cases ok", T)],
        [("check_swarm:     3,456 cases / 70,272 steps ok", T)],
        [("check_memory:    6,655 packing cases ok", T)],
    ]
    term([857, 519, 1528, 845], C["cyan"], ["Explainable Fleet Decision Log + Proof Check"], T, L3, False, 22, 70)
    c.save("fluxibri-powergate-verdict.png")


# ---------------------------------------------------------------- benchmarks
def bench():
    c = Canvas([(1500, 100, 320, C["pink"], 90), (80, 120, 300, C["violet"], 95), (1500, 860, 300, C["cyan"], 70), (150, 880, 260, C["lime"], 35)])
    c.text((52, 53), "MEASURED PRODUCTION BENCHMARKS · LIVE 6-NODE FLEET", "monob", 12, C["yellow"], track=2.6)
    c.gtext((52, 98), "From 6 W Idle GPU & 5 W NPU to 96.6 tok/s Combined Swarm", "bold", 36, [C["paper"], C["cyan"], C["lime"], C["yellow"]], 90)
    c.rrect([1291, 71, 1548, 104], 17, fill=C["ink"] + (190,), outline=C["yellow"] + (230,), width=1)
    c.text((1419, 88), "2026-12-25 · Commit ada4dcb89", "monob", 12.5, C["yellow"], "mm")
    c.d.line(c.box([52, 120, 1548, 120]), fill=mix(C["ink-2"], C["violet"], .6) + (255,), width=S)
    c.card([53, 148, 917, 823], C["violet"], 20, 205)
    c.text((79, 187), "Single-Lane Decode Throughput (tok/s)", "bold", 16, C["paper"])
    c.text((891, 186), "stream=true · warm steady state", "monob", 11.5, C["cyan"], "rs")
    rows = [
        ("fluxibri-server · RX 7900 XT", "Gemma 4 12B Q8_0 · ROCm 7.2.4 · 13.2/20 GiB VRAM", "45.8 tok/s", 45.8, WARM,
         "94 ms warm TTFT · 286.5 tok/s prefill · 213 W avg (6 W idle)", True),
        ("Mac M2 Pro · Metal llama-server", "SmolSwarm-9B Q4_K_XL · 16 GiB Unified", "26.3 tok/s", 26.3, MINT[::-1] and [C["violet"], C["cyan"], C["lime"]], "0.13 s TTFT", False),
        ("Mac M2 Pro · Unsloth Core MLX", "Gemma 4 12B IT 4-bit · Text + Vision", "22.9 tok/s", 22.9, [C["violet"], C["cyan"], C["lime"]], "0.37 s TTFT · 5.85 s vision", False),
        ("Jetson Orin Nano Super · CUDA", "Qwen 3.5 4B UD-Q4_K_XL · 2×16K slots", "17.8 tok/s", 17.8, [C["violet"], C["cyan"], C["lime"]], "0.43 s TTFT · 85.1 prefill", False),
        ("ThinkPad T14s · Oryon CPU MoE*", "Qwen4-35B-A3B AD-IQ2-v3 · SSD-Engram", "12.9 tok/s*", 12.9, COOL[::-1], "baseline (4.0 under CDSP)", False),
        ("ThinkPad T14s · Hexagon HTP v73*", "Qwen 3.5 4B (3-HTP, ~15 W) · 9B: 6.8 tok/s", "11.0 tok/s*", 11.0, COOL[::-1], "148.5 prefill", False),
        ("Raspberry Pi 5 Worker · Tarkh v2.4.1", "Qwen4-35B-A3B + DFlash2 · 16 GiB · ~27 W", "9.7 tok/s*"[:-1], 9.7, [C["violet"], C["cyan"], C["lime"]], "0.26 s TTFT", False),
    ]
    y = 290
    for name, sub, val, v, stops, inbar, new in rows:
        c.text((79, y), name, "bold", 14.5, C["paper"])
        x = 79 + c.width(name, "bold", 14.5) + 8
        if new:
            c.pill([x, y - 12, x + 38, y + 2], "NEW", C["yellow"], "monob", 9, C["yellow"] + (40,))
            x += 48
        c.text((x, y), sub, "sans", 12, mix(C["cyan"], C["paper"], .35))
        c.text((891, y), val, "monob", 15.5, C["yellow"], "rs")
        c.rrect([79, y + 16, 891, y + 40], 12, fill=C["ink"] + (235,), outline=mix(C["ink-2"], C["violet"], .35) + (255,))
        c.bar([80, y + 17, 80 + 810 * v / 45.8 * (825 - 80) / 810, y + 39], stops)
        c.text((90, y + 29), inbar, "monob", 10.5, C["paper"], "lm", stroke=1.3)
        y += 66
    # right: swarm wave
    c.card([947, 148, 1547, 522], C["cyan"], 20, 205)
    c.text((973, 187), 'Parallel Swarm Wave (model: "swarm")', "bold", 16, C["paper"])
    c.text((1521, 186), "5 simultaneous prompts", "monb" if False else "monob", 11.5, C["cyan"], "rs")
    for x, big, small, col in [(974, "5 / 5", "UNIQUE HOSTS", C["cyan"]), (1160, "96.6", "SUM TOK/S", C["lime"]), (1346, "0", "ERRORS", C["pink"])]:
        c.rrect([x, 209, x + 174, 281], 14, fill=C["ink"] + (235,), outline=mix(col, C["ink"], .55) + (255,))
        c.text((x + 87, 237), big, "monob", 25, col, "mm")
        c.text((x + 87, 261), small, "sans", 11, MUTED, "mm", track=1.6)
    wave = [("rocm", 45.8, "0.20s", WARM), ("text (MLX)", 19.4, "13.3s†", None), ("jetson", 17.6, "0.51s", None),
            ("pi-worker", 9.7, "1.00s", None), ("t14s-cpu", 4.0, "8.98s†", None)]
    for i, (n, v, t, st) in enumerate(wave):
        y = 297 + i * 42
        c.rrect([973, y, 1521, y + 34], 8, fill=C["ink"] + (225,), outline=mix(C["ink-2"], C["violet"], .35) + (255,))
        c.text((987, y + 18), n, "monob", 12.5, C["paper"], "lm")
        c.bar([1112, y + 10, 1343, y + 24], st or [C["violet"], C["cyan"], C["lime"]]) if False else None
        c.rrect([1112, y + 10, 1343, y + 24], 7, fill=C["ink-2"] + (255,))
        c.bar([1112, y + 10, 1112 + 231 * v / 45.8 + 6, y + 24], st or [C["violet"], C["cyan"], C["lime"]])
        c.text((1431, y + 18), "%.1f tok/s" % v, "monob", 12, C["yellow"], "rm")
        c.text((1507, y + 18), t, "mono", 11.5, MUTED, "rm")
    # right: specialists
    c.card([947, 548, 1547, 823], C["pink"], 20, 205)
    c.text((973, 587), "Rust Control Plane & Edge Specialists", "bold", 16, C["paper"])
    c.text((1521, 586), "zero-cloud overhead", "monob", 11.5, C["lime"], "rs")
    for b, k, big, sm, col in [
        ([973, 609, 1241, 694], "POWERGATE (:8091)", "6.1 MB RSS", "vs 26.1 MB Python · 3,768 rps /power", C["cyan"]),
        ([1253, 609, 1521, 694], "STANDBY PROXY (MUSL)", "0.44–0.55 MiB", "0.6–1.7 MiB macOS · 1.4 ms WarmProbe", C["lime"]),
        ([973, 707, 1241, 792], "PI 5 AX8850 VISION", "0.75 s · 5 W", "528 KiB idle Rust RSS · zero GPU wake", C["pink"]),
        ([1253, 707, 1521, 792], "ROOM VOICE & PRINT", "0.52 s TTS", "sanoTTS · PxlTshirt 2K cutout 0.44 s", C["yellow"])]:
        c.rrect(b, 14, fill=C["ink"] + (235,), outline=mix(col, C["ink"], .55) + (255,))
        c.text((b[0] + 15, b[1] + 25), k, "monob", 10.5, col, track=1.6)
        c.text((b[0] + 15, b[1] + 52), big, "monob", 22, C["paper"])
        c.text((b[0] + 15, b[1] + 72), sm, "sans", 10.8, MUTED)
    c.text((52, 853), "* Prior clean-RAM baseline documented in ", "sans", 11.8, MUTED)
    x = 52 + c.width("* Prior clean-RAM baseline documented in ", "sans", 11.8)
    c.text((x, 853), "docs/models.md", "mono", 11.5, C["cyan"])
    x += c.width("docs/models.md", "mono", 11.5)
    c.text((x, 853), " (T14s Hexagon NPU held by CDSP DMA until root remoteproc reset). † Cold wake / mmap load during wave.", "sans", 11.8, MUTED)
    c.text((1548, 853), "github.com/mfahsold/fluxibri_core", "sans", 11.8, MUTED, "rs")
    c.save("fluxibri-fleet-benchmarks.png")


if __name__ == "__main__":
    hero()
    solar()
    verdict()
    bench()

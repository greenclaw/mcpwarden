"""Generates the README diagrams as editable .excalidraw scenes. Usage: python3 generate.py docs/diagrams"""
import json
import os
import random
import sys

random.seed(7)
FONT = 1  # Virgil, the classic hand-drawn Excalidraw font


def _base(kind, x, y, w, h, **kw):
    e = {
        "id": f"{kind}-{random.randrange(10**9)}", "type": kind, "x": x, "y": y, "width": w, "height": h,
        "angle": 0, "strokeColor": kw.get("stroke", "#1e1e1e"), "backgroundColor": kw.get("bg", "transparent"),
        "fillStyle": kw.get("fill", "solid"), "strokeWidth": kw.get("sw", 2), "strokeStyle": kw.get("style", "solid"),
        "roughness": 1, "opacity": 100, "groupIds": [], "frameId": None, "index": None,
        "roundness": kw.get("roundness"), "seed": random.randrange(10**9), "version": 1,
        "versionNonce": random.randrange(10**9), "isDeleted": False, "boundElements": [], "updated": 1,
        "link": None, "locked": False,
    }
    return e


def text(x, y, s, size=20, container=None, align="center", color="#1e1e1e"):
    lines = s.split("\n")
    w = max(len(l) for l in lines) * size * 0.62  # Virgil runs wide
    h = len(lines) * size * 1.25
    e = _base("text", x, y, w, h, stroke=color)
    e.update({"text": s, "originalText": s, "fontSize": size, "fontFamily": FONT, "textAlign": align,
              "verticalAlign": "middle" if container else "top", "containerId": container,
              "autoResize": True, "lineHeight": 1.25})
    return e


def box(x, y, w, h, label, bg, size=20, kind="rectangle", style="solid", stroke="#1e1e1e"):
    b = _base(kind, x, y, w, h, bg=bg, style=style, stroke=stroke,
              roundness={"type": 3} if kind == "rectangle" else {"type": 2})
    t = text(x, y, label, size, container=b["id"])
    t["x"] = x + (w - t["width"]) / 2
    t["y"] = y + (h - t["height"]) / 2
    b["boundElements"].append({"type": "text", "id": t["id"]})
    return [b, t]


def arrow(a, b, label=None, style="solid", color="#1e1e1e", side="h"):
    """Arrow from shape a to shape b, horizontal (side='h') or vertical (side='v')."""
    if side == "h":
        x1, y1 = a["x"] + a["width"], a["y"] + a["height"] / 2
        x2, y2 = b["x"], b["y"] + b["height"] / 2
    else:
        x1, y1 = a["x"] + a["width"] / 2, a["y"] + a["height"]
        x2, y2 = b["x"] + b["width"] / 2, b["y"]
    e = _base("arrow", x1, y1, x2 - x1, y2 - y1, style=style, stroke=color, roundness={"type": 2})
    e.update({"points": [[0, 0], [x2 - x1, y2 - y1]], "lastCommittedPoint": None,
              "startBinding": {"elementId": a["id"], "focus": 0, "gap": 6},
              "endBinding": {"elementId": b["id"], "focus": 0, "gap": 6},
              "startArrowhead": None, "endArrowhead": "arrow", "elbowed": False})
    a["boundElements"].append({"type": "arrow", "id": e["id"]})
    b["boundElements"].append({"type": "arrow", "id": e["id"]})
    out = [e]
    if label:
        t = text(0, 0, label, 16, container=e["id"], color=color)
        t["x"] = x1 + (x2 - x1) / 2 - t["width"] / 2
        t["y"] = y1 + (y2 - y1) / 2 - t["height"] / 2
        e["boundElements"].append({"type": "text", "id": t["id"]})
        out.append(t)
    return out


def scene(elements):
    return {"type": "excalidraw", "version": 2, "source": "mcpwarden docs generator",
            "elements": elements, "appState": {"viewBackgroundColor": "#ffffff", "gridSize": None}, "files": {}}


ORANGE, GREEN, GRAY, RED, BLUE, YELLOW = "#ffd8a8", "#b2f2bb", "#e9ecef", "#ffc9c9", "#a5d8ff", "#fff3bf"


def fit(label, size, min_w=0, min_h=80):
    """Box size from its text: Virgil runs about 0.62 x font size per character, 1.25 line height."""
    lines = label.split("\n")
    return max(min_w, max(len(l) for l in lines) * size * 0.62 + 44), max(min_h, len(lines) * size * 1.25 + 34)


def gap_for(label, size, minimum=110):
    return minimum if not label else max(minimum, max(len(l) for l in label.split("\n")) * size * 0.62 + 60)


# Sizes chosen for a README column (~830 px): short labels, big type; details live in docs/.
TITLE, BODY, LABEL = 30, 26, 24


def overview():
    a1, a2 = "stdio", "HTTPS + OAuth"
    cw, ch = fit("Claude Code", TITLE)
    ww, wh = fit("mcpwarden", TITLE, min_h=100)
    sw, sh = fit("MCP server", TITLE)
    x_w = cw + gap_for(a1, LABEL)
    x_s = x_w + ww + gap_for(a2, LABEL)
    cc = box(0, (wh - ch) / 2, cw, ch, "Claude Code", ORANGE, TITLE)
    w = box(x_w, 0, ww, wh, "mcpwarden", GREEN, TITLE)
    s = box(x_s, (wh - sh) / 2, sw, sh, "MCP server", GRAY, TITLE)
    lw, lh = fit("pins", BODY, min_w=150)
    qw, qh = fit("quarantine", BODY)
    y2 = wh + 140
    lock = box(x_w - gap_for("listen", LABEL) - lw, y2, lw, lh, "pins", YELLOW, BODY)
    q = box(x_w + (ww - qw) / 2, y2, qw, qh, "quarantine", RED, BODY, style="dashed", stroke="#c92a2a")
    els = cc + w + s + q + lock
    els += arrow(cc[0], w[0], a1)
    els += arrow(w[0], s[0], a2)
    els += arrow(w[0], q[0], "drift", style="dashed", color="#c92a2a", side="v")
    els += arrow(lock[0], q[0], "listen", style="dotted", color="#495057")
    for e in els:
        if e["type"] == "text" and e["containerId"] and e["containerId"].startswith("arrow"):
            e["fontSize"] = LABEL
    return scene(els)


def find_out():
    els = []
    rows = [
        ("session start", [("you: what changed", BLUE), ("model: counts only", GRAY)]),
        ("drift mid-session", [("quarantine + notification", RED)]),
        ("approve at a terminal", [("tools back", GREEN)]),
    ]
    tw = max(fit(t, BODY)[0] for t, _ in rows)
    ow = max(fit(l, BODY)[0] for _, outs in rows for l, _ in outs)
    th = oh = fit("x", BODY)[1]
    x_o = tw + 110
    y = 0
    for trigger, outcomes in rows:
        height = len(outcomes) * (oh + 16) - 16
        t = box(0, y + (height - th) / 2, tw, th, trigger, ORANGE, BODY)
        els += t
        for i, (label, bg) in enumerate(outcomes):
            o = box(x_o, y + i * (oh + 16), ow, oh, label, bg, BODY)
            els += o + arrow(t[0], o[0])
        y += height + 44
    return scene(els)


if __name__ == "__main__":
    out = sys.argv[1]
    os.makedirs(out, exist_ok=True)
    for name, fn in [("overview", overview), ("find-out", find_out)]:
        with open(os.path.join(out, f"{name}.excalidraw"), "w") as f:
            json.dump(fn(), f, indent=1)
        print("wrote", name)

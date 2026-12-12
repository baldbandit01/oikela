"""Export production artwork and CSS from the editable brand sources."""
import io
import json
import subprocess
import xml.etree.ElementTree as ET
from pathlib import Path

from fontTools.pens.boundsPen import BoundsPen
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.ttLib import TTFont
from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parent
DIST = ROOT / "dist"
TOKENS = json.loads((ROOT / "tokens.json").read_text())
PALETTE = TOKENS["palette"]
NS = "http://www.w3.org/2000/svg"


def write(path, data):
    target = DIST / path
    target.parent.mkdir(parents=True, exist_ok=True)
    if isinstance(data, bytes):
        target.write_bytes(data)
    else:
        target.write_text(data + "\n")


def svg(width, height, content):
    return f'<svg xmlns="{NS}" viewBox="0 0 {width} {height}">{content}</svg>'


def place(content, x, y, scale=1):
    return f'<g transform="translate({x:.4f} {y:.4f}) scale({scale:.6f})">{content}</g>'


def artwork(name, variant, width, height, content):
    source = svg(width, height, content)
    write(f"logos/{name}-{variant}.svg", source)
    return source


def outline(spec):
    font = TTFont(DIST / "fonts" / (spec["font"] + ".woff2"))
    cmap = font.getBestCmap()
    glyphs = font.getGlyphSet(location={"wght": spec["weight"]})
    output = []
    offset = 0
    bounds = []
    for character in spec["text"]:
        glyph = glyphs[cmap[ord(character)]]
        pen = SVGPathPen(glyphs, ntos=lambda value: f"{value:.2f}".rstrip("0").rstrip("."))
        bound = BoundsPen(glyphs)
        glyph.draw(pen)
        glyph.draw(bound)
        if bound.bounds:
            x1, y1, x2, y2 = bound.bounds
            bounds.append((offset + x1, y1, offset + x2, y2))
            output.append(f'<path transform="translate({offset:.2f})" d="{pen.getCommands()}"/>')
        offset += glyph.width + spec["tracking"]
    left = min(b[0] for b in bounds)
    top = max(b[3] for b in bounds)
    width = max(b[2] for b in bounds) - left
    height = top - min(b[1] for b in bounds)
    return f'<g transform="translate({-left:.2f} {top:.2f}) scale(1 -1)">{"".join(output)}</g>', width, height


def png(source, width, height=None):
    script = "const {Resvg}=require('@resvg/resvg-js');const fs=require('node:fs');process.stdout.write(new Resvg(fs.readFileSync(0),{fitTo:{mode:'width',value:Number(process.argv[1])}}).render().asPng());"
    exported = subprocess.check_output(["node", "-e", script, str(width)], input=source.encode())
    if height is None:
        return exported
    image = Image.open(io.BytesIO(exported))
    if image.size == (width, height):
        return exported
    adjusted = Image.new("RGBA", (width, height))
    adjusted.paste(image)
    result = io.BytesIO()
    adjusted.save(result, format="PNG")
    return result.getvalue()


def resolve(value):
    return PALETTE[value[1:]] if value.startswith("$") else value


def contrast(a, b):
    def luminance(color):
        srgb = [int(color[i:i+2], 16) / 255 for i in (1, 3, 5)]
        linear = [c / 12.92 if c <= 0.04045 else ((c + .055) / 1.055) ** 2.4 for c in srgb]
        return sum(c * weight for c, weight in zip(linear, (.2126, .7152, .0722)))
    low, high = sorted((luminance(a), luminance(b)))
    return (high + .05) / (low + .05)


def design_system():
    def rules(selector, *groups):
        values = {key: resolve(value) for group in groups for key, value in group.items()}
        return selector + " {\n" + "".join(f"  --oikela-{key}: {value};\n" for key, value in values.items()) + "}"
    colors = {f"color-{key}": value for key, value in PALETTE.items()}
    fonts = "\n".join(
        f'@font-face {{ font-family: "{name}"; src: url("../fonts/{file}.woff2") format("woff2"); font-weight: {weights}; font-style: normal; font-display: swap; }}'
        for name, file, weights in (("Outfit", "outfit", "100 900"), ("DM Sans", "dm-sans", "100 1000"))
    )
    write("css/tokens.css", "\n".join([
        "/* Generated from tokens.json by generate.py. */", fonts,
        rules(":root", colors, TOKENS["values"], TOKENS["light"]),
        "@media (prefers-color-scheme: dark) {\n" + rules(":root:not([data-theme])", TOKENS["dark"]) + "\n}",
        rules('[data-theme="dark"]', TOKENS["dark"]),
        rules('[data-theme="light"]', TOKENS["light"]),
        "@media (prefers-reduced-motion: reduce) { :root { --oikela-motion-fast: 0ms; } }",
    ]))
    icons = json.loads((ROOT / "source/icons.json").read_text())
    for name, shapes in icons.items():
        write(f"icons/{name}.svg", svg(24, 24, f'<g fill="none" stroke="currentColor" stroke-width="{TOKENS["values"]["icon-stroke"]}" stroke-linecap="round" stroke-linejoin="round">{shapes}</g>'))
    surfaces = ["page", "alternate", "surface"]
    pairs = [(role, bg, 4.5) for bg in surfaces for role in ("text", "muted", "heading", "link", "teal-text", "lavender-text", "info", "success", "warning", "error")]
    pairs += [("focus", bg, 3) for bg in surfaces]
    pairs += [("action-text", bg, 4.5) for bg in ("action", "hover", "active")]
    pairs += [("inverse-text", "inverse", 4.5), ("selected-text", "selected", 4.5), ("disabled-text", "disabled", 4.5)]
    pairs += [("icon-ink", bg, 3) for bg in ("photos", "files", "calendar", "people", "notes", "recipes", "media", "more")]
    report = ["# Color contrast", "", "WCAG relative luminance ratios. Text uses 4.5:1 and icons and focus rings use 3:1.", "", "| Foreground / background | Light | Dark | Required |", "|---|---:|---:|---:|"]
    for fg, bg, minimum in pairs:
        ratios = [contrast(resolve(TOKENS[t][fg]), resolve(TOKENS[t][bg])) for t in ("light", "dark")]
        if min(ratios) < minimum:
            raise ValueError((fg, bg, ratios, minimum))
        report.append(f"| {fg} / {bg} | {ratios[0]:.2f} | {ratios[1]:.2f} | {minimum:.1f} |")
    (ROOT / "qa/contrast.md").write_text("\n".join(report) + "\n")


def logos():
    master = ET.parse(ROOT / "source/soft-spiral.svg").getroot()
    root_x, root_y, size, _ = map(float, master.attrib["viewBox"].split())
    assert all(child.attrib["fill"] == PALETTE[child.attrib["id"]] for child in list(master)[1:])
    parts = [(child.tag.removeprefix(f"{{{NS}}}"), child.attrib) for child in list(master)[1:]]
    text = json.loads((ROOT / "source/wordmark.json").read_text())
    word, ww, wh = outline(text["wordmark"])
    tagline, tw, th = outline(text["tagline"])
    symbol_colors = {"color": None, "lagoon": PALETTE["lagoon"], "black": "#000000", "white": "#FFFFFF",
                     "dark": None}
    result = {}
    for mode, monochrome in symbol_colors.items():
        geometry = "".join(f'<{tag} ' + " ".join(
            f'{key}="{monochrome if key == "fill" and monochrome else value}"'
            for key, value in attrs.items() if key != "id") + '/>' for tag, attrs in parts)
        if mode == "dark":
            geometry = geometry.replace(PALETTE["lagoon"], PALETTE["porcelain"]).replace(PALETTE["teal"], "#74B3B2")
        raw = place(geometry, -root_x, -root_y)
        result[mode] = raw
        text_color = monochrome or (PALETTE["porcelain"] if mode == "dark" else PALETTE["lagoon"])
        word_color = f'<g fill="{text_color}">{word}</g>'
        tagline_color = f'<g fill="{text_color}">{tagline}</g>'
        word_scale = 116 / wh
        word_width = ww * word_scale
        horizontal_width = round(size + 25 + word_width + 10)
        horizontal = raw + place(word_color, size + 25, (size - 116) / 2, word_scale)
        tag_scale = (horizontal_width - size - 35) / tw
        horizontal_tag = raw + place(word_color, size + 25, 30, word_scale) + place(tagline_color, size + 25, 157, tag_scale)
        stack_width = round(word_width + 20)
        stacked = place(raw, (stack_width - size) / 2, 0) + place(word_color, 10, size + 12, word_scale)
        stacked_tag = stacked + place(tagline_color, 10, size + 151, word_width / tw)
        files = {
            "symbol": (211, 211, raw),
            "wordmark": (round(ww + 40), round(wh + 40), place(word_color, 20, 20)),
            "horizontal": (horizontal_width, 211, horizontal),
            "horizontal-tagline": (horizontal_width, 211, horizontal_tag),
            "stacked": (stack_width, 350, stacked),
            "stacked-tagline": (stack_width, 385, stacked_tag),
        }
        for name, (w, h, content) in files.items():
            source = artwork(name, mode, w, h, content)
            if mode == "color":
                sizes = (16, 24, 32, 48, 64, 128, 256, 512, 1024) if name == "symbol" else (320, 640, 960)
                for width in sizes:
                    write(f"png/{name}-{width}.png", png(source, width, round(width * h / w)))
    return result, word, ww, tagline, tw


def platform_assets(symbols, word, ww, tagline, tw):
    tile = f'<rect width="211" height="211" rx="42" fill="{PALETTE["lagoon"]}"/>'
    favicon = svg(211, 211, tile + place(symbols["white"], 24, 24, .7725))
    write("platform/favicon.svg", favicon)
    for size in (16, 32, 48):
        write(f"platform/favicon-{size}.png", png(favicon, size))
    touch_icon = svg(211, 211, tile.replace(' rx="42"', "") + place(symbols["white"], 24, 24, .7725))
    write("platform/apple-touch-icon.png", png(touch_icon, 180))
    icon = Image.open(io.BytesIO(png(favicon, 48)))
    ico = io.BytesIO()
    icon.save(ico, format="ICO", sizes=[(16, 16), (32, 32), (48, 48)],
              append_images=[Image.open(io.BytesIO(png(favicon, size))) for size in (16, 32)])
    write("platform/favicon.ico", ico.getvalue())
    maskable = svg(211, 211, f'<rect width="211" height="211" fill="{PALETTE["lagoon"]}"/>' + place(symbols["dark"], 42, 42, .602))
    for size in (192, 512):
        write(f"platform/icon-{size}.png", png(favicon, size))
        write(f"platform/maskable-{size}.png", png(maskable, size))
    write("platform/profile.png", png(maskable, 512))
    for name, width, height in (("share", 1200, 630), ("banner", 1500, 500), ("repository", 1280, 320)):
        edge = f'<path fill="{PALETTE["mist"]}" d="M0 {height}Q{width*.3} {height*.64} {width*.61} {height*.88}T{width} {height*.6}V{height}Z"/>'
        edge += f'<path fill="{PALETTE["lavender"]}" opacity=".23" d="M{width*.58} {height}Q{width*.86} {height*.92} {width} {height*.55}V{height}Z"/>'
        scale = height / 600
        block = place(symbols["color"], 0, 0, .9)
        block += place(f'<g fill="{PALETTE["lagoon"]}">{word}</g>', 222, 10, 385 / ww)
        block += place(f'<g fill="{PALETTE["lagoon"]}">{tagline}</g>', 225, 146, 510 / tw)
        image = svg(width, height, f'<rect width="{width}" height="{height}" fill="{PALETTE["porcelain"]}"/>' + edge + place(block, (width - 735 * scale) / 2, (height - 190 * scale) / 2, scale))
        write(f"social/{name}.svg", image)
        write(f"social/{name}.png", png(image, width, height))


def inventory():
    assets = []
    for path in sorted(DIST.rglob("*")):
        if not path.is_file() or path.name == "manifest.json":
            continue
        rel = path.relative_to(DIST)
        folder = rel.parts[0]
        purpose, provenance, use = {
            "logos": ("Logo vector", "soft-spiral.svg and wordmark.json", "Scalable identity"),
            "png": ("Logo raster", "Generated logo SVG", "Raster-only placements"),
            "platform": ("Platform identity", "soft-spiral.svg", "Favicon, application or profile"),
            "social": ("Brand artwork", "soft-spiral.svg, wordmark.json and tokens.json", "Social sharing or repository banner"),
            "css": ("Theme tokens and font faces", "tokens.json", "Website and application UI"),
            "icons": ("Interface icon", "icons.json", "Capability or principle"),
            "fonts": ("Typeface or license", "Google Fonts upstream", "Local font rendering or redistribution license"),
        }[folder]
        data = dict(path=str(rel), purpose=purpose, format=path.suffix[1:], provenance=provenance, usage=use,
                    color=path.stem.rsplit("-", 1)[-1] if folder == "logos" else "contextual",
                    background="opaque" if folder == "social" or path.stem.startswith(("maskable", "profile", "apple-touch")) else "transparent")
        if folder in ("fonts", "css"):
            data.update(color="n/a", background="n/a")
        if path.suffix in (".png", ".ico"):
            with Image.open(path) as image:
                data["dimensions"] = list(image.size)
                if folder == "png":
                    assert image.mode == "RGBA" and image.getpixel((0, 0))[3] == 0
        elif path.suffix == ".svg":
            data["viewBox"] = ET.parse(path).getroot().attrib["viewBox"]
        assets.append(data)
    write("manifest.json", json.dumps({"version": "1.0.0", "assets": assets}, indent=2))


def logo_qa(symbols):
    size = (233, 219)
    reference = Image.open(ROOT / "reference/references/05-AUTHORITATIVE-soft-spiral-mark.png").convert("RGBA")
    colors = svg(*size, place(symbols["color"], 10, 4))
    vector = Image.open(io.BytesIO(png(colors, *size))).convert("RGBA")
    ghost = vector.copy()
    ghost.putalpha(vector.getchannel("A").point(lambda alpha: alpha // 2))
    sheet = Image.new("RGB", (739, 278), "#FCFBF8")
    for i, (label, im) in enumerate([("Approved crop", reference), ("Production vector", vector), ("50% overlay", Image.alpha_composite(reference, ghost))]):
        x = 12 + i * 242
        sheet.paste(im, (x, 31), im)
        ImageDraw.Draw(sheet).text((x, 12), label, fill="#243F42")
    sheet.save(ROOT / "qa/logo-comparison.png")
    sizes = (16, 24, 32, 48, 64, 128, 256)
    sheet = Image.new("RGB", (645, 4 * 278), "#FCFBF8")
    draw = ImageDraw.Draw(sheet)
    for row, (mode, bg) in enumerate((("color", "#FCFBF8"), ("dark", "#14272A"), ("lagoon", "#FCFBF8"), ("white", "#59666A"))):
        y = row * 278
        draw.rectangle((0, y, 645, y + 277), fill=bg)
        if row == 3:
            for cy in range(y, y + 278, 10):
                for cx in range(0, 645, 10):
                    if ((cy-y)//10 + cx//10) % 2:
                        draw.rectangle((cx, cy, cx+9, min(cy+9, y+277)), fill="#657379")
        x = 13
        for size_px in sizes:
            im = Image.open(io.BytesIO(png(svg(211, 211, symbols[mode]), size_px)))
            sheet.paste(im, (x, y + 16), im)
            draw.text((x, y + 2), str(size_px), fill="#243F42" if row in (0, 2) else "white")
            x += size_px + 10
    sheet.save(ROOT / "qa/logo-sizes.png")


if __name__ == "__main__":
    design_system()
    symbols, *type_art = logos()
    platform_assets(symbols, *type_art)
    inventory()
    logo_qa(symbols)

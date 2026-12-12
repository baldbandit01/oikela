"""Build compact review files from Playwright's original screenshot output."""
import argparse
from pathlib import Path

from PIL import Image, ImageDraw

SITE = Path(__file__).resolve().parents[1]
QA = SITE / "qa"
REFERENCE = SITE.parent / "brand/reference/references/07-landing-page-detail.png"
WIDTHS = (1920, 1440, 1280, 1024, 768, 390, 320)


def fit(source, width):
    height = round(source.height * width / source.width)
    return source.resize((width, height), Image.Resampling.LANCZOS)


def build_proofs(screenshots):
    batch = QA / "screenshots"
    batch.mkdir(exist_ok=True)
    for original in sorted(screenshots.glob("[0-9]*.png")):
        with Image.open(original) as image:
            image.save(batch / (original.stem + ".webp"), quality=89)
    reference = Image.open(REFERENCE).convert("RGB")
    implementation = fit(Image.open(screenshots / "1024-light.png").convert("RGB"), reference.width)
    comparison = Image.new("RGB", (reference.width * 2 + 48, max(reference.height, implementation.height) + 64), "#F1EFE8")
    label = ImageDraw.Draw(comparison)
    for x, title, image in ((16, "Approved landing-page concept", reference), (32 + reference.width, "Rendered site, 1024px viewport", implementation)):
        label.text((x, 16), title, fill="#243F42", font_size=24)
        comparison.paste(image, (x, 48))
    comparison.save(QA / "site-comparison.webp", quality=91)

    for theme in ("light", "dark"):
        images = [fit(Image.open(screenshots / f"{width}-{theme}.png").convert("RGB"), 150 if width < 500 else 205) for width in WIDTHS]
        sheet = Image.new("RGB", (sum(image.width for image in images) + 16 * (len(images) + 1), max(image.height for image in images) + 62), "#F1EFE8")
        label = ImageDraw.Draw(sheet)
        x = 16
        for width, image in zip(WIDTHS, images):
            label.text((x, 14), f"{width}px · {theme}", fill="#243F42", font_size=18)
            sheet.paste(image, (x, 41))
            x += image.width + 16
        sheet.save(QA / f"viewports-{theme}.webp", quality=89)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("screenshots", type=Path)
    build_proofs(parser.parse_args().screenshots)

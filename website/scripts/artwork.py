"""Export responsive WebP images from the hero artwork master."""
from pathlib import Path

from PIL import Image

SITE = Path(__file__).resolve().parents[1]
with Image.open(SITE / "artwork/ridges.png") as master:
    for width in (640, 1200, 1536):
        size = (width, round(width * master.height / master.width))
        derivative = master.resize(size, Image.Resampling.LANCZOS)
        derivative.save(SITE / f"public/assets/ridges-{width}.webp", quality=84)

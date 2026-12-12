"""Assemble an independently deployable Cloudflare Pages directory."""
from pathlib import Path
import shutil
import tempfile

SITE = Path(__file__).resolve().parents[1]
BRAND = SITE.parent / "brand"
ASSETS = (
    "css/tokens.css",
    "logos/horizontal-color.svg",
    "logos/horizontal-dark.svg",
    "platform/favicon.ico",
    "platform/favicon.svg",
    "platform/apple-touch-icon.png",
    "social/share.png",
)


def build():
    with tempfile.TemporaryDirectory(prefix=".build-", dir=SITE) as directory:
        staging = Path(directory) / "site"
        shutil.copytree(SITE / "public", staging)
        for name in ASSETS:
            source = BRAND / "dist" / name
            shutil.copy2(source, staging / "assets" / source.name)
        shutil.copytree(BRAND / "dist/icons", staging / "assets/icons")
        shutil.copytree(BRAND / "dist/fonts", staging / "fonts")
        output = SITE / "dist"
        if output.exists():
            shutil.rmtree(output)
        staging.rename(output)
    print(output)


if __name__ == "__main__":
    build()

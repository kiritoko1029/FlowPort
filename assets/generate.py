"""Rebuild icon assets with Pillow and resvg-py. Commit the results for native builds."""
from io import BytesIO
from pathlib import Path
from PIL import Image
from resvg_py import svg_to_bytes

root = Path(__file__).resolve().parent
image = Image.open(BytesIO(svg_to_bytes(svg_path=str(root / "flowport.svg")))).convert("RGBA")
image.save(root / "flowport.icns", format="ICNS")
image.resize((256, 256), Image.Resampling.LANCZOS).save(root / "flowport.png")
# Windows uses a tighter canvas so the glyph remains legible at 16 px.
tile = image.crop((72, 72, 952, 952))
tile.save(root / "flowport.ico", sizes=[(n, n) for n in (16, 20, 24, 32, 40, 48, 64, 96, 128, 256)])

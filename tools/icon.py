# draws muon's icon: a record with a strawberry in the middle.
# run from anywhere: python tools/icon.py
# writes build/appicon.png and build/windows/icon.ico (colours from src/frontend/tokens.css)
import math
from pathlib import Path
from PIL import Image, ImageDraw

S = 2048  # draw big, shrink later for smooth edges
NIGHT, CARD, LINE, STRONG = "#1e1a24", "#2a2432", "#4a4058", "#756889"
PINK, MINT, HONEY, INK = "#e8a5c8", "#9ed9c0", "#ecc585", "#f3edf7"
BERRY = "#ee6f9c"  # a redder pink than the app's, so it reads as a strawberry


def px(x, y):  # 0..100 -> pixels
    return (x * S / 100, y * S / 100)


def circle(d, r, **kw):
    d.ellipse([px(50 - r, 50 - r), px(50 + r, 50 + r)], **kw)


def bezier(p0, p1, p2, p3, n=60):
    for i in range(n + 1):
        t = i / n
        u = 1 - t
        yield tuple(u**3 * a + 3 * u * u * t * b + 3 * u * t * t * c + t**3 * e
                    for a, b, c, e in zip(p0, p1, p2, p3))


def draw(size):
    small = size <= 32  # tiny sizes: bigger berry, no fine detail
    img = Image.new("RGBA", (S, S))
    d = ImageDraw.Draw(img)

    # the record. pink rim so it shows on a dark taskbar
    circle(d, 49, fill=PINK)
    circle(d, 49 - (4.5 if small else 2.2), fill=NIGHT if small else CARD)
    if not small:
        for r in (42.5, 38.5, 34.5):  # grooves
            circle(d, r, outline=LINE, width=int(S * 0.007))
        for start in (200, 20):  # shine
            d.arc([px(9.5, 9.5), px(90.5, 90.5)], start, start + 45, fill=STRONG, width=int(S * 0.022))

    # the strawberry, scaled around the middle
    k = 1.22 if small else 0.92

    def at(x, y):
        return px(50 + (x - 50) * k, 50 + (y - 50) * k)

    right = list(bezier((50, 33), (66, 25), (80, 37), (75, 52)))
    right += list(bezier((75, 52), (70, 66), (58, 78), (50, 79)))
    left = [(100 - x, y) for x, y in reversed(right)]
    d.polygon([at(*p) for p in right + left], fill=BERRY)

    if size > 20:  # seeds
        seeds = [(39, 47), (61, 47)] if small else [
            (36, 45), (50, 48), (64, 45), (42, 57), (58, 57), (50, 67)]
        w, h = (3.2, 4.2) if small else (1.5, 2.3)
        for x, y in seeds:
            d.ellipse([at(x - w / 2, y - h / 2), at(x + w / 2, y + h / 2)], fill=HONEY)

    # stem and leaves
    d.line([at(50, 33), at(51, 24), at(55, 18)], fill=MINT, width=int(S * 0.028 * k), joint="curve")
    d.ellipse([at(53.5, 16.5), at(56.5, 19.5)], fill=MINT)  # round stem tip
    leaves = [(-175, 20), (-145, 16), (-5, 20), (-35, 16), (125, 11), (55, 11)]
    for angle, length in leaves:
        a = math.radians(angle)
        base = (50, 33)
        tip = (base[0] + length * math.cos(a), base[1] + length * math.sin(a))
        nx, ny = -math.sin(a) * 6.5, math.cos(a) * 6.5
        mid = ((base[0] + tip[0]) / 2, (base[1] + tip[1]) / 2)
        one = (mid[0] + nx, mid[1] + ny)
        two = (mid[0] - nx, mid[1] - ny)
        pts = list(bezier(base, one, one, tip)) + list(bezier(tip, two, two, base))
        d.polygon([at(*p) for p in pts], fill=MINT)

    return img.resize((size, size), Image.LANCZOS)


if __name__ == "__main__":
    root = Path(__file__).resolve().parent.parent
    (root / "build" / "windows").mkdir(parents=True, exist_ok=True)
    draw(1024).save(root / "build" / "appicon.png")
    sizes = [256, 128, 64, 48, 40, 32, 24, 20, 16]  # each drawn on its own
    imgs = [draw(s) for s in sizes]
    imgs[0].save(root / "build" / "windows" / "icon.ico",
                 sizes=[(s, s) for s in sizes], append_images=imgs[1:])
    print("ok: build/appicon.png and build/windows/icon.ico")

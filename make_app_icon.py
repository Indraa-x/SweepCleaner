"""Generate the multi-resolution SweepCleaner icon using Python's standard library."""

from math import hypot
from pathlib import Path
from struct import pack
from zlib import compress, crc32


def star(x, y, cx, cy, radius):
    # The four-point sparkle has concave edges and a strong silhouette at 16 px.
    return (abs(x - cx) / radius) ** 0.63 + (abs(y - cy) / radius) ** 0.63 <= 1


def tile(x, y, inset, corner):
    end = 24 - inset
    if not (inset <= x <= end and inset <= y <= end):
        return False
    dx = max(inset + corner - x, x - (end - corner), 0)
    dy = max(inset + corner - y, y - (end - corner), 0)
    return hypot(dx, dy) <= corner


def shade(x, y):
    if not tile(x, y, 1, 5):
        return 0, 0, 0, 0
    if star(x, y, 10.6, 12.3, 6.1):
        return 220, 254, 255, 255
    if star(x, y, 17.3, 7.8, 2.9):
        return 128, 233, 245, 255
    if hypot(x - 17.6, y - 16.4) <= 0.85:
        return 170, 220, 255, 255
    if not tile(x, y, 1.5, 4.7):
        return 101, 159, 246, 255
    t = (x + y) / 48
    return int(31 + 23*t), int(61 + 38*t), int(132 + 56*t), 255


def chunk(kind, data):
    return pack(">I", len(data)) + kind + data + pack(">I", crc32(kind + data))


def png(size):
    samples = 4 if size <= 64 else 2
    grid = [(i + .5) / samples for i in range(samples)]
    pixels = bytearray()
    for y in range(size):
        pixels.append(0)
        for x in range(size):
            sums = [0, 0, 0, 0]
            for sy in grid:
                for sx in grid:
                    r, g, b, a = shade((x + sx)*24/size, (y + sy)*24/size)
                    if a:
                        sums[0] += r
                        sums[1] += g
                        sums[2] += b
                        sums[3] += 1
            covered = sums[3]
            if covered:
                pixels.extend([v // covered for v in sums[:3]])
                pixels.append(round(covered * 255 / samples**2))
            else:
                pixels.extend(bytes(4))
    header = pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) + chunk(b"IDAT", compress(pixels, 9)) + chunk(b"IEND", b"")


def make_icon():
    sizes = (16, 24, 32, 48, 64, 256)
    images = [png(size) for size in sizes]
    directory = bytearray(pack("<HHH", 0, 1, len(sizes)))
    offset = len(directory) + 16*len(sizes)
    for size, image in zip(sizes, images):
        directory.extend(pack("<BBBBHHII", size % 256, size % 256, 0, 0, 1, 32, len(image), offset))
        offset += len(image)
    Path(__file__).with_name("SweepCleaner.ico").write_bytes(directory + b"".join(images))


if __name__ == "__main__":
    make_icon()

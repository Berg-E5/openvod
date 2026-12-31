#!/usr/bin/env python3
"""Configures generated Flutter Android project for production OpenVOD APK builds:
- Sets app label, INTERNET permission, and usesCleartextTraffic=true
- Generates crisp crimson cinema app launcher icons across all mipmap densities (pure stdlib PNG)
"""
import math
import os
import re
import struct
import zlib

APP_DIR = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
APP_NAME = os.environ.get("APP_NAME", "光影点播").strip() or "光影点播"
MANIFEST = os.path.join(APP_DIR, "android", "app", "src", "main", "AndroidManifest.xml")


def patch_manifest() -> None:
    if not os.path.exists(MANIFEST):
        raise FileNotFoundError(f"AndroidManifest.xml not found at {MANIFEST}")
    with open(MANIFEST, "r", encoding="utf-8") as f:
        text = f.read()

    if "android.permission.INTERNET" not in text:
        text = text.replace(
            "<application",
            '    <uses-permission android:name="android.permission.INTERNET"/>\n'
            '    <uses-permission android:name="android.permission.ACCESS_NETWORK_STATE"/>\n'
            "    <application",
            1,
        )

    text = re.sub(r'android:label="[^"]*"', f'android:label="{APP_NAME}"', text, count=1)

    if "android:usesCleartextTraffic" not in text:
        text = text.replace(
            "<application",
            '<application\n        android:usesCleartextTraffic="true"',
            1,
        )

    with open(MANIFEST, "w", encoding="utf-8") as f:
        f.write(text)
    print(f"Patched AndroidManifest.xml with label={APP_NAME!r}")


def _write_png(path: str, width: int, height: int, rgba_rows: list[bytes]) -> None:
    def chunk(tag: bytes, payload: bytes) -> bytes:
        crc = zlib.crc32(tag + payload) & 0xFFFFFFFF
        return struct.pack(">I", len(payload)) + tag + payload + struct.pack(">I", crc)

    raw = b"".join(b"\x00" + row for row in rgba_rows)
    ihdr = struct.pack(">IIBBBBB", width, height, 8, 6, 0, 0, 0)
    png = (
        b"\x89PNG\r\n\x1a\n"
        + chunk(b"IHDR", ihdr)
        + chunk(b"IDAT", zlib.compress(raw, 9))
        + chunk(b"IEND", b"")
    )
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "wb") as f:
        f.write(png)


def _point_in_triangle(px: float, py: float, ax: float, ay: float, bx: float, by: float, cx: float, cy: float) -> bool:
    v0x, v0y = cx - ax, cy - ay
    v1x, v1y = bx - ax, by - ay
    v2x, v2y = px - ax, py - ay
    dot00 = v0x * v0x + v0y * v0y
    dot01 = v0x * v1x + v0y * v1y
    dot02 = v0x * v2x + v0y * v2y
    dot11 = v1x * v1x + v1y * v1y
    dot12 = v1x * v2x + v1y * v2y
    denom = dot00 * dot11 - dot01 * dot01
    if denom == 0:
        return False
    inv = 1.0 / denom
    u = (dot11 * dot02 - dot01 * dot12) * inv
    v = (dot00 * dot12 - dot01 * dot02) * inv
    return u >= 0 and v >= 0 and (u + v) <= 1


def generate_launcher_icons() -> None:
    densities = {
        "mipmap-mdpi": 48,
        "mipmap-hdpi": 72,
        "mipmap-xhdpi": 96,
        "mipmap-xxhdpi": 144,
        "mipmap-xxxhdpi": 192,
    }
    res_dir = os.path.join(APP_DIR, "android", "app", "src", "main", "res")
    for folder, size in densities.items():
        rows: list[bytes] = []
        radius = size * 0.22
        ax, ay = size * 0.37, size * 0.28
        bx, by = size * 0.72, size * 0.50
        cx, cy = size * 0.37, size * 0.72

        for y in range(size):
            row = bytearray(size * 4)
            for x in range(size):
                # Rounded square alpha mask
                dx = max(radius - x, 0.0, x - (size - 1 - radius))
                dy = max(radius - y, 0.0, y - (size - 1 - radius))
                dist = math.hypot(dx, dy)
                if dist > radius + 0.5:
                    alpha = 0
                elif dist > radius - 0.5:
                    alpha = int(255 * max(0.0, min(1.0, radius + 0.5 - dist)))
                else:
                    alpha = 255

                if alpha == 0:
                    continue

                if _point_in_triangle(x + 0.5, y + 0.5, ax, ay, bx, by, cx, cy):
                    r, g, b = 255, 255, 255
                else:
                    t = (x + y) / (2.0 * size)
                    r = int(225 * (1 - t) + 190 * t)
                    g = int(29 * (1 - t) + 18 * t)
                    b = int(72 * (1 - t) + 60 * t)

                off = x * 4
                row[off] = r
                row[off + 1] = g
                row[off + 2] = b
                row[off + 3] = alpha
            rows.append(bytes(row))

        out_path = os.path.join(res_dir, folder, "ic_launcher.png")
        _write_png(out_path, size, size, rows)
    print("Generated OpenVOD crimson launcher icons for all Android densities.")


def patch_gradle_kotlin() -> None:
    """Bump org.jetbrains.kotlin.android in settings.gradle(.kts) to 2.2.0
    so modern AndroidX/Flutter Plus plugins compiled with Kotlin 2.2 build cleanly.
    """
    for fname in ("settings.gradle.kts", "settings.gradle"):
        path = os.path.join(APP_DIR, "android", fname)
        if not os.path.exists(path):
            continue
        with open(path, "r", encoding="utf-8") as f:
            text = f.read()
        updated = re.sub(
            r'(id\(["\']org\.jetbrains\.kotlin\.android["\']\)\s+version\s+["\'])[^"\']+(["\'])',
            r"\g<1>2.2.0\g<2>",
            text,
        )
        updated = re.sub(
            r'(id\s+["\']org\.jetbrains\.kotlin\.android["\']\s+version\s+["\'])[^"\']+(["\'])',
            r"\g<1>2.2.0\g<2>",
            updated,
        )
        if updated != text:
            with open(path, "w", encoding="utf-8") as f:
                f.write(updated)
            print(f"Upgraded org.jetbrains.kotlin.android to 2.2.0 in {fname}")


if __name__ == "__main__":
    patch_manifest()
    patch_gradle_kotlin()
    generate_launcher_icons()

#!/usr/bin/env python3
"""Extract the Material Symbols Ryoport needs beyond the Lithic library."""

import argparse
import json
from pathlib import Path

from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

FONT = "/usr/share/fonts/TTF/MaterialSymbolsSharp[FILL,GRAD,opsz,wght].ttf"

# Only the symbols the Lithic library does not carry; everything else comes
# from its symbols package, drawn at the same weight.
NAMES = """Backup:backup
Cancel:cancel
Cloud:cloud
ContentCut:content_cut
CropSquare:crop_square
DeployedCode:deployed_code
DeveloperBoard:developer_board
Dns:dns
FilterNone:filter_none
HardDrive:hard_drive
Hub:hub
InstallDesktop:install_desktop
KeyboardReturn:keyboard_return
Minimize:minimize
MoreHoriz:more_horiz
Restore:restore
Save:save
ScreenShare:screen_share
SettingsEthernet:settings_ethernet
StopCircle:stop_circle
SwapHoriz:swap_horiz"""


def requested(block: str, fill: int):
    for line in block.splitlines():
        export, material = line.split(":", 1)
        yield export, material, fill


def ligatures(font: TTFont) -> dict[str, str]:
    reverse = {}
    for codepoint, glyph in font.getBestCmap().items():
        if codepoint < 128:
            reverse[glyph] = chr(codepoint)
    result = {}
    for lookup in font["GSUB"].table.LookupList.Lookup:
        for subtable in lookup.SubTable:
            kind = lookup.LookupType
            if kind == 7:
                kind = subtable.ExtensionLookupType
                subtable = subtable.ExtSubTable
            if kind != 4:
                continue
            for first, alternatives in subtable.ligatures.items():
                for ligature in alternatives:
                    glyphs = [first, *ligature.Component]
                    name = "".join(reverse.get(glyph, "") for glyph in glyphs)
                    if name:
                        result[name] = ligature.LigGlyph
    return result


def extract(font_path: str, entries):
    source = TTFont(font_path)
    glyph_for_name = ligatures(source)
    instances = {}
    output = []
    for export, material, fill in entries:
        weight = 400
        axes = (fill, weight)
        if axes not in instances:
            instances[axes] = instantiateVariableFont(
                source,
                {"FILL": fill, "GRAD": 0, "opsz": 24, "wght": weight},
                inplace=False,
                optimize=True,
            )
        font = instances[axes]
        glyph_name = glyph_for_name.get(material)
        if glyph_name is None:
            raise SystemExit(f"Material Symbols has no liga glyph for {material!r}")
        glyph_set = font.getGlyphSet()
        if glyph_name not in glyph_set:
            raise SystemExit(f"Material Symbols has no glyph {glyph_name!r} for {material!r}")
        units = font["head"].unitsPerEm
        pen = SVGPathPen(glyph_set)
        transform = TransformPen(pen, (24 / units, 0, 0, -24 / units, 0, 24))
        glyph_set[glyph_name].draw(transform)
        path = pen.getCommands()
        if not path:
            raise SystemExit(f"Material Symbols glyph {material!r} has no outline")
        output.append({"export": export, "name": material, "fill": fill, "path": path})
    return output


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--font", default=FONT)
    parser.add_argument("--output", type=Path, default=Path(__file__).with_name("manifest.json"))
    args = parser.parse_args()
    entries = list(requested(NAMES, 0))
    manifest = {
        "font": args.font,
        "axes": {"outline": {"FILL": 0, "GRAD": 0, "opsz": 24, "wght": 400}},
        "icons": extract(args.font, entries),
    }
    args.output.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()

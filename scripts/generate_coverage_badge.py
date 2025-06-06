#!/usr/bin/env python3
"""Generate coverage badge from coverage.xml."""
import sys
import xml.etree.ElementTree as ET
from pybadges import badge


def main(xml_path: str = "coverage.xml", output_path: str = "coverage.svg") -> None:
    tree = ET.parse(xml_path)
    root = tree.getroot()
    rate = float(root.get("line-rate", 0))
    percent = int(round(rate * 100))
    if percent >= 85:
        color = "brightgreen"
    elif percent >= 50:
        color = "yellow"
    else:
        color = "red"
    svg = badge(left_text="coverage", right_text=f"{percent}%", right_color=color)
    with open(output_path, "w") as fh:
        fh.write(svg)


if __name__ == "__main__":
    xml = sys.argv[1] if len(sys.argv) > 1 else "coverage.xml"
    out = sys.argv[2] if len(sys.argv) > 2 else "coverage.svg"
    main(xml, out)

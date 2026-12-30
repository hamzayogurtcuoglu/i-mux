#!/usr/bin/env python3
"""Join two of shoot.sh's pictures into one moving SVG for the README.

Usage: demo.py FIRST.svg SECOND.svg > demo.svg

It shows the first, then the second, and starts again. GitHub plays CSS
animations in an <img>; who asks their system for less motion sees the first.
"""
import re
import sys

SECONDS = 11
frames = []
for i, path in enumerate(sys.argv[1:3]):
    with open(path, encoding="utf-8") as f:
        svg = f.read()
    # Each picture embeds only its own characters: the fonts need their own names.
    svg = svg.replace('"Shot"', f'"Shot{i}"').replace("Shot,", f"Shot{i},")
    size = re.search(r'width="(\d+)" height="(\d+)"', svg)
    # A <style> counts for the whole document: tie its other rules to the picture.
    head, style, rest = re.match(r"(.*?)<style>(.*?)</style>(.*)", svg, re.S).groups()
    fonts = "".join(re.findall(r"@font-face\{.*?\}", style, re.S))
    rules = re.sub(r"@font-face\{.*?\}", "", style, flags=re.S)
    rules = re.sub(r"(^|\})\s*([^{}]+)\{", lambda m: m[1] + ",".join(f"#f{i} {s.strip()}" for s in m[2].split(",")) + "{", rules)
    frames.append((fonts + rules, rest.rsplit("</svg>", 1)[0]))
w, h = size.groups()
print(f'<svg xmlns="http://www.w3.org/2000/svg" xml:space="preserve" width="{w}" height="{h}" viewBox="0 0 {w} {h}">')
print("<style>" + "".join(s for s, _ in frames))
print("@keyframes second{0%,43%{opacity:0}46%,97%{opacity:1}100%{opacity:0}}")
print(f"#f1{{opacity:0;animation:second {SECONDS}s linear infinite}}")
print("@media (prefers-reduced-motion:reduce){#f1{animation:none}}</style>")
for i, (_, body) in enumerate(frames):
    print(f'<g id="f{i}">{body}</g>')
print("</svg>")

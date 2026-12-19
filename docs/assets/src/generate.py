#!/usr/bin/env python3
# Run: python3 -m pip install fonttools==4.69.1 && python3 docs/assets/src/generate.py --render
"""Generate outlined README art; --render also captures every SVG with Chrome.

Uses macOS Georgia, Arial Bold and Menlo fonts. No fonts are embedded.
All example inputs come from README.md; displayed derived bits are checked here.
"""
from pathlib import Path
from html import escape
from collections import deque
import argparse
import re
import subprocess
import xml.etree.ElementTree as ET
from fontTools.ttLib import TTFont
from fontTools.pens.svgPathPen import SVGPathPen

ROOT = Path(__file__).resolve().parents[3]
OUT = ROOT / 'docs/assets'
README = (ROOT / 'README.md').read_text()
FONT_DIR = Path('/System/Library/Fonts/Supplemental')
FONTS = {k: TTFont(str(p), fontNumber=0) for k, p in {
    'serif': FONT_DIR / 'Georgia.ttf', 'italic': FONT_DIR / 'Georgia Italic.ttf',
    'bold': FONT_DIR / 'Arial Bold.ttf', 'mono': Path('/System/Library/Fonts/Menlo.ttc'),
}.items()}
PALETTES = {
    'light': dict(bg='#fcfcfa', ink='#171b1c', muted='#596160', border='#d1d6d3', grid='#eaecea', accent='#237568'),
    'dark': dict(bg='#141918', ink='#f0f1eb', muted='#a9b4af', border='#394440', grid='#232c28', accent='#80cbb7'),
}


def examples():
    keys = ['app', 'apple', 'apply', 'applesauce']
    assert all(f'"{k}"' in README for k in keys)
    root = {'end': False, 'children': {}}
    for key in keys:
        node = root
        for ch in key:
            node = node['children'].setdefault(ch, {'end': False, 'children': {}})
        node['end'] = True
    def compress(node, prefix=''):
        result = {'prefix': prefix, 'end': node['end'], 'children': []}
        for label, child in sorted(node['children'].items()):
            while not child['end'] and len(child['children']) == 1:
                ch, child = next(iter(child['children'].items()))
                label += ch
            result['children'].append((label, compress(child, prefix + label)))
        return result
    tree = compress(root)
    queue, nodes = deque([tree]), []
    while queue:
        node = queue.popleft()
        node['index'] = len(nodes)
        nodes.append(node)
        queue.extend(child for _, child in node['children'])
    groups = ['1' * len(n['children']) + '0' for n in nodes]
    bits = ''.join(groups)
    assert bits.count('1') == len(nodes) - 1
    assert bits.count('0') == len(nodes)
    assert sorted(n['prefix'] for n in nodes if n['end']) == sorted(keys)
    # Decode LOUDS degrees and reconstruct every child index independently.
    degrees = [len(group) for group in bits.split('0')[:-1]]
    next_child = 1
    for node, degree in zip(nodes, degrees):
        assert [child['index'] for _, child in node['children']] == list(range(next_child, next_child + degree))
        next_child += degree
    assert next_child == len(nodes)
    literal = re.search(r'eliasfano.New\(\[\]uint64\{([^}]+)\}', README).group(1)
    def integer(token):
        parts = token.strip().split('<<')
        return int(parts[0]) if len(parts) == 1 else int(parts[0]) << int(parts[1])
    values = [integer(token) for token in literal.split(',')]
    width = max(0, (values[-1] // len(values)).bit_length() - 1)
    lows = [v & ((1 << width) - 1) for v in values]
    highs = [v >> width for v in values]
    positions = [i + high for i, high in enumerate(highs)]
    unary = [int(p in positions) for p in range(len(values) + highs[-1] + 1)]
    selected = [p for p, bit in enumerate(unary) if bit]
    assert [((p - i) << width) | lows[i] for i, p in enumerate(selected)] == values
    packed = sum(low << (i * width) for i, low in enumerate(lows))
    assert [(packed >> (i * width)) & ((1 << width) - 1) for i in range(len(values))] == lows
    return nodes, groups, values, width, lows, highs, unary

NODES, GROUPS, VALUES, WIDTH, LOWS, HIGHS, UNARY = examples()


class Card:
    def __init__(self, width, height, theme, title):
        self.w, self.h, self.p, self.title = width, height, PALETTES[theme], title
        self.defs, self.body, self.glyphs = [], [], {}
        self.rect(.5, .5, width - 1, height - 1, 'bg', 'border', 16)
        self.defs.append(f'<clipPath id="card"><rect x="1" y="1" width="{width-2}" height="{height-2}" rx="15"/></clipPath>')
        self.body.append('<g clip-path="url(#card)">')
        for x in range(64, width, 64): self.line(x, 0, x, height, 'grid')
        for y in range(64, height, 64): self.line(0, y, width, y, 'grid')
        self.body.append('</g>')
    def rect(self, x, y, w, h, fill='bg', stroke='border', radius=8):
        self.body.append(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{radius}" fill="{self.p[fill]}" stroke="{self.p[stroke]}"/>')
    def line(self, x, y, xx, yy, color='border', width=1):
        self.body.append(f'<path d="M{x} {y}L{xx} {yy}" fill="none" stroke="{self.p[color]}" stroke-width="{width}"/>')
    def circle(self, x, y, radius, fill='bg', stroke='ink', width=1.5):
        self.body.append(f'<circle cx="{x}" cy="{y}" r="{radius}" fill="{self.p[fill]}" stroke="{self.p[stroke]}" stroke-width="{width}"/>')
    def measure(self, text, size, font):
        f = FONTS[font]
        return sum(f['hmtx'][f.getBestCmap()[ord(c)]][0] for c in text) * size / f['head'].unitsPerEm
    def text(self, text, x, y, size=18, font='mono', color='ink', anchor='start'):
        f = FONTS[font]
        width = self.measure(text, size, font)
        if anchor == 'middle': x -= width / 2
        if anchor == 'end': x -= width
        assert x >= 0 and x + width <= self.w, (text, x, width)
        scale = size / f['head'].unitsPerEm
        for ch in text:
            name = f.getBestCmap()[ord(ch)]
            key = (font, name)
            if key not in self.glyphs:
                gid = f'g{len(self.glyphs)}'
                pen = SVGPathPen(f.getGlyphSet())
                f.getGlyphSet()[name].draw(pen)
                self.defs.append(f'<path id="{gid}" d="{pen.getCommands()}"/>')
                self.glyphs[key] = gid
            self.body.append(f'<use href="#{self.glyphs[key]}" transform="translate({x:.3f} {y}) scale({scale:.6f} {-scale:.6f})" fill="{self.p[color]}"/>')
            x += f['hmtx'][name][0] * scale
    def mark(self, x, y, scale=1):
        # A tiny branching bit trie: hollow zero, filled one. No bar motif.
        for xx, yy in [(x-12*scale, y+15*scale), (x+12*scale, y+15*scale)]:
            self.line(x, y, xx, yy, 'accent', 2*scale)
        self.circle(x, y, 4*scale, 'bg', 'ink')
        self.circle(x-12*scale, y+15*scale, 4*scale, 'bg', 'ink')
        self.circle(x+12*scale, y+15*scale, 4*scale, 'accent', 'accent')
    def save(self, name):
        title = escape(self.title, quote=True)
        svg = f'<svg xmlns="http://www.w3.org/2000/svg" width="{self.w}" height="{self.h}" viewBox="0 0 {self.w} {self.h}" role="img" aria-label="{title}"><title>{title}</title><defs>{"".join(self.defs)}</defs>{"".join(self.body)}</svg>\n'
        path = OUT / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(svg)
        assert '<text' not in svg and '<image' not in svg
        ET.fromstring(svg)
        return path


def hero(theme):
    c = Card(1200, 540, theme, 'fbr-collections: compact data structures in pure Go, one module each. MARISA trie, Elias-Fano. No cgo. MIT.')
    width = c.measure('fbr-collections', 76, 'bold')
    x = (1200-width-82)/2
    c.mark(x+22, 118, 1.5)
    c.text('fbr-collections', x+82, 163, 76, 'bold')
    c.text('Compact data structures in pure Go,', 600, 251, 43, 'serif', anchor='middle')
    c.text('one module each.', 600, 305, 43, 'italic', anchor='middle')
    c.text('Tries and integer sequences, in a fraction of the space. No cgo.', 600, 365, 25, 'serif', 'muted', 'middle')
    c.line(552, 398, 648, 398, 'ink', 2)
    chips = ['MARISA trie', 'Elias-Fano', 'pure Go', 'MIT']
    widths = [c.measure(t, 17, 'mono') + 36 for t in chips]
    x = (1200-sum(widths)-14*(len(chips)-1))/2
    for t, w in zip(chips, widths):
        c.rect(x, 428, w, 42, radius=21)
        c.text(t, x+w/2, 455, 17, color='muted', anchor='middle')
        x += w+14
    return c.save(f'banner-hero-{theme}.svg')

SECTIONS = [('marisa', 'marisa', 'pkg/marisa'), ('eliasfano', 'eliasfano', 'pkg/eliasfano'), ('development', 'Development', 'build & test'), ('license', 'License', 'MIT')]

def section(slug, title, kicker, theme):
    c = Card(960, 168, theme, f'{title}: fbr-collections / {kicker}')
    label = f'fbr-collections  /  {kicker}'
    width = c.measure(label, 16, 'mono')
    c.mark((960-width-45)/2+10, 40, .7)
    c.text(label, (960-width-45)/2+45, 55, 16, color='muted')
    c.text(title, 480, 129, 52, 'italic', anchor='middle')
    return c.save(f'section-{slug}-{theme}.svg')


def marisa(theme):
    desc = 'Patricia trie for app, apple, apply and applesauce; apple lookup highlighted. Breadth-first node groups: ' + ' '.join(GROUPS) + '. Tree only; storage root sentinel omitted. Double rings mark key endings.'
    c = Card(960, 600, theme, desc)
    c.text('marisa  /  compressed edges, breadth-first bits', 40, 47, 16, color='muted')
    c.text('A dictionary, spelled in bits.', 40, 104, 38, 'italic')
    c.text('Keys: app · apple · apply · applesauce', 40, 146, 17)
    positions = {'': (110, 213), 'app': (285, 213), 'appl': (465, 213), 'apple': (655, 213), 'apply': (655, 329), 'applesauce': (845, 213)}
    # Highlight exact lookup apple; descendants remain unhighlighted.
    highlighted = {'', 'app', 'appl', 'apple'}
    for node in NODES:
        x, y = positions[node['prefix']]
        for edge, child in node['children']:
            xx, yy = positions[child['prefix']]
            color = 'accent' if child['prefix'] in highlighted else 'muted'
            c.line(x, y, xx, yy, color, 3 if color == 'accent' else 1.5)
            c.text(edge, (x+xx)/2, (y+yy)/2-16, 19, color=color, anchor='middle')
    for node in NODES:
        x, y = positions[node['prefix']]
        color = 'accent' if node['prefix'] in highlighted else 'ink'
        c.circle(x, y, 18, stroke=color)
        if node['end']: c.circle(x, y, 14, stroke=color)
        c.text(str(node['index']), x, y+5, 14, color=color, anchor='middle')
        c.text(node['prefix'] or 'root', x, y+43, 14, color='muted', anchor='middle')
    c.text('LOUDS / one group per node, in breadth-first order', 40, 407, 16, color='muted')
    x = 40
    for node, bits in zip(NODES, GROUPS):
        w = len(bits)*26+28
        c.rect(x, 429, w, 47)
        c.text(bits, x+w/2, 460, 23, anchor='middle')
        c.text(str(node['index']), x+w/2, 499, 14, color='muted', anchor='middle')
        x += w+16
    c.text('1 per child, then 0. Double ring = key ending.', 40, 540, 16)
    c.text('Tree topology only; storage root sentinel omitted. Green path: apple.', 40, 574, 14, color='muted')
    return c.save(f'diagram-marisa-{theme}.svg')


def eliasfano(theme):
    bitstring = ''.join(map(str, UNARY))
    desc = f'Elias-Fano for README values 3, 3, 9, 40, 1 << 40. Low width {WIDTH}; highs {HIGHS}; lows {LOWS}. Unary high bits, positions left to right: {bitstring}. Final zero is the bucket terminator.'
    c = Card(960, 730, theme, desc)
    c.text('eliasfano  /  packed lows, unary highs', 40, 47, 16, color='muted')
    c.text('Split the values. Keep the order.', 40, 104, 38, 'italic')
    c.text(f'README sequence · low width = floor(log2(max / n)) = {WIDTH}', 40, 148, 16, color='muted')
    for text, x in [('value', 40), ('high', 213), (f'low / {WIDTH} bits, most significant first', 300)]:
        c.text(text, x, 196, 15, color='muted')
    c.line(40, 210, 920, 210)
    for i, (v, high, low) in enumerate(zip(VALUES, HIGHS, LOWS)):
        y = 246+i*43
        c.text('1 << 40' if v == 1 << 40 else str(v), 40, y, 19)
        c.text(str(high), 230, y, 19, color='accent', anchor='middle')
        c.text(format(low, f'0{WIDTH}b'), 300, y, 17)
    c.text('Low-bits array: concatenate these fixed-width fields in row order.', 40, 463, 15, color='muted')
    c.text('High-bits array / set bit i + (value >> low width)', 40, 510, 16)
    for p, bit in enumerate(UNARY):
        x = 40+p*53
        c.rect(x, 533, 43, 44, 'accent' if bit else 'bg', 'accent' if bit else 'border', 7)
        c.text(str(bit), x+21.5, 563, 22, color='bg' if bit else 'muted', anchor='middle')
        c.text(str(p), x+21.5, 603, 13, color='muted', anchor='middle')
    c.text('Bit positions increase left to right; the final zero closes the last bucket.', 40, 641, 14, color='muted')
    c.text('Get(i) = ((select1(i) - i) << low width) | low[i]', 40, 686, 18)
    return c.save(f'diagram-eliasfano-{theme}.svg')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--render', action='store_true')
    parser.add_argument('--check', action='store_true', help='check diagram arithmetic without writing assets')
    args = parser.parse_args()
    print('Checked: Patricia compression, LOUDS degrees and child indices; Elias-Fano low packing and select reconstruction.')
    if args.check: return
    paths = []
    for theme in PALETTES:
        paths.append(hero(theme))
        paths.extend(section(*s, theme) for s in SECTIONS)
        paths.extend([marisa(theme), eliasfano(theme)])
    c = Card(80, 80, 'light', 'fbr-collections mark: a branching bit trie, with hollow zero and filled one.')
    c.mark(40, 27, 1.4)
    paths.append(c.save('brand/mark.svg'))
    if args.render:
        chrome = '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
        previews = OUT / 'previews'
        previews.mkdir(exist_ok=True)
        for path in paths:
            svg = ET.parse(path).getroot()
            target = previews / f'{path.stem}.png'
            subprocess.run([chrome, '--headless=new', '--disable-gpu', '--hide-scrollbars',
                            '--no-first-run', '--no-default-browser-check', '--force-device-scale-factor=1',
                            f'--screenshot={target}', f'--window-size={svg.attrib["width"]},{svg.attrib["height"]}',
                            path.as_uri()], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
        print(f'Rendered {len(paths)} PNGs into {previews}')
    print(f'Generated {len(paths)} outlined SVGs.')

if __name__ == '__main__': main()

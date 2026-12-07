#!/usr/bin/env python3
"""Anonymizes an export of Tenetmap in place before it goes into the repository (examples/update-tenetmap.sh).

- People: the names in `git config user.name` (the maintainer who runs it, whole name and each part) and the lines
  `Name = role` of examples/anonymize.local (kept out of git) become their role, by default "właściciel" for the
  maintainer. Names of agents stay.
- Home directories: ~/dir and /home/user/dir become a general description of the folder; the paths of Tenetmap's own
  configuration (~/.config/tenetmap, ~/.local/bin), which the documentation names, stay.

Usage: anonymize.py DIR. It rewrites the text files of DIR and checks that project.json stays valid JSON."""
import json
import os
import re
import subprocess
import sys

FOLDERS = {
    'tenetmap-views': '‹laboratorium widoków, poza repozytorium›',
    'tenetmap-backups': '‹katalog kopii zapasowych›',
    'tenetmap-lab': '‹katalog roboczy poza repozytorium›',
    'tenetmap-audit': '‹katalog roboczy poza repozytorium›',
    'crease': '‹repozytorium projektu Crease›',
    'mapaprojektu': '‹repozytorium Tenetmap›',
}
KEEP = ('.config', '.local')
HOME = re.compile(r'(?:~|/home/[A-Za-z0-9._-]+)/([A-Za-z0-9._-]+)')


def people(root):
    pairs = []
    try:
        name = subprocess.run(['git', 'config', 'user.name'], capture_output=True, text=True, check=False).stdout.strip()
    except OSError:
        name = ''
    if name:
        pairs.append((name, 'właściciel'))
        pairs += [(part, 'właściciel') for part in name.split() if len(part) > 2]
    local = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'anonymize.local')
    if os.path.exists(local):
        for line in open(local, encoding='utf-8'):
            if '=' in line and not line.lstrip().startswith('#'):
                who, role = (s.strip() for s in line.split('=', 1))
                if who and role:
                    pairs.append((who, role))
    # Longer names first, so the whole name goes before its parts; whole words only, so a module path
    # (github.com/<login>/tenetmap) in lower case stays as it is.
    return sorted(set(pairs), key=lambda p: -len(p[0]))


def home(match):
    folder = match.group(1)
    if folder in KEEP:
        return match.group(0)
    return FOLDERS.get(folder, '‹katalog domowy›' if folder.startswith('.') else '‹katalog poza repozytorium›')


def main(root):
    names = people(root)
    changed = 0
    for base, _, files in os.walk(root):
        for f in files:
            path = os.path.join(base, f)
            if not f.endswith(('.md', '.json')):
                continue
            text = open(path, encoding='utf-8').read()
            new = HOME.sub(home, text)
            for who, role in names:
                new = re.sub(r'(?<![\w-])' + re.escape(who) + r'(?![\w-])', role, new)
            if new != text:
                open(path, 'w', encoding='utf-8').write(new)
                changed += 1
    json.load(open(os.path.join(root, 'project.json'), encoding='utf-8'))
    print(f'Anonymized {changed} files in {root}.')


if __name__ == '__main__':
    main(sys.argv[1])

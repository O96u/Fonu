"""Render the small Markdown subset used for fnOS store metadata."""
import html
import re
import sys
from pathlib import Path


def description(markdown):
    lines = []
    for line in markdown.splitlines():
        line = line.strip()
        if not line:
            continue
        bullet = line.startswith('- ')
        if bullet:
            line = line[2:]
        lines.append(('• ' if bullet else '') + html.escape(line, quote=False))
    if not lines:
        raise ValueError('Empty application description')
    return '<br />'.join(lines)


def summary(markdown):
    lines = []
    for line in markdown.splitlines():
        line = line.strip()
        if not line or line.startswith('#'):
            if lines:
                break
            continue
        lines.append(line)
    text = ' '.join(lines)
    text = re.sub(r'\[([^\[\]]+)\]\([^\n)]*\)', r'\1', text)
    text = text.replace('**', '').replace('`', '')
    if not text.strip():
        raise ValueError('Missing release summary')
    return text


def render(manifest, desc, changelog):
    for field, token, value in (
        ('desc', '@DESCRIPTION@', desc),
        ('changelog', '@CHANGELOG@', changelog),
    ):
        marker = f'{field}={token}'
        if manifest.splitlines().count(marker) != 1 or not value.strip() or '\n' in value or '\r' in value:
            raise ValueError(f'Invalid manifest field: {field}')
        manifest = manifest.replace(marker, f'{field}={value}', 1)
    return manifest


def main():
    manifest, desc_file, notes_file = map(Path, sys.argv[1:4])
    desc = description(desc_file.read_text(encoding='utf-8'))
    if notes_file.exists():
        changelog = summary(notes_file.read_text(encoding='utf-8'))
    else:
        changelog = '本地或开发测试构建，尚无正式版本更新说明。'
        print(f'WARNING: missing release notes: {notes_file}', file=sys.stderr)
    result = render(manifest.read_text(encoding='utf-8'), desc, changelog)
    manifest.write_text(result, encoding='utf-8')


if __name__ == '__main__':
    main()

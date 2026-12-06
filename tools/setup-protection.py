"""Fetch pinned build-only protection tools. No tool or recovery map is shipped."""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import time
import urllib.error
import urllib.request
import zipfile

ROOT = Path(__file__).resolve().parents[1]


def download(item):
    urls = [item['url']]
    central = 'https://repo.maven.apache.org/maven2/'
    if item['url'].startswith(central):
        urls.append('https://maven-central.storage-download.googleapis.com/maven2/' + item['url'][len(central):])
    for attempt in range(3):
        for url in urls:
            try:
                request = urllib.request.Request(url, headers={'User-Agent': 'AGL-Apps-build/1.0'})
                with urllib.request.urlopen(request, timeout=60) as response:
                    data = response.read()
            except urllib.error.HTTPError as error:
                if error.code not in (403, 408, 429, 500, 502, 503, 504):
                    raise
                failure = error
                continue
            except (urllib.error.URLError, TimeoutError) as error:
                failure = error
                continue
            if hashlib.sha256(data).hexdigest() != item['sha256']:
                raise RuntimeError('Protection tool checksum mismatch: ' + item['filename'])
            return data
        if attempt < 2:
            time.sleep(2 ** attempt)
    raise RuntimeError('Cannot download protection tool: ' + item['filename']) from failure


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', type=Path, default=ROOT/'build/protection-tools')
    args = parser.parse_args()
    output = args.output.resolve()
    lock = json.loads((ROOT/'tools/protection-tools.json').read_text())
    library = output / ('proguard-' + lock['proguard_version']) / 'lib'
    library.mkdir(parents=True, exist_ok=True)
    filenames = []
    for item in lock['maven_jars']:
        target = library/item['filename']
        if not target.is_file():
            target.write_bytes(download(item))
        elif hashlib.sha256(target.read_bytes()).hexdigest() != item['sha256']:
            raise RuntimeError('Existing protection tool checksum mismatch: ' + str(target))
        filenames.append(item['filename'])
    lines = ['Manifest-Version: 1.0', 'Main-Class: proguard.ProGuard', 'Class-Path: ' + ' '.join(filenames), '']
    wrapped = []
    for line in lines:
        while len(line) > 70:
            wrapped.append(line[:70])
            line = ' ' + line[70:]
        wrapped.append(line)
    with zipfile.ZipFile(library/'proguard.jar', 'w') as archive:
        archive.writestr(zipfile.ZipInfo('META-INF/MANIFEST.MF', (2026, 1, 1, 0, 0, 0)), '\r\n'.join(wrapped)+'\r\n')
    print('PROGUARD_JAR=' + str(library/'proguard.jar'))


if __name__ == '__main__':
    main()

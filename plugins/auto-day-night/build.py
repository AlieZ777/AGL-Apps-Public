"""Build the managed plugin with externally supplied, pinned firmware inputs."""
import argparse
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parent


def build(args):
    output = args.output.absolute()
    if output.exists() or output.is_symlink():
        raise FileExistsError('Output must be a new directory')
    provenance = json.loads((ROOT / 'UPSTREAM.json').read_text())
    manifest = json.loads((ROOT / 'manifest.json').read_text())
    tool = args.proguard_jar or os.environ.get('PROGUARD_JAR')
    if not tool:
        raise ValueError('Protected build requires --proguard-jar or PROGUARD_JAR')
    tool = Path(tool).resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix='managed-daynight-') as temporary:
        work = Path(temporary)
        upstream = work / 'upstream'
        shutil.copytree(ROOT / 'upstream', upstream, ignore=shutil.ignore_patterns('__pycache__', '*.pyc'))
        runtime = work / 'runtime'
        runtime.mkdir()
        for version in ('2995', '3001'):
            spec = json.loads((upstream / 'source' / version / 'inputs.json').read_text())
            for item in spec['files'].values():
                source = args.inputs / version / item['path']
                if hashlib.sha256(source.read_bytes()).hexdigest() != item['sha256']:
                    raise ValueError('Firmware input mismatch: ' + str(source))
                shutil.copy2(source, upstream / 'source' / version / item['path'])
            built = work / ('built-' + version)
            subprocess.run(['python3', str(upstream / 'attach/build.py'), '--version', version,
                            '--jdk', str(args.jdk), '--proguard-jar', str(tool), '--output', str(built)], check=True)
            folder = runtime / 'bin' / version
            folder.mkdir(parents=True)
            shutil.copy2(built / 'daynight-patch', folder / 'daynight-patch')
            (folder / 'daynight-patch').chmod(0o755)
        subprocess.run(['go', 'build', '-trimpath', '-buildvcs=false', '-ldflags=-s -w',
                        '-o', str(runtime / 'bin/daynight-manager'), '.'], cwd=ROOT / 'manager',
                       env=dict(os.environ, CGO_ENABLED='0', GOOS='linux', GOARCH='arm64'), check=True)
        sys.path.insert(0, str(upstream / 'attach'))
        from protection_checks import verify_elf
        for binary in (runtime / 'bin').rglob('*'):
            if binary.is_file():
                verify_elf(binary.read_bytes())
        for name in ('manifest.json', 'firmware.json', 'run.sh', 'cleanup.sh', 'README.md'):
            shutil.copy2(ROOT / name, runtime / name)
        for name in ('LICENSE', 'THIRD_PARTY_NOTICES.txt'):
            shutil.copy2(ROOT / 'upstream' / name, runtime / name)
        metadata = {
            'plugin': manifest['id'], 'version': manifest['version'],
            'upstream_commit': provenance['commit'], 'upstream_branch': provenance['branch'],
            'supported_system_versions': manifest['supported_system_versions'],
            'protection': {'go_trimpath': True, 'go_ldflags': '-s -w', 'java': 'proguard',
                           'java_debug_attributes_removed': True},
            'files': {p.relative_to(runtime).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest()
                      for p in sorted(runtime.rglob('*')) if p.is_file()},
        }
        (runtime / 'build.json').write_text(json.dumps(metadata, ensure_ascii=False, indent=2) + '\n')
        archive = io.BytesIO()
        with gzip.GzipFile(filename='', fileobj=archive, mode='wb', mtime=0) as compressed:
            with tarfile.open(fileobj=compressed, mode='w', format=tarfile.USTAR_FORMAT) as tar:
                for path in sorted(runtime.rglob('*')):
                    if not path.is_file():
                        continue
                    content = path.read_bytes()
                    name = path.relative_to(runtime).as_posix()
                    info = tarfile.TarInfo(name)
                    info.size = len(content)
                    info.mode = 0o755 if name.startswith('bin/') or name.endswith('.sh') else 0o644
                    tar.addfile(info, io.BytesIO(content))
        output.mkdir(parents=True)
        shutil.copytree(runtime, output / 'runtime')
        name = manifest['id'] + '-' + manifest['version'] + '.tar.gz'
        data = archive.getvalue()
        (output / name).write_bytes(data)
        digest = hashlib.sha256(data).hexdigest()
        (output / (name + '.sha256')).write_text(digest + '  ' + name + '\n')
        print(json.dumps({'package': str(output / name), 'sha256': digest}, indent=2))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--inputs', type=Path, required=True, help='Upstream source/ directory with original firmware JARs')
    parser.add_argument('--jdk', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--proguard-jar', type=Path)
    build(parser.parse_args())

"""Check historical Mihomo artifact and offline prerequisites without running them."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess as sp

root = Path(__file__).resolve().parents[3] / 'standalone'
# Recorded in 2e2c37a:RESUME.md and 2e2c37a:standalone/versions.lock.
revision = 'af0c8cd6fe314e01cad8bb6bfbe3df717262a1a0'
artifact = '1f58dbdc00ad84d96475368d2ccdce1f031f6617b939bd40cf72acb230ee6a00'
license_sha = '3972dc9744f6499f0f9b2dbf76696f2ae7ad8af9b23dde66d6af86c9dfb36986'
hev_revision = 'b6a06542a08ab274074513228b8cb59bb03411eb'
magitrickle_revision = '31369ee4d5101b76d2440b26830709feba3b297c'


def output(directory, *args):
    return sp.check_output(args, cwd=directory, text=True).strip()


def require(condition, detail):
    if not condition:
        raise ValueError(detail)


def check_mihomo(base):
    pin = dict(line.split('=', 1) for line in (base/'versions.lock').read_text().splitlines()
               if line.startswith('mihomo'))
    require(pin.get('mihomo') == revision and pin.get('mihomo-tag') == 'v1.19.35'
            and pin.get('mihomo-go') == '1.26.4', 'Mihomo lock changed')
    for path, digest in [('module/bin/mihomo', artifact), ('module/licenses/Mihomo-LICENSE', license_sha)]:
        with (base/path).open('rb') as f:
            require(hashlib.file_digest(f, 'sha256').hexdigest() == digest, 'Unexpected '+path)
    lines = output(base, 'go', 'version', '-m', 'module/bin/mihomo').splitlines()
    require(lines[0].endswith(': go1.26.4'), 'Unexpected Go version')
    records = {tuple(line.split()) for line in lines[1:]}
    require(('path', 'github.com/metacubex/mihomo') in records, 'Unexpected module')
    for setting in ['GOARCH=arm64', 'GOOS=android', 'CGO_ENABLED=0', '-tags=with_gvisor', '-trimpath=true']:
        require(('build', setting) in records, 'Missing '+setting)
    print('Mihomo v1.19.35 matches 2e2c37a, including license and ARM64 build settings')


def check_sources(base):
    hev = base/'upstream/hev-socks5-tunnel'
    magi = base/'upstream/magitrickle'
    missing = []
    for path, pin in [(hev, hev_revision), (magi, magitrickle_revision),
                      (base/'upstream/mihomo', revision)]:
        if output(path, 'git', 'rev-parse', 'HEAD') != pin:
            missing.append(path.name+' source '+pin)
    for path in ['src/core', 'third-part/hev-task-system', 'third-part/lwip', 'third-part/yaml']:
        record = output(hev, 'git', 'ls-tree', hev_revision, path).split()
        require(record[:2] == ['160000', 'commit'], 'Unexpected HEV tree')
        child = hev/path
        if not (child/'.git').exists() or output(child, 'git', 'rev-parse', 'HEAD') != record[2]:
            missing.append('HEV '+path+' '+record[2])
    # Inspect the cache only. No go get, checkout or toolchain downloads.
    backend = magi/'src/backend'
    cache = Path(output(backend, 'go', 'env', 'GOMODCACHE'))
    for item in json.loads(output(backend, 'go', 'mod', 'edit', '-json'))['Require']:
        module, version = item['Path'], item['Version']
        escaped = ''.join('!'+c.lower() if c.isupper() else c for c in module)
        directory = cache/(escaped+'@'+version)
        archive = cache/'cache/download'/escaped/'@v'/(version+'.zip')
        if not directory.is_dir() and not archive.is_file():
            missing.append('MagiTrickle '+module+'@'+version)
    return missing


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--sources', action='store_true')
    args = parser.parse_args()
    check_mihomo(root)
    if args.sources:
        missing = check_sources(root)
        for item in missing:
            print('Missing or mismatched:', item)
        if missing:
            raise SystemExit(2)

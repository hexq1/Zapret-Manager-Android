"""Package the pinned official resolver cache; never fetch while building."""
import hashlib
import json
from pathlib import Path
import shutil

NAMES=('public-resolvers','relays','odoh-servers','odoh-relays')
def prepare_catalog(resources,licenses):
    root=Path(__file__).resolve().parent.parent/'dnscrypt/resolvers'
    meta=json.loads((root/'SOURCE.json').read_text())
    if meta['Repository']!='https://github.com/DNSCrypt/dnscrypt-resolvers':
        raise ValueError('Unexpected resolver source')
    expected={n+ext for n in NAMES for ext in ('.md','.md.minisig')}|{'LICENSE','minisign.pub'}
    if set(meta['Files'])!=expected:raise ValueError('Unexpected resolver files')
    target=resources/'catalog';target.mkdir()
    for name,digest in meta['Files'].items():
        source=root/name
        if source.is_symlink() or hashlib.sha256(source.read_bytes()).hexdigest()!=digest:
            raise ValueError('Resolver snapshot changed: '+name)
        shutil.copyfile(source,target/name)
    shutil.copyfile(root/'SOURCE.json',target/'SOURCE.json')
    shutil.copyfile(root/'LICENSE',licenses/'dnscrypt-resolvers-LICENSE')
    config='listen_addresses = []\nnetprobe_timeout = 0\nipv4_servers = true\nipv6_servers = true\ndnscrypt_servers = true\ndoh_servers = true\nodoh_servers = true\nrequire_dnssec = false\nrequire_nolog = false\nrequire_nofilter = false\n'
    for name in NAMES:
        config+=f"\n[sources.'{name}']\nurls = []\ncache_file = 'catalog/{name}.md'\nminisign_key = '{meta['MinisignKey']}'\nrefresh_delay = 72\nprefix = ''\n"
    (resources/'catalog.toml').write_text(config)

"""Generate two independent DNS packages, each with a private runtime root."""
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess as sp
import sys
from catalog_data import prepare_catalog

here=Path(__file__).resolve().parent
repo=here.parents[2]
module=repo/'standalone/module'


def original(name):
    return sp.check_output(['git','-C',repo,'show','63ab4dd:standalone/module/lib/'+name],text=True)


def doh(res,page):
    raw=(Path.home()/'.cache/zm-upstream/Zapret-Manager/ZapretManager_LuCI.sh').read_bytes()
    if hashlib.sha1(b'blob '+str(len(raw)).encode()+b'\0'+raw).hexdigest()!='0435e4d3b6e27c27f855cb211fd148aa26638ac7':
        raise ValueError('Expected StressOzz 5.153')
    lines=raw.decode().splitlines(True)
    def take(*ranges):
        return ''.join(''.join(lines[a-1:b]) for a,b in ranges)
    parts=take((58385,58435),(58442,58462),(58488,58490))
    urls=dict(re.findall(r"id: '([a-z0-9_]+)'.*?url: '([^']+)'",parts))
    shell=take((6659,6698),(35113,35131))
    for key,url in urls.items():
        cmd=shell+'\n_doh_url_of "$1"\n_doh_boot_of "$1"\n'
        values=sp.check_output(['sh','-c',cmd,'dns',key],text=True).splitlines()
        if values[0]!=url:
            raise ValueError(key)
        if len(values)>1 and values[1] not in parts.replace(', ', ','):
            raise ValueError('bootstrap '+key)
    if len(urls)!=31:
        raise ValueError(len(urls))
    excluded={key for key,url in urls.items() if 'yandex' in (key+' '+url).lower()}
    urls={key:url for key,url in urls.items() if key not in excluded}
    parts='\n'.join(line for line in parts.splitlines() if not any("id: '"+key+"'" in line for key in excluded) and not re.search(r'^\s*yandex:',line))
    parts=parts.replace("'dns4eu', 'yandex'", "'dns4eu'").replace(' и Яндекса','')
    if re.search(r'yandex|яндекс|77[.]88[.]',parts,re.I):
        raise ValueError('Excluded built-in DNS references remain')
    (res/'providers.json').write_text(json.dumps(urls))
    return page.replace('/* PROVIDERS */',parts)


def build(tool,out,android):
    out.mkdir(parents=True)
    for name in ('resources','bin','lib','licenses'):
        (out/name).mkdir()
    res=out/'resources'
    if tool=='dnscrypt': prepare_catalog(res,out/'licenses')
    page=(here.parent/tool/'page.js').read_text()
    config=original('dnscrypt-manager.sh').split('dnscrypt_private_mode()')[0]
    if tool=='doh':
        page=doh(res,page)
        config=config.replace(':5354',':5053').replace('dnscrypt_servers = true','dnscrypt_servers = false')
    for name in ('StressOzz-LICENSE','StressOzz-NOTICE'):
        shutil.copyfile(module/'licenses'/name,out/'licenses'/name)
    # Reviewed licenses for the unchanged official binary, including MPL sources
    # notice and resolver attribution. Missing audit material fails the build.
    audit=here/'redist'
    if not (audit/'DEPENDENCIES.json').is_file():
        raise ValueError('DNS engine license audit required')
    for path in audit.rglob('*'):
        if path.is_file():
            target=out/'licenses'/path.relative_to(audit)
            target.parent.mkdir(parents=True,exist_ok=True)
            shutil.copyfile(path,target)
    (res/'page.js').write_text(page.replace('/* DNS CHECK */',(here/'probe.js').read_text()))
    network=sp.check_output(['go','list','-m','-f','{{.Dir}}','golang.org/x/net'],cwd=here,text=True).strip()
    shutil.copyfile(Path(network)/'LICENSE',out/'licenses/x-net')
    (res/'config.sh').write_text(config)
    shutil.copyfile(here/'engine.sh',res/'engine.sh')
    shutil.copyfile(module/'licenses/DNSCrypt-Proxy-LICENSE',out/'licenses/DNSCrypt-Proxy-LICENSE')
    dep=sp.check_output(['go','list','-m','-f','{{.Dir}}','github.com/ameshkov/dnsstamps'],cwd=here,text=True).strip()
    shutil.copyfile(Path(dep)/'LICENSE',out/'licenses/dnsstamps')
    for name in ('process.sh','root-compat.sh'):
        (out/'lib'/name).write_text(original(name))
    env=dict(os.environ,CGO_ENABLED='0',GOPROXY='off')
    if android:
        env.update(GOOS='android',GOARCH='arm64')
        for name,expected in [('dnscrypt-proxy','9cf93a97ed1e1131996ccc7a8c27cb254e2765bf6a478fce1fa98493078268b7'),
                              ('zm-launch','2e77ad50f6282cda419948132c5b9a2d9f8570a32ae69e37d9fcca4e4ebb01e0')]:
            src=module/'bin'/name
            if hashlib.sha256(src.read_bytes()).hexdigest()!=expected:
                raise ValueError(name)
            shutil.copy(src,out/'bin'/name)
    else:
        # No Linux daemon in the offline cache. Only configuration RPCs run.
        (out/'lib/root-compat.sh').write_text('root_compat_detect(){ BB=/bin/false; }\n')
    sp.run(['go','build','-buildvcs=false','-mod=readonly','-trimpath','-ldflags=-s -w -X main.tool='+tool,
            '-o',out/'bin/control','.'],cwd=here,env=env,check=True)


if __name__=='__main__':
    for tool in ('doh','dnscrypt'):
        for target in ('linux','arm64'):
            build(tool,Path(sys.argv[1]).resolve()/target/tool,target=='arm64')

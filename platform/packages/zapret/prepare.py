"""Generate the signed payload from reviewed sources. Never run the installer or BAT files."""
import hashlib
import json
from pathlib import Path
import re
import sys
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]
ST = ROOT / 'standalone'
MOD = ST / 'module'
src, flow, out = map(Path, sys.argv[1:])
pins = json.loads((HERE/"sources.json").read_text())
def put(name, data):
    p = out / name
    p.parent.mkdir(parents=True, exist_ok=True)
    if isinstance(data, Path):
        data = data.read_bytes()
    if isinstance(data, str):
        data = data.encode()
    p.write_bytes(data)

data = (src/'ZapretManager_LuCI.sh').read_bytes()
assert hashlib.sha1(b'blob %d\0'%len(data)+data).hexdigest() == '0435e4d3b6e27c27f855cb211fd148aa26638ac7'
lines = data.decode().splitlines(True)
def take(a,b):
    return ''.join(lines[a-1:b])
def var(key):
    return re.search('^'+key+'="([^"]+)"',data.decode(),re.M)[1]

for name in ['nfqws','zm-launch']:
    put('bin/'+name, MOD/'bin'/name)
for name in ['process','root-compat','dpi-traffic-policy']:
    put('lib/'+name+'.sh',MOD/'lib'/(name+'.sh'))
for p in (ST/'compat/firewall').glob('*.sh'):
    put('compat/firewall/'+p.name,p)
# Separate chain, same owner marker, no global table flush.
fw = (MOD/'lib/firewall.sh').read_text().replace('ZM_ZAPRET|ZM_ZAPRET2','ZM_PKG_Z1')
fw = fw.replace('        dpi_traffic_policy_exclusions', '''        if [ -f "$STATE/vpnskip" ]; then
            for dev in tun+ wg+ ppp+; do echo "-A $chain -o $dev -j RETURN"; done
        fi
        dpi_traffic_policy_exclusions''')
put('lib/firewall.sh',fw)
svc = (MOD/'services/zapret.sh').read_text().replace('ZM_ZAPRET','ZM_PKG_Z1')
put('lib/zapret.sh',svc[:svc.index('zapret_prepare()')]+svc[svc.index('zapret_engine_start()'):])
put('lib/engine.sh',HERE/'engine.sh')
for name in ['LICENSE','NOTICE']:
    put('licenses/StressOzz-'+name,src/name)
put('licenses/Flowseal-LICENSE',flow/'LICENSE.txt')
put('licenses/Zapret-LICENSE',MOD/'licenses/Zapret-LICENSE')
for p in (ST/'build/zapret-arm64').glob('lib*/COPYING'):
    put('licenses/'+p.parent.name,p)
for name in ['LICENSE','NOTICE']:
    put('licenses/Android-'+name,ROOT/name)
put('licenses/NOTICE',HERE/'NOTICE')
put('licenses/Go-LICENSE', ST/'build/toolchain/go/LICENSE')
for folder in [MOD/'strategic/bin', MOD/'strategic/stressozz/fake',flow/'bin',src/'files']:
    for p in folder.glob('*.bin'):
        if not p.name.startswith('ACTIVE_') and (folder not in [flow/'bin',src/'files'] or str(p.relative_to(folder.parent)) in pins['flow' if folder==flow/'bin' else 'stressozz']['files']):
            put('resources/fake/'+p.name,p)
# Explicit legacy TLS alias from StressOzz SSH, line 773, used by v8.
mapping = '"%BIN%tls_clienthello_4pda_to.bin"|/opt/zapret/files/fake/4pda.bin'
if mapping not in (src/'Zapret-Manager.sh').read_text():
    raise ValueError('Review alias for v8 before building')
put('resources/fake/4pda.bin',flow/'bin/tls_clienthello_4pda_to.bin')
for name,path in dict(google=flow/'lists/list-google.txt',user=flow/'lists/list-general.txt',
                      exclude=src/'zapret-hosts-user-exclude.txt',ips=flow/'lists/ipset-exclude.txt',
                      discord=MOD/'strategic/list/ipset-discord.txt').items():
    put('resources/lists/'+name,path)
for name in ['general','youtube']:
    put('resources/'+name+'.tsv',MOD/'components/strategies/defaults'/('stressozz-'+name+'.tsv'))
catalog={}
for name in ['StrV','StrYoutube','StrDiscord','StrGVideo']:
    p=src/'files'/name
    put('resources/'+name,p)
    for block in p.read_text().split('#')[1:]:
        key,body=block.split('\n',1)
        catalog[key]=body.strip().replace('--dpi-desync-autottl ','--dpi-desync-autottl=')
tcp,udp=var('PORTS_TCP'),var('PORTS_UDP')
for n in range(1,5):
    cutoff='d2' if n==1 else 'n'+str(n)
    catalog['Gv'+str(n)]=f'--filter-udp={udp}\n--dpi-desync=fake\n'+('' if n==1 else '--dpi-desync-repeats=10\n')+f'''--dpi-desync-cutoff={cutoff}
--dpi-desync-any-protocol=1
--dpi-desync-fake-unknown-udp=/opt/zapret/files/fake/stun.bin
--new
--filter-tcp={tcp}
--dpi-desync-any-protocol=1
--dpi-desync-cutoff=n5
--dpi-desync=multisplit
--dpi-desync-split-seqovl=582
--dpi-desync-split-pos=1
--dpi-desync-split-seqovl-pattern=/opt/zapret/files/fake/stun.bin'''
catalog['MASQUE']='\n'.join(re.findall(r"""['"](--[^'"]+)['"]""",take(5331,5350))).replace('${ZO_MASQUE_PORTS:-443,500,1701,4500,4443,8443,8095}','443,500,1701,4500,4443,8443,8095')
catalog['DoH']='--hostlist-domains='+var('ZO_DOH_DEF')+'\n'+var('ZO_DOH_NEW').replace(' ','\n')
# StressOzz conversion rules L26107–26131. Only data arguments are extracted.
archive=src/'files/Flowseal_str.zip'
put('resources/Flowseal_str.zip',archive)
with zipfile.ZipFile(archive) as z:
    for name in z.namelist():
        if not name.endswith('.bat'): continue
        bat=z.read(name).decode('utf-8-sig',errors='replace')
        opts=[]
        for arg in bat[bat.index('--filter-'):].split():
            if not arg.startswith('--'): continue
            if '%LISTS%' in arg:
                if 'list-google.txt' in arg: arg='--hostlist=/opt/zapret/ipset/zapret-hosts-google.txt'
                elif 'list-exclude.txt' in arg: arg='--hostlist-exclude=/opt/zapret/ipset/zapret-hosts-user-exclude.txt'
                else: continue
            arg=arg.replace('"','').replace('ACTIVE_GAME_UDP','quic_initial_4pda_to').replace('ACTIVE_DISCORD_UDP','quic_initial_steamcommunity_com')
            arg=arg.replace('%BIN%','/opt/zapret/files/fake/').replace('^!','/opt/zapret/files/fake/tls_clienthello_www_google_com.bin')
            arg=arg.replace('%GameFilterTCP%',tcp).replace('%GameFilterUDP%',udp)
            assert '%' not in arg,arg
            opts.append(arg)
        catalog[name[:-4]]='\n'.join(opts)
put('config/catalog.json',json.dumps(catalog,ensure_ascii=False,indent=2))
from view import generate
put('resources/page.js',generate(take,HERE))
bolt=re.search(r"bolt: '([^']+)'", (ROOT/'platform/app/src/main/assets/upstream.js').read_text())[1]
put('resources/icon.svg','<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor">'+bolt+'</svg>')
put('locales/ru.json',json.dumps(dict(title='Zapret',tabs=re.findall("label: '([^']+)'",take(67609,67618))),ensure_ascii=False))

"""Generate Mixomo's private configuration helpers from the pinned installer."""
from pathlib import Path
import hashlib


def extract(installer):
    raw=Path(installer).read_bytes()
    if hashlib.sha1(b'blob '+str(len(raw)).encode()+b'\0'+raw).hexdigest()!='0435e4d3b6e27c27f855cb211fd148aa26638ac7':
        raise ValueError('Expected StressOzz 5.153')
    lines=raw.decode().splitlines(True)
    def take(*ranges):
        return ''.join(''.join(lines[a-1:b]) for a,b in ranges)
    # Never carry router credentials, provider identity headers, installers,
    # network commands, controller listeners or process restarts into this tool.
    library=take((5994,6003),(32255,32280),(32691,32727),(32792,32825),(32879,32882))
    base=take((32450,32469))
    tunnel=take((32496,32497)).replace('/etc/hev-socks5-tunnel/main.yml','"$STATE/main.yml"')
    subscription=take((32963,32964),(32966,32970),(32976,32982),(32984,32989),
                      (32993,33003),(33005,33012),(33015,33015),(33017,33018))
    # StressOzz normally replaces config.yaml and restarts the router. Keep
    # the converter and omit only the remote controller and UI settings.
    converter=take((33155,33156),(33158,33208),(33211,33259))
    converter=converter.replace('print "    server: " host', 'print "    server: " yaml_quote(host)')
    converter=converter.replace('split_endpoint(endpoint)\n',r"""split_endpoint(endpoint)
        if (host !~ /^[A-Za-z0-9._:-]+$/ || port !~ /^[0-9]+$/ || port+0<1 || port+0>65535) exit 2
        if (addr4=="" && addr6=="") exit 2
        if (addr4!="" && addr4!~/^[0-9.]+(\/32)?$/) exit 2
        if (addr6!="" && addr6!~/^[0-9a-fA-F:]+(\/128)?$/) exit 2
        if (length(priv)!=44 || length(pub)!=44 || priv!~/^[a-zA-Z0-9+\/]+=$/ || pub!~/^[a-zA-Z0-9+\/]+=$/) exit 2
        if (mtu keep s1 s2 jc jmin jmax h1 h2 h3 h4 ext["s3"] ext["s4"] ~ /[^0-9]/) exit 2
        if (ext["s3"]=="") delete ext["s3"]
        if (ext["s4"]=="") delete ext["s4"]
""")
    warp=Path(__file__).with_name('warp.sh').read_text().replace('# WARP',converter)
    script=Path(__file__).with_name('generate.sh').read_text()
    for key,body in [('WARP_PROFILE',warp),('LIBRARY',library),('BASE',base),('HEV',tunnel),('SUBSCRIPTION',subscription)]:
        script=script.replace('# '+key,body)
    script=script.replace("'allow-lan: true'","'allow-lan: false'")
    script=script.replace("'external-controller: 0.0.0.0:9090'","'bind-address: 127.0.0.1'")
    for item in ["'external-ui: ./ui'", "'external-ui: ui'","'routing-mark: 2'","'secret:'"]:
        script=script.replace(item,'')
    script=script.replace('0.0.0.0:7880','127.0.0.1:7880')
    script=script.replace('tmp=$(mktemp)', 'tmp=$(mktemp "$STATE/sub.XXXXXX")')
    if any(x in script for x in ('/etc/', 'x-hwid', '0.0.0.0:9090', 'rm -rf', 'curl ', 'wget ', 'eval ')):
        raise ValueError('Unexpected router operation')
    return script

"""Generate Android bindings only from the pinned local installer and NetShift sources."""
import hashlib
from pathlib import Path
from view import generate

here = Path(__file__).resolve().parent
original = here/'upstream/original'
ns = here/'upstream/netshift/netshift/files'

def verify(path, expected):
    if hashlib.sha256(path.read_bytes()).hexdigest() != expected:
        raise ValueError(f'Check upstream version of {path}')

def prepare(upstream):
    installer = upstream/'ZapretManager_LuCI.sh'
    raw = installer.read_bytes()
    blob = hashlib.sha1(b'blob '+str(len(raw)).encode()+b'\0'+raw).hexdigest()
    if blob != '0435e4d3b6e27c27f855cb211fd148aa26638ac7':
        raise ValueError('StressOzz 5.153 required')
    source = raw.decode()
    verify(ns/'usr/bin/netshift','3783a21e172c90fcae3f42b6983495a777b147b4a9a557513af63f8ce94e1d36')
    verify(original/'netshift.uc','2b29baa609ea2b4b7aea302ae5a08aa3fe0457c7cbc658c4750027570e678a4b')
    verify(original/'forkozz.js','d8d624d8911be975cb135efcfd9c07bac553ca3ee4ae678bbe4437221cbab284')
    net = (ns/'usr/bin/netshift').read_text().splitlines(True)
    clash = ''.join(net[11142:11249]).replace('snapshot_sing_box_cache > /dev/null 2>&1',':')
    clash = clash.replace('curl ', "curl --noproxy '*' --max-time 10 ")
    generator = (here/'generator.sh').read_text().replace('# DNS_POOL',''.join(net[6918:6945]))
    controller = (here/'netshift.sh').read_text().replace('# CLASH_API',clash)
    uc = (original/'netshift.uc').read_text()
    uc = uc.replace("vless|vmess|trojan|ss|", "profile|vless|vmess|trojan|ss|", 1)
    uc = uc.replace('kill: !!fs.access(NS_LIB + "/kill_switch.sh")', 'kill: true')
    uc = uc.replace('uci.cursor(dir)', 'uci.cursor(dir, dir + "/delta")')
    uc = uc.replace('"/tmp/', 'getenv("ZM_DATA") + "/tmp/')
    uc = uc.replace('"/etc/netshift/subscriptions"', 'getenv("ZM_DATA") + "/subscriptions"')
    uc = uc.replace('"/usr/share/zm-redbtn/svc/"','getenv("ZM_FK_LIB") + "/svc/"')
    uc = uc.replace('trim(split(trim(sh("pidof sing-box sing-box-core")), " ")[0] || "")','getenv("ZM_ENGINE_PID") || ""')
    uc = uc.replace('index(b, "sing_box_configure_dns_pool") >= 0', 'true')
    uc = uc.replace('let mode = ARGV[0]', '''if (ARGV[0] == "filter") {
        let c = cursor(), m = c.get_all(CFG, ARGV[1]) || {}, xv = excl_vars(m);
        let inc = map(kw_list(m.subscription_filter_include_keywords), fold);
        let items = json(fs.stdin.read("all"));
        out(filter(items, (l) => {
            let name = link_name(l);
            return !excl_sub_hit(name, xv) && (!length(inc) || length(filter(inc, (w) => index(fold(name),w) >= 0)));
        }));
        exit(0);
}
if (ARGV[0] == "forget") { home_drop(ARGV[1]); out({ ok: true }); exit(0); }
if (ARGV[0] == "android") {

        let c = cursor(), m = c.get_all(CFG, ARGV[1]) || {}, xv = excl_vars(m);
        let links = visible_links(m, xv);
        out({ links, urls: map(words(m.community_lists), community_url) });
        exit(0);
}
let mode = ARGV[0]''')
    # No router background workers. Selection and maintenance are owned by the adapter.
    uc = '\n'.join(line for line in uc.splitlines() if '" subinfo "' not in line and 'system("(sh /opt/zapret-manager-luci/backend.sh forkop_priority_watch' not in line)
    fk = (original/'forkozz.sh').read_text().splitlines(True)
    wrapper = '''#!/system/bin/sh
JOBS_DIR=$ZM_DATA/tmp
_fk_uc() { ucode resources/netshift.uc "$@"; }
esc() { cat >/dev/null; printf '%s' 'Ошибка обработки настроек Forkozz'; }
''' + ''.join(fk[303:315]) + '\n_fk_ucj "$@"\n'
    conf = source.split("cat > '/usr/share/zm-redbtn/services.conf' << 'ZM_INSTALLER_EOF'\n",1)[1].split('\nZM_INSTALLER_EOF',1)[0]
    out = {'bin/netshift':controller,'bin/forkozz':wrapper,'bin/generator':generator,
           'resources/netshift.uc':uc, 'resources/services.conf':conf,
           'resources/page.js':generate(source, (original/'forkozz.js').read_text())}
    files = {path:text.encode() for path,text in out.items()}
    for name in ('constants.sh','linkfast.jq','sing_box_config_manager.sh','sing_box_config_facade.sh'):
        files['resources/'+name] = (ns/'usr/lib'/name).read_bytes()
    files['resources/netshift'] = (ns/'etc/config/netshift').read_bytes()
    return files

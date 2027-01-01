"""Extract reviewed StressOzz Web UI blocks without ever executing the installer."""
from pathlib import Path
import hashlib
import sys

source = Path(sys.argv[1])
assets = Path(__file__).resolve().parents[1] / 'app/src/main/assets'
data = (source / 'ZapretManager_LuCI.sh').read_bytes()
blob = hashlib.sha1(b'blob %d\0' % len(data) + data).hexdigest()
if blob != '0435e4d3b6e27c27f855cb211fd148aa26638ac7':
    raise SystemExit('Review source and ranges before changing the pinned Git blob')

def block(path):
    header = f"cat > '/www/{path}' << 'ZM_INSTALLER_EOF'\n"
    return data.decode().split(header,1)[1].split('\nZM_INSTALLER_EOF',1)[0]+'\n'

credit = '/* StressOzz 2026 · Apache-2.0 · Web 5.153 · Android changes by hexq1, 2026-12-29 */\n'
def save(name, value):
    (assets/name).write_text('\n'.join(line.rstrip() for line in value.splitlines()).rstrip()+'\n')
save('notice.txt', (source/'NOTICE').read_text()+'\nAndroid modifications by hexq1, 2026-12-29.\n\n'+(source/'LICENSE').read_text())
save('app.css',credit+block('luci-static/resources/view/zapret-manager/style.css')+block('zm/app.css'))
html=block('zm-webui.html').splitlines(True)
save('index.html',''.join(html[:8])+"""<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; form-action 'none'">
<link rel="stylesheet" href="app.css">
<link rel="stylesheet" href="android.css">
"""+''.join(html[14:18])+"""<script src="upstream.js"></script>
<script src="android.js"></script>
</body>
</html>""")
lines=block('zm/app.js').splitlines(True)
def take(a,b):
    return ''.join(lines[a-1:b])
# DOM, modal, vector icons and notifications. No LuCI remote module loader.
js=credit+take(2,2)+take(8,28)+take(32,79)+take(390,391)+take(393,407)+'};\n'+take(516,632)
# Keep local themes and picker, excluding remote fonts, radio and router settings.
js+=take(1258,1274)+take(1276,1278)+take(1498,1501)+take(1503,1507)+take(1513,1521)
js+=take(2776,2804).replace('animMenuEls = null;', '')+take(2857,2862)+take(2866,2866)+take(2869,2885)
js+=take(2886,2887)+take(2904,2905)+'];\n'+take(3181,3190)
js+='var NAV_LOCK = {dashboard:1, packages:1};\n'+take(3192,3275)+take(3289,3296)+'}\n'
js=js.replace('[a-z0-9_]{1,32}','[a-z0-9_-]{1,64}')
js+=take(3494,3535)+take(3538,3560)+take(3562,3575)+take(3583,3587)+take(3589,3602)
js=js.replace('Роутер','Android').replace("verNow()", "'5.153'").replace("window.addEventListener('resize', navEdges);","window.onresize = navEdges;")
js+=take(3617,3661)+take(3734,3734)
# Reuse LuCI widgets that have no ubus dependency. The pinned blob makes line ranges reproducible.
src = data.decode().splitlines(True)
for start,end in [(55319,55492),(55660,55691),(55714,55745),(55903,55909),(56070,56180),
                  (57969,57971),(58484,58486),(85155,85160)]:
    widget=''.join(src[start-1:end])
    for name in ['card','badge','btn']:
        widget=widget.replace('function '+name+'(', 'function upstream_'+name+'(')
    js+='\n'+widget
# Selecting the current system colour explicitly must pin it as a preference.
js=js.replace('var cur = themeEffective();', 'var cur = themePref();')
save('upstream.js',js)

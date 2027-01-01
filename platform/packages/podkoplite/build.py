"""Assemble an isolated PodKapot development payload, with no signing or installation."""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess as sp
import tempfile
from exclusive_tun import prepare_exclusive_tun

from prepare import extract, page

here = Path(__file__).resolve().parent
repo = here.parents[2]
backend = repo/'standalone/upstream/podkop-experimental/src/backend'
tags = 'with_quic,with_gvisor,with_utls,with_wireguard,with_clash_api'


def revision(path, commit):
    if sp.check_output(['git', 'rev-parse', 'HEAD'], cwd=path, text=True).strip() != commit:
        raise ValueError(f'Unexpected revision of {path}')
    sp.run(['git', 'diff', '--quiet', 'HEAD'], cwd=path, check=True)


def build(out, upstream, uci, native, offline_tests, android_tests=None):
    if android_tests is not None and (android_tests==out or out in android_tests.parents):
        raise ValueError("Keep the Android test binary outside the package payload")
    compiler = os.environ.get('CC')
    if not compiler:
        ndk = os.environ.get('NDK_ROOT')
        if not ndk:
            raise ValueError('Set NDK_ROOT or CC to the ARM64 Android API 30 compiler')
        compiler = str(Path(ndk)/'toolchains/llvm/prebuilt/linux-x86_64/bin/aarch64-linux-android30-clang')
    if not shutil.which(compiler):
        raise ValueError('Android compiler unavailable')
    revision(backend, '5a242015f6d40241f6a06fc6176daf2aafbcf7bb')
    revision(uci, '74f6277aabffc943d026f406df57c22595134c42')
    shell,take = extract(upstream/'ZapretManager_LuCI.sh')
    for folder in ('bin','resources','licenses'):
        (out/folder).mkdir(parents=True, exist_ok=True)
    (out/'resources/core.sh').write_text(shell)
    js = page(take)
    (out/'resources/page.js').write_text(js)
    sp.run(['sh','-n'], input=shell, text=True, check=True)
    sp.run(['node','--input-type=module','--check'], input=js, text=True, check=True)
    for name in ['NOTICE','LICENSE']:
        shutil.copyfile(upstream/name, out/'licenses'/('StressOzz-'+name))
    shutil.copyfile(backend.parents[1]/'LICENSE',out/'licenses/podkop')
    shutil.copyfile(here.parent/'forkozz/licenses/UCI-LGPL-2.1',out/'licenses/uci')
    with tempfile.TemporaryDirectory() as work:
        tmp = Path(work)
        src = tmp/'backend'
        shutil.copytree(backend,src)
        shutil.copytree(here/'adapter',src/'cmd/zm')
        shutil.copytree(here.parents[1]/'androidapps',tmp/'androidapps')
        flags = ['-trimpath','-buildvcs=false','-mod=readonly','-tags',tags]
        env = dict(os.environ, CGO_ENABLED='0')
        def go(*args, **extra):
            sp.run(['go',*args],cwd=src,env=dict(env,**extra),check=True)
        go('mod','edit','-require=zm/androidapps@v0.0.0',
           '-replace=zm/androidapps='+str(tmp/'androidapps'))
        if offline_tests:
            host=tmp/'release'
            (host/'bin').mkdir(parents=True)
            shutil.copytree(out/'resources',host/'resources')
            (tmp/'uci_config.h').touch()
            sp.run(['cc','-O2','-I.', '-I'+work,'cli.c','libuci.c','file.c','delta.c','util.c',
                    '-o',host/'bin/uci'],cwd=uci,check=True)
            # Linux sandbox denies netlink. Exercise sing-box's optional monitor
            # fallback, as on Android with no interface monitor. Tests only.
            tun = Path(sp.check_output(['go','list','-mod=readonly','-f','{{.Dir}}',
                        'github.com/sagernet/sing-tun'],cwd=src,text=True).strip())/'monitor_linux.go'
            code = tun.read_text()
            guard = 'if runtime.GOOS == "android" {'
            if guard not in code:
                raise ValueError('Check sing-tun platform guard')
            test_tun=tmp/'sing-tun'
            shutil.copytree(tun.parent,test_tun,copy_function=shutil.copyfile)
            (test_tun/tun.name).write_text(code.replace(guard,'if runtime.GOOS == "android" || runtime.GOOS == "linux" {',1))
            shutil.copyfile(src/'go.mod',src/'host.mod')
            shutil.copyfile(src/'go.sum',src/'host.sum')
            go('mod','edit','-modfile=host.mod','-replace=github.com/sagernet/sing-tun='+str(test_tun))
            go('test',*flags,'-modfile=host.mod','-v','./cmd/zm',PL_RELEASE=str(host))
        tun_source=Path(sp.check_output(['go','list','-mod=readonly','-f','{{.Dir}}',
                        'github.com/sagernet/sing-tun'],cwd=src,text=True).strip())
        android_tun=tmp/'android-sing-tun'
        prepare_exclusive_tun(tun_source,android_tun)
        shutil.copyfile(tun_source/'LICENSE',out/'licenses/sing-tun-LICENSE')
        (out/'licenses/sing-tun-ANDROID-NOTICE').write_text(
            'Android adaptation adds IFF_TUN_EXCL when opening named root TUN interfaces.\n'
            'The original pinned dependency remains unchanged. See exclusive_tun.py for the source hash and patch.\n')
        go('mod','edit','-replace=github.com/sagernet/sing-tun='+str(android_tun))
        go('build',*flags,'-ldflags','-s -w','-o',str(out/'bin/control'),'./cmd/zm',
           GOOS='android',GOARCH='arm64',CGO_ENABLED='1',CC=compiler)
        if android_tests is not None:
            android_tests.parent.mkdir(parents=True,exist_ok=True)
            go('test','-c',*flags,'-o',str(android_tests),'./cmd/zm',
               GOOS='android',GOARCH='arm64',CGO_ENABLED='1',CC=compiler)

    shutil.copyfile(native/'bin/uci',out/'bin/uci')
    for binary in (out/'bin').iterdir():
        b=binary.read_bytes()
        if b[:5]!=b'\x7fELF\x02' or b[18:20]!=b'\xb7\x00':
            raise ValueError('Expected ARM64 ELF')
        binary.chmod(0o755)
    for path in sorted(out.rglob('*')):
        if path.is_file():
            print(hashlib.sha256(path.read_bytes()).hexdigest(),path.relative_to(out))


if __name__ == '__main__':
    parser=argparse.ArgumentParser()
    parser.add_argument('--upstream',type=Path,default=Path.home()/'.cache/zm-upstream/Zapret-Manager')
    parser.add_argument('--uci',type=Path,default=Path.home()/'.cache/zm-upstream/uci')
    parser.add_argument('--native',type=Path,required=True)
    parser.add_argument('--out',type=Path,required=True)
    parser.add_argument('--test',action='store_true')
    parser.add_argument('--android-tests',type=Path)
    a=parser.parse_args()
    build(a.out.resolve(),a.upstream.resolve(),a.uci.resolve(),a.native.resolve(),a.test,a.android_tests.resolve() if a.android_tests else None)

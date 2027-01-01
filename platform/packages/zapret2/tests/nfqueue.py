"""Run the pinned service and rule generator against private file fixtures only."""
import json
from pathlib import Path
import subprocess as sp
import sys
import tempfile

here = Path(__file__).resolve().parent
sys.path.insert(0, str(here.parent))
from lifecycle import android_lifecycle, source


def between(script, begin, end):
    return script[script.index(begin):script.index(end)]


def model():
    meta = json.loads((here.parent/'manifest.json').read_text())
    assert meta['EditorOnly'] and set(meta['Resources']) == {'dpi', 'nfqueue:23102', 'firewall:ZM_PKG_Z2'}
    assert 'zapret' in meta['InstallConflicts'] and 'zapret' in meta['Conflicts']
    firewall = source('lib/firewall.sh')
    policy = source('lib/dpi-traffic-policy.sh')
    # Import only orchestration and text generation, never a system backend.
    code = android_lifecycle()
    code += between(firewall, 'fw_valid_chain()', 'fw_exists()')
    code += between(firewall, 'fw_attach()', 'for file in backend')
    code += firewall[firewall.index('fw_prepare_nfqueue()'):]
    code += between(policy, 'dpi_traffic_policy_exclusions()', 'dpi_traffic_policy_command()')
    code = code.replace('ZM_ZAPRET|ZM_ZAPRET2', 'ZM_PKG_Z2').replace('ZM_ZAPRET2', 'ZM_PKG_Z2')
    code = code.replace('/proc/net/if_inet6', 'ipv6').replace('/proc/net/netfilter/nfnetlink_queue', 'registered')
    assert all(s not in code for s in ['/proc/', '/system/', 'iptables', 'fw_exec', 'eval '])
    return code + (here/'nfqueue.sh').read_text()


def exercise(work):
    script = work/'model.sh'
    script.write_text(model() + '\ncase "$1" in start) zapret2_start ;; stop) zapret2_stop ;; esac\n')
    (work/'firewall').mkdir()
    (work/'zapret2.args').write_text('--filter-tcp=443,8443-8444\n--filter-udp=443\n')

    def call(op, failure='', success=True):
        p = sp.run(['/bin/sh', script, op], cwd=work, timeout=4, capture_output=True,
                   env={'FAIL': failure, 'PATH': '/usr/bin:/bin'})
        assert (p.returncode == 0) == success, (op, failure, p.stderr)

    def clean():
        assert not any((work/f).exists() for f in ('owner', 'zapret2.queue', 'registered',
                       'running', 'unexpected', 'chain4', 'chain6', 'hook4', 'hook6'))
        assert not list((work/'firewall').iterdir())

    for family in [4, 6]:
        if family == 6:
            (work/'ipv6').touch()
        call('start')
        assert (work/'hook4').exists() and (work/'hook6').exists() == (family == 6)
        for af in range(4, family+1, 2):
            lines = (work/f'chain{af}').read_text().splitlines()
            rules = [s for s in lines if '-j NFQUEUE' in s]
            assert lines[0] == '*mangle' and lines[-1] == 'COMMIT'
            assert len(rules) == 3 and all('--uid-owner 10001 ' in s and
                    s.endswith('--queue-num 23102 --queue-bypass') for s in rules)
            assert any('--dport 8443:8444 ' in s for s in rules)
            for bypass in ['-o lo', '--dport 53 ', '--dport 853 ', '--dport 5353 ']:
                assert any(bypass in s and s.endswith('-j RETURN') for s in lines[:lines.index(rules[0])])
        call('stop')
        call('stop')
        clean()
    for failure in ['process', 'register', 'wrong-queue', 'read-queue', 'ready', 'started',
                    'prepare4', 'prepare6', 'attach4', 'attach6']:
        call('start', failure, False)
        clean()
    call('start', 'partial', False)
    assert (work/'owner').exists() and (work/'hook4').exists()
    assert not (work/'running').exists()
    call('stop')
    clean()
    for failure in ['stop', 'release', 'register-stop']:
        if failure == 'register-stop':
            call('start', failure, False)
        else:
            call('start')
            call('stop', failure, False)
        assert (work/'owner').read_text().strip() == 'zapret2'
        assert (work/'zapret2.queue').read_text().strip() == '23102'
        assert (work/'running').exists() == (failure != 'release')
        call('start', success=False)
        assert (work/'owner').exists() and (work/'zapret2.queue').exists()
        call('stop')
        clean()
    for marker in ['owner', 'occupied', 'foreign4', 'foreign6', 'other']:
        path = work/marker
        path.write_text('untouched')
        call('start', success=False)
        assert path.read_text() == 'untouched'
        path.unlink()
        clean()
    call('start')
    for f in ['running', 'registered']:
        (work/f).unlink()
    call('stop', 'detach6', False)
    assert (work/'owner').exists() and (work/'hook6').exists()
    call('stop')
    clean()
    call('start')
    call('stop')
    clean()


if __name__ == '__main__':
    with tempfile.TemporaryDirectory() as d:
        exercise(Path(d))
    print('Zapret2 model: UID, dual stack, conflicts, failed start, queue read, denied claim, crash cleanup, failed stop and release, retry passed')

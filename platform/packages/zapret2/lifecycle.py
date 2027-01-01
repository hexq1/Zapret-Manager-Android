"""Generate Android lifecycle functions for an external backend, never start them."""
import json
from pathlib import Path
import subprocess as sp

here = Path(__file__).resolve().parent
repo = here.parents[2]
revision = '63ab4dd'


def source(path):
    return sp.check_output(['git', '-C', repo, 'show',
                            revision + ':standalone/module/' + path], text=True)


def android_lifecycle():
    meta = json.loads((here / 'manifest.json').read_text())
    if meta['ID'] != 'zapret2' or set(meta['Resources']) != {'dpi', 'nfqueue:23102', 'firewall:ZM_PKG_Z2'}:
        raise ValueError('Check Zapret2 queue and firewall ownership')
    service = source('services/zapret2.sh')
    code = service[service.index('zapret2_engine_start()'):]

    def change(old, new):
        nonlocal code
        if code.count(old) != 1:
            raise ValueError('Unexpected Zapret2 lifecycle at ' + revision)
        code = code.replace(old, new)

    # The engine and the outer start function are separate subshells.
    # A rejected claim must not release a previous owner's resources.
    claim = '    ZAPRET2_QUEUE=$(resource_claim queue zapret2) || exit 1'
    cleanup = "    trap 'zapret2_stop' EXIT"
    queue_check = '    [ "$ZAPRET2_QUEUE" = 23102 ] || exit 1'
    change(claim, '\n'.join((claim, cleanup, queue_check)))
    change('        process_stop zapret2 nfqws2\n', '')
    # Do not disarm cleanup until the last fallible operation succeeds.
    ready = '    echo "Zapret2 engine ready"'
    started = '    echo "Zapret2 started"'
    change(ready, ready + ' || exit 1\n    trap - EXIT')
    change('    trap - EXIT\n' + started, started + ' || exit 1\n    trap - EXIT')
    args = '    done < "$STATE/zapret2.args"'
    change(args, args + ' || exit 1')
    start = '    zapret2_engine_start || { resource_release_owner zapret2; rm -f "$STATE/zapret2.queue"; exit 1; }'
    change(start, '    zapret2_engine_start || exit 1\n' + cleanup)
    previous = """    trap 'zapret2_firewall_stop; zapret2_engine_stop; resource_release_owner zapret2; rm -f "$STATE/zapret2.queue"' EXIT"""
    change(previous, queue_check)
    # Retain the queue marker on any failed cleanup so stop can be retried.
    change('        resource_release_owner zapret2 || rc=1\n        rm -f "$STATE/zapret2.queue"',
           '        resource_release_owner zapret2 || return 1\n        rm -f "$STATE/zapret2.queue" || rc=1')
    return code.replace('ZM_ZAPRET2', 'ZM_PKG_Z2')


if __name__ == '__main__':
    print(android_lifecycle(), end='')

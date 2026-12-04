#!/usr/bin/env python3
"""Create separate speculative USB probes; never access a physical disk."""
import argparse
import hashlib
import json
from pathlib import Path
import zipfile

HERE = Path(__file__).resolve().parent

def build(destination):
    destination.mkdir(parents=True, exist_ok=False)
    collector = (HERE / 'collect.sh').read_bytes()
    variants = {'00-passive': {}}
    # Existing 9.1 parser shape; mount locations are explicit, unverified hunches.
    for index, mount in enumerate(('/mnt/sda1', '/media/sda1', '/mnt/usb', '/mnt/usb/sda1'), 1):
        variants[f'{index:02d}-cli'] = {
            'AutoScript/AutoScript': (
                f'CLI(CLI_exec sh {mount}/BAR1300/collect.sh cli-{index} &)\r\n'
            ).encode()
        }
    # Common shell-hook names, each isolated so successful results are attributable.
    for index, name in enumerate(('autorun.sh', 'autoexec.sh', 'AutoRun.sh'), 5):
        variants[f'{index:02d}-{name}'] = {name: collector}
    for name, entries in variants.items():
        files = {'BAR1300-PROBE-ID.txt': b'bar1300-observe-v1\n',
                 'BAR1300/collect.sh': collector, **entries}
        manifest = {key: hashlib.sha256(value).hexdigest() for key, value in files.items()}
        files['PROBE.json'] = (json.dumps({'variant': name, 'status': 'unverified hunch; no hardware result',
                                        'sha256': manifest}, indent=2)+'\n').encode()
        with zipfile.ZipFile(destination / (name+'.zip'), 'w', zipfile.ZIP_DEFLATED) as archive:
            for path, data in files.items():
                archive.writestr(path, data)
    return len(variants)

if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path, help='New output directory')
    args = parser.parse_args()
    print(f'Built {build(args.output)} isolated probes in {args.output}')

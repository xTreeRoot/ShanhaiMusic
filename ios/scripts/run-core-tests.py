#!/usr/bin/env python3
"""Bound cloud regressions and preserve thread samples if a test deadlocks."""
import os
from pathlib import Path
import signal
import subprocess
import sys

root = Path(__file__).resolve().parents[1]
process = subprocess.Popen(['xcrun', 'swift', 'test', '--skip-build', *sys.argv[1:]], cwd=root, start_new_session=True)
try:
    raise SystemExit(process.wait(timeout=120))
except subprocess.TimeoutExpired:
    logs = root / '.build/logs'
    logs.mkdir(parents=True, exist_ok=True)
    rows = subprocess.check_output(['ps', '-axo', 'pid=,pgid=,comm='], text=True)
    for row in rows.splitlines():
        values = row.strip().split(None, 2)
        if len(values) != 3 or values[1] != str(process.pid):
            continue
        if 'swiftpm-testing' in values[2] or '.xctest' in values[2]:
            target = logs / ('core-timeout-' + values[0] + '.txt')
            subprocess.run(['sample', values[0], '2', '-file', str(target)], timeout=15)
            if target.exists():
                print(target.read_text(), flush=True)
    print('Core regression exceeded 120 seconds; see thread samples.', flush=True)
    os.killpg(process.pid, signal.SIGTERM)
    try:
        process.wait(timeout=10)
    except subprocess.TimeoutExpired:
        os.killpg(process.pid, signal.SIGKILL)
    raise SystemExit(124)

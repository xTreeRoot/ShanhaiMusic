#!/usr/bin/env python3
"""Bound cloud regressions and preserve thread samples if a test deadlocks."""
import os
from pathlib import Path
import signal
import subprocess
import sys

root = Path(__file__).resolve().parents[1]
# Native audio and preference fixtures share process-wide state. Each test still
# exercises its own async races; unrelated fixtures must not alter it concurrently.
process = subprocess.Popen(['xcrun', 'swift', 'test', '--skip-build', '--no-parallel', *sys.argv[1:]], cwd=root, start_new_session=True)
try:
    raise SystemExit(process.wait(timeout=120))
except subprocess.TimeoutExpired:
    logs = root / '.build/logs'
    logs.mkdir(parents=True, exist_ok=True)
    rows = subprocess.check_output(['ps', '-axo', 'pid=,ppid=,comm='], text=True)
    processes = [row.strip().split(None, 2) for row in rows.splitlines()]
    descendants = {str(process.pid)}
    for _ in range(10):
        children = {values[0] for values in processes if len(values) == 3 and values[1] in descendants}
        if children.issubset(descendants):
            break
        descendants.update(children)
    for values in processes:
        if len(values) != 3 or values[0] not in descendants:
            continue
        if 'swiftpm-testing' in values[2] or '.xctest' in values[2]:
            target = logs / ('core-timeout-' + values[0] + '.txt')
            subprocess.run(['sample', values[0], '2', '-file', str(target)], timeout=15)
            if target.exists():
                print(target.read_text(), flush=True)
    print('Core regression exceeded 120 seconds; see thread samples.', flush=True)
    for pid in descendants:
        try:
            os.kill(int(pid), signal.SIGTERM)
        except ProcessLookupError:
            pass
    try:
        process.wait(timeout=10)
    except subprocess.TimeoutExpired:
        os.killpg(process.pid, signal.SIGKILL)
    raise SystemExit(124)

#!/usr/bin/env python3
"""Validate explicit native resource roots and create a private packaging receipt."""
from pathlib import Path
import argparse,hashlib,json,subprocess
p=argparse.ArgumentParser();p.add_argument('root');p.add_argument('--arch',required=True,choices=['arm64','amd64']);args=p.parse_args();root=Path(args.root).resolve()
files={}
for path in sorted(root.rglob('*')):
 if path.is_symlink():raise SystemExit('Native input symlinks must be flattened by the owner build entrypoint')
 if path.is_file():files[path.relative_to(root).as_posix()]=hashlib.sha256(path.read_bytes()).hexdigest()
print(json.dumps({'root':str(root),'arch':args.arch,'bytes':sum(p.stat().st_size for p in root.rglob('*')if p.is_file()),'files':files},indent=2))

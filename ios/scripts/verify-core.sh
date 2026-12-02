#!/bin/bash
# 使用选定 Xcode 的 SwiftPM 验证公共业务与平台合同。
set -euo pipefail
task_root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$task_root"
python3 scripts/build-torrent.py
python3 scripts/build-vlc.py
export DEVELOPER_DIR="${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}"
xcrun swift build --build-tests
python3 scripts/run-core-tests.py

#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
for arg in "$@"; do
    case "$arg" in
        -o|--o|-o=*|--o=*) printf '输出目录由 MB 构建入口管理。\n' >&2; exit 2 ;;
    esac
done
exec python3 scripts/artifacts.py run desktop -- bash -seu -o pipefail -- "$@" <<'WORKER'
task_target=""
task_platform_next=false
for task_arg in "$@"; do
    if [[ "$task_platform_next" == true ]]; then task_target="$task_arg"; task_platform_next=false; continue; fi
    case "$task_arg" in
        -platform|--platform) task_platform_next=true ;;
        -platform=*|--platform=*) task_target="${task_arg#*=}" ;;
    esac
done
case "$task_target" in
    darwin/arm64) export SHANHAI_TARGET_ARCH=arm64 ;;
    darwin/amd64) export SHANHAI_TARGET_ARCH=amd64 ;;
esac
python3 scripts/build-torrent.py
python3 scripts/build-vlc.py
MYGO_INSPECTOR=1 go tool mygo build -o "$MB_TASK_TMP/desktop" "$@"
mv "$MB_TASK_TMP/desktop" "$MB_EVIDENCE/output"
WORKER

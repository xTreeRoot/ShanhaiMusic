#!/bin/bash
# 云端 iPhone/iPad 资源库回归，复用固定构建目录并保留截图结果。
set -euo pipefail
cd "$(dirname "$0")/.."
export DEVELOPER_DIR="${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}"
mkdir -p .build/logs/resource-ui
xcrun simctl list devices available --json > .build/logs/resource-ui/devices.json
python3 - <<'PY' > .build/logs/resource-ui/targets.tsv
import json, pathlib
value = json.loads(pathlib.Path('.build/logs/resource-ui/devices.json').read_text())
devices = [device for runtime, group in value['devices'].items() if '.iOS-' in runtime for device in group if device.get('isAvailable')]
for kind, prefix in [('phone', 'iPhone'), ('tablet', 'iPad')]:
    found = next((device for device in devices if device['name'].startswith(prefix)), None)
    if found is None:
        raise SystemExit(f'No available {prefix} simulator')
    print(kind + '\t' + found['udid'])
PY
while IFS=$'\t' read -r kind device; do
    xcrun xcodebuild -project MBiOS.xcodeproj -scheme MBiOS -configuration Debug \
        -destination "platform=iOS Simulator,id=$device" -destination-timeout 180 \
        -derivedDataPath .build/SimulatorData -parallel-testing-enabled NO \
        -resultBundlePath ".build/logs/resource-ui/$kind.xcresult" \
        -only-testing:MBiOSUITests/MBiOSUITests/testResourceLibrarySearchFoldersAndHistoryDeletion \
        CODE_SIGNING_ALLOWED=NO test > ".build/logs/resource-ui/$kind.log" 2>&1 || {
            tail -100 ".build/logs/resource-ui/$kind.log"
            xcrun xcresulttool export attachments --path ".build/logs/resource-ui/$kind.xcresult" --output-path ".build/logs/resource-ui/$kind-attachments" || true
            python3 - "$kind" <<'PY'
import json, pathlib, sys
root = pathlib.Path('.build/logs/resource-ui') / (sys.argv[1] + '-attachments')
manifest = root / 'manifest.json'
if manifest.exists():
    for test in json.loads(manifest.read_text()):
        for item in test.get('attachments', []):
            if 'App UI hierarchy' in item.get('suggestedHumanReadableName', ''):
                path = root / item['exportedFileName']
                print(path.read_text())
PY
            container="$(xcrun simctl get_app_container "$device" com.xtreeroot.mb.ios data 2>/dev/null || true)"
            if [[ -f "$container/tmp/plugin-runtime.trace" ]]; then
                cp "$container/tmp/plugin-runtime.trace" ".build/logs/resource-ui/$kind-runtime.trace"
                cat ".build/logs/resource-ui/$kind-runtime.trace"
            fi
            exit 1
        }
done < .build/logs/resource-ui/targets.tsv

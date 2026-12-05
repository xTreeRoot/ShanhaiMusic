#!/bin/sh
# Restores this additive NAS change on an explicitly supplied target COPY.
# Original tracked bytes were never changed. User data is never part of this list.
set -eu
[ "$#" -eq 1 ] || { echo 'Usage: ROLLBACK.sh TARGET_COPY' >&2; exit 2; }
root=$(CDPATH='' cd -- "$1" && pwd -P)
[ "$root" != / ] || exit 2
hash() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d ' ' -f 1; else shasum -a 256 "$1" | cut -d ' ' -f 1; fi; }
[ -f "$root/go.mod" ] && [ "$(hash "$root/go.mod")" = 'bb65a528fb62fdb1a2ba6d384a2cd2983a965352bb176266e6081afe0d84d5a3' ] || { echo 'Baseline go.mod mismatch; nothing changed' >&2; exit 3; }
records() {
cat <<'ADDITIONS'
b25eddec698c307d44f805ea798b5715dc7aa5abde42283164189cc8cb75d96d cmd/shanhai-nas/main.go
9437c83b2bf9198132bd5e66c8d9211118255cf6b4de6a35bcc0a82665133c7c internal/nas/api.go
404b820dbc4f7e23f8e380521f668afb8ea97828f20a2cffac7a9b782c6e5511 internal/nas/media.go
deb23d2a646a995421d8ddea9e654f8096202a08304e13cf98dbd62a13a6e6ef internal/nas/plugins.go
fbdfbcd4ba9beabccda0cde5978f5dc4cd6679d177276bc6c88ad9bc0e390ee2 internal/nas/server.go
73e618a7f5f420471c5d32a4c40155a0317f10b2680c053a1f6ff4a8a8e73598 internal/nas/server_test.go
05f62cb40f240b649ba2cdf1ac834f18c4376560461c4176cc55623f600e2a6e internal/nas/signin.go
5b7a7ab362f5aec0b73af074d667d6685d8d559b61963ec132ad905ce617343e internal/nas/source.go
eb911225160589740f935f0b9cd6a271396507eca438beff80af1c547b921696 internal/nas/state.go
e5ca4fa806fb68a72b4dcf128132aa641fc36fa2766eca1e25b17c0a5a80d3ff internal/nas/web/api.mjs
cf5cd364e37f7e147bf68a2913d03f6915fcfdb6ba32f2296928e8ed7ec9b19f internal/nas/web/index.html
7be2bc493c482c3a3024130f3aa519986837e19e68677d3810930183e3cb77c9 internal/nas/web/login.html
50f9dfc4b8f5cd77ca9e6bec1f8cd7553a821af446d44e35519dafabbabfde32 internal/nas/web/login.mjs
f89213f030c34b3eda8bcd8de6c36e7241571f6a3460115cc756c3e5c129fe31 internal/nas/web/main.mjs
9b006792c83edb550046a4cdb23f06ef247f707b76353bb89a08dbb729718533 internal/nas/web/player.mjs
859d073b96973c2f95a46e74a31ea126cd77c08cc9cec62f5a316beeb474eac1 internal/nas/web/plugins.mjs
d7af44008148f55fe2966733c520eb247ee20b5e953abb2bd423a44404892735 internal/nas/web/style.css
5dec7251c3de95c8479da812f9fad910e3183af456c5cb95dbb5d97636b8725c internal/nas/web/views.mjs
be9b9af0f25d774e8aa0f5969d1e10ac0c92c28a49faa5fe6daf37f135365a9e nas/README.md
00bf68a935ae14029445c5d7d88cc847d4feaee50745354ea8474beb9648ba6c nas/app.json
87d19fa076b805f9221beec6111c776fe523df281c4cb3a931a755ef72d93b18 scripts/build-nas.sh
5762655bc6d30f3ee31b97cdd1a158662227525efcf7cd88bb6f417c0c3585d4 scripts/make-nas-fixtures.py
7b84b13aa14f0473439af65551a122d865c5d9e324b020584fbbd09b0a2aa64b scripts/test-nas-browser.mjs
f04a5530b525830e7776479c340cc484d4baf0ed1a7f086029805e1f109d18bf scripts/test-nas-host.py
1b5e28dac11afdf540b6fe8040646e310d59155858b08957bd857113a471d49e scripts/verify-nas.py
ADDITIONS
}
# Preflight every owned path before deleting any path.
records | while read -r expected relative; do
 parent=$(dirname "$relative")
 while [ "$parent" != . ]; do [ ! -L "$root/$parent" ] || { echo 'Symlink parent refused' >&2; exit 4; }; parent=$(dirname "$parent"); done
 if [ -e "$root/$relative" ] || [ -L "$root/$relative" ]; then
  [ -f "$root/$relative" ] && [ ! -L "$root/$relative" ] && [ "$(hash "$root/$relative")" = "$expected" ] || { echo "Changed owned file refused: $relative" >&2; exit 4; }
 fi
done
records | while read -r expected relative; do
 rm -f -- "$root/$relative"
 parent=$(dirname "$relative")
 while [ "$parent" != . ]; do rmdir "$root/$parent" 2>/dev/null || break; parent=$(dirname "$parent"); done
done
printf 'ROLLBACK: pristine tracked bytes preserved; owned NAS additions removed; user data untouched\n'

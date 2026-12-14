#!/bin/sh
# Test generated release assets without accessing GitHub or the real home.
set -eu
export DIST=${1:?release directory required}
export TAG=${2:?release tag required}
work=$(mktemp -d "${TMPDIR:-/tmp}/hs-test.XXXXXXXX")
export HOME="$work/home"
export PATH="$work:$PATH"
unset HS_INSTALL_DIR
cat > "$work/curl" <<'MOCK'
#!/bin/sh
set -eu
while [ "$1" != -o ]; do shift; done
case "$3" in
    "https://github.com/youpele52/harness-sync/releases/download/$TAG/hs-"*) ;;
    *) exit 2 ;;
esac
cp "$DIST/${3##*/}" "$2"
if [ "${CORRUPT:-}" = yes ]; then printf bad >> "$2"; fi
MOCK
chmod +x "$work/curl"
sh < "$DIST/install.sh"
test "$("$HOME/.local/bin/hs" --version)" = "$TAG"
if sh < "$DIST/install.sh"; then echo 'Replaced existing hs' >&2; exit 1; fi
export HS_INSTALL_DIR="$work/custom bin"
if CORRUPT=yes sh < "$DIST/install.sh"; then echo 'Installed corrupt binary' >&2; exit 1; fi
test ! -e "$HS_INSTALL_DIR/hs"
sh < "$DIST/install.sh"
test "$("$HS_INSTALL_DIR/hs" --version)" = "$TAG"

#!/bin/sh
# Exercise the packaged curl installer with isolated homes and offline assets.
set -eu
export DIST=${1:?release directory required}
export TAG=${2:?release tag required}
work=$(mktemp -d "${TMPDIR:-/tmp}/hs-test.XXXXXXXX")
if [ -n "${HS_TEST_PREVIOUS:-}" ]; then
    cp "$HS_TEST_PREVIOUS" "$work/previous"
else
    cp skills/harness-sync/SKILL.md "$work/previous.md"
    printf '\nOld bundled content for upgrade tests.\n' >> "$work/previous.md"
    printf '{"Replace":{"skills/harness-sync/SKILL.md":"%s/previous.md"}}' "$work" > "$work/overlay.json"
    go build -mod=readonly -overlay "$work/overlay.json" -ldflags '-X harness-sync/internal/cli.Version=v0.0.0' -o "$work/previous" ./cmd/hs
fi
chmod 700 "$work/previous"
export HOME="$work/home" XDG_CONFIG_HOME="$work/home/.config" PATH="$work:$PATH"
unset GROK_HOME GEMINI_CLI_HOME
export CLAUDE_CONFIG_DIR="$HOME/.claude" CODEX_HOME="$HOME/.codex" PI_CODING_AGENT_DIR="$HOME/.pi/agent"
export HS_STATE_DIR="$work/private state"
unset HS_INSTALL_DIR HS_UPGRADE CORRUPT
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
fail() { echo "$*" >&2; exit 1; }
reject() { if sh < "$DIST/install.sh"; then fail 'Unexpected installer success'; fi; }
sha() {
    if command -v sha256sum >/dev/null 2>&1; then sha256sum < "$1"; else shasum -a 256 < "$1"; fi | cut -d ' ' -f1
}
sh < "$DIST/install.sh"
test "$("$HOME/.local/bin/hs" --version)" = "$TAG"
test ! -e "$HS_STATE_DIR"
reject
export HS_INSTALL_DIR="$work/custom bin"
if CORRUPT=yes sh < "$DIST/install.sh"; then fail 'Installed corrupt binary'; fi
test ! -e "$HS_INSTALL_DIR/hs"
export HS_UPGRADE=1
reject
mkdir -p "$HS_INSTALL_DIR"
hs="$HS_INSTALL_DIR/hs"
printf 'unknown' > "$hs"
reject
test "$(cat "$hs")" = unknown
mv "$hs" "$work/foreign"
ln -s "$work/foreign" "$hs"
reject
unlink "$hs"
HS_UPGRADE=0 "$work/previous" __install-release "$HS_INSTALL_DIR" v0.0.0 "$(sha "$work/previous")"
for target in opencode claude-code codex; do
    "$hs" skill install --target "$target" --state-dir "$HS_STATE_DIR" --yes
done
original="$XDG_CONFIG_HOME/opencode/skills/harness-sync/SKILL.md"
custom="$CLAUDE_CONFIG_DIR/skills/harness-sync/SKILL.md"
missing="$HOME/.agents/skills/harness-sync"
grep -q 'Old bundled content' "$original"
printf '\nPersonal notes\n' >> "$custom"
cp "$custom" "$work/custom.md"
mv "$missing" "$work/removed"
mkdir -p "$HOME/.grok/skills"
printf '#!/bin/sh\nexit 0\n' > "$work/grok"; chmod +x "$work/grok"
touch "$HS_STATE_DIR/watch-active.json"
reject
mv "$HS_STATE_DIR/watch-active.json" "$work/stopped"
if CORRUPT=yes sh < "$DIST/install.sh"; then fail 'Upgraded to corrupt binary'; fi
cmp "$hs" "$work/previous"
grep -q 'Old bundled content' "$original"
cp "$hs" "$work/lookalike"
mv "$hs" "$work/saved"; mv "$work/lookalike" "$hs"
reject
mv "$hs" "$work/lookalike"; mv "$work/saved" "$hs"
# Fail the registration commit after the binary upgrade. The old skill must
# survive and a second run of the same version must repair it.
touch "$HS_STATE_DIR/skill-registrations.json.tmp"
reject
test "$("$hs" --version)" = "$TAG"
grep -q 'Old bundled content' "$original"
mv "$HS_STATE_DIR/skill-registrations.json.tmp" "$work/blocked-receipt"
sh < "$DIST/install.sh"
test "$("$hs" --version)" = "$TAG"
cmp "$work/previous" "$HS_INSTALL_DIR"/.hs-install/previous-*
if grep -q 'Old bundled content' "$original"; then fail 'Registered skill did not refresh'; fi
cmp "$custom" "$work/custom.md"
test ! -e "$missing" && test ! -e "$HOME/.grok/skills/harness-sync" || fail 'Upgrade expanded target scope'
sh < "$DIST/install.sh"
cmp "$work/previous" "$HS_INSTALL_DIR"/.hs-install/previous-*
printf bad >> "$hs"
reject
if [ -n "${HS_TEST_LEGACY:-}" ]; then
    export HS_INSTALL_DIR="$work/legacy"
    mkdir "$HS_INSTALL_DIR"; cp "$HS_TEST_LEGACY" "$HS_INSTALL_DIR/hs"
    sh < "$DIST/install.sh"
    test "$("$HS_INSTALL_DIR/hs" --version)" = "$TAG"
fi
printf 'Verified offline installation and upgrade to %s.\n' "$TAG"

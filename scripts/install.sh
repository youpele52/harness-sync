#!/bin/sh
# Release packaging replaces the tag and checksums. Run only a complete script.
install_hs() (
    set -eu
    tag='@TAG@'
    case "$(uname -s)" in
        Darwin) os=darwin ;;
        Linux) os=linux ;;
        *) echo 'Unsupported operating system. For Windows use install.ps1.' >&2; exit 1 ;;
    esac
    case "$(uname -m)" in
        x86_64|amd64) arch=amd64 ;;
        arm64|aarch64) arch=arm64 ;;
        *) echo 'Only x86-64 and ARM64 are supported.' >&2; exit 1 ;;
    esac
    asset="hs-$os-$arch"
    case "$asset" in
        hs-darwin-amd64) expected='@hs-darwin-amd64@' ;;
        hs-darwin-arm64) expected='@hs-darwin-arm64@' ;;
        hs-linux-amd64) expected='@hs-linux-amd64@' ;;
        hs-linux-arm64) expected='@hs-linux-arm64@' ;;
    esac
    if [ "${#expected}" -ne 64 ]; then
        echo 'Use install.sh from a published harness-sync release.' >&2
        exit 1
    fi
    dir=${HS_INSTALL_DIR:-"$HOME/.local/bin"}
    case "$dir" in /*) ;; *) echo 'HS_INSTALL_DIR must be absolute.' >&2; exit 1 ;; esac
    case "${HS_UPGRADE:-0}" in
        0) ;;
        1) if [ ! -f "$dir/hs" ] || [ -L "$dir/hs" ]; then
               echo 'Upgrade requires an existing regular hs binary.' >&2; exit 1
           fi ;;
        *) echo 'HS_UPGRADE must be 0 or 1.' >&2; exit 1 ;;
    esac
    if [ "${HS_UPGRADE:-0}" = 0 ] && { [ -e "$dir/hs" ] || [ -L "$dir/hs" ]; }; then
        echo "Refusing to overwrite $dir/hs. Use HS_UPGRADE=1 for a verified upgrade." >&2
        exit 1
    fi
    mkdir -p "$dir"
    tmp=$(mktemp -d "$dir/.hs-install.XXXXXXXX")
    trap 'rm -f "$tmp/hs"; rmdir "$tmp"' EXIT
    trap 'exit 1' INT TERM HUP
    curl -qfsSL --proto '=https' --retry 3 -o "$tmp/hs" \
        "https://github.com/youpele52/harness-sync/releases/download/$tag/$asset"
    if command -v sha256sum >/dev/null 2>&1; then
        result=$(sha256sum < "$tmp/hs")
    elif command -v shasum >/dev/null 2>&1; then
        result=$(shasum -a 256 < "$tmp/hs")
    else
        echo 'Install sha256sum or shasum to verify the binary.' >&2
        exit 1
    fi
    if [ "${result%% *}" != "$expected" ]; then
        echo "SHA-256 mismatch for $asset. Nothing installed." >&2
        exit 1
    fi
    chmod 700 "$tmp/hs"
    "$tmp/hs" __install-release "$dir" "$tag" "$expected"
    case ":$PATH:" in
        *":$dir:"*) ;;
        *) printf 'Add %s to PATH before running hs.\n' "$dir" ;;
    esac
    printf '%s\n' 'Preview with: hs --dry-run'
)

install_hs

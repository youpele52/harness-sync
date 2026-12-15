#!/bin/sh
# Run from the repository root. Never reuse a directory with old release assets.
set -eu
tag=${1:?provide vMAJOR.MINOR.PATCH}
out=${2:?provide a new absolute output directory}
case "$tag" in *[!0-9.v]*) echo 'Invalid version' >&2; exit 1 ;; esac
printf '%s\n' "$tag" | grep -Eq '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' || exit 1
case "$out" in /*) ;; *) echo 'Output directory must be absolute.' >&2; exit 1 ;; esac
mkdir "$out"
for os in darwin linux windows; do
    for arch in amd64 arm64; do
        name="hs-$os-$arch"
        if [ "$os" = windows ]; then name="$name.exe"; fi
        CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -mod=readonly -trimpath \
            -ldflags "-s -w -X harness-sync/internal/cli.Version=$tag" -o "$out/$name" ./cmd/hs
    done
done
(
    cd "$out"
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum hs-* > SHA256SUMS
    else
        shasum -a 256 hs-* > SHA256SUMS
    fi
)
test "$(wc -l < "$out/SHA256SUMS" | tr -d ' ')" = 6
for installer in install.sh install.ps1; do
    awk -v tag="$tag" '
        NR == FNR { checksums["@" $2 "@"] = $1; next }
        { gsub(/@TAG@/, tag); for (name in checksums) gsub(name, checksums[name]); print }
    ' "$out/SHA256SUMS" "scripts/$installer" > "$out/$installer"
    if grep -Eq '@(TAG|hs-[^@]+)@' "$out/$installer"; then exit 1; fi
done

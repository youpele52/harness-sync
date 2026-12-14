# All validation recipes require explicit files or packages. They do not
# silently expand to repository-wide checks.
set positional-arguments

default:
    @just --list

# Format only the supplied Go files.
fmt +files:
    gofmt -w "$@"

# Check formatting only for the supplied Go files.
format-check +files:
    @unformatted="$(gofmt -l "$@")" || exit $?; if [ -n "$unformatted" ]; then printf '%s\n' "$unformatted"; exit 1; fi

# Verify the 400-line limit only for the supplied Go files.
lines +files:
    @for file in "$@"; do count="$(wc -l < "$file")" || exit $?; if [ "$count" -gt 400 ]; then printf '%s: %s lines (maximum 400)\n' "$file" "$count"; exit 1; fi; done

# Go-vet lint only for the supplied packages; not a replacement for other linters.
lint +packages:
    go vet "$@"

# Vet only the supplied packages.
vet +packages:
    go vet "$@"

# Run race-enabled tests only for the supplied packages.
test +packages:
    go test -race "$@"

# Run native tests without the race detector for the supplied packages. This
# does not replace the separately required race-enabled checks.
test-native +packages:
    go test "$@"

# Run a named benchmark in one explicitly selected package.
bench package pattern:
    go test "$1" -run '^$' -bench "$2"

# Cross-vet only explicitly supplied packages; this does not run native tests.
cross-vet os arch +packages:
    os="$1"; arch="$2"; shift 2; GOOS="$os" GOARCH="$arch" go vet "$@"

# Cross-compile one package's tests to a specified path without running them.
cross-test-build os arch package output:
    GOOS="$1" GOARCH="$2" go test -c -o "$4" "$3"

# Run the CLI with explicitly supplied arguments; writes require authorization.
run *args:
    go run ./cmd/harness-sync "$@"

# Run the equivalent short-name CLI with explicitly supplied arguments.
run-hs *args:
    go run ./cmd/hs "$@"

# Build either CLI to an explicitly supplied output path.
build output:
    go build -o "$1" ./cmd/harness-sync

build-hs output:
    go build -o "$1" ./cmd/hs

# Explicitly install both executables into Go's configured bin directory.
# This can overwrite existing binaries with the same names; review first.
install:
    go install ./cmd/harness-sync ./cmd/hs

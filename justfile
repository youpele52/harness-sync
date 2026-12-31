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

# Run native tests for the supplied packages without the race detector.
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

# Preview with `just dry-run`: Grok skips MCP-restricted agents; Muse agent files cannot restrict delegation.
sync *args:
    @go run ./cmd/hs "$@"

# Keep existing entry points for compatibility.
alias run := sync
alias hs := sync
alias run-hs := sync

# Show detected installations, sync selection and config paths without launching harnesses.
detect *args:
    @just sync detect "$@"

# Show, set or reset the default source.
source *args:
    @if [ "$#" -eq 0 ]; then set -- --help; fi; just sync source "$@"

# Preview changes without writing files. Offline adapters: just dry-run --target droid or --target kiro (V3).
dry-run *args:
    @for arg in "$@"; do case "$arg" in --dry-run=*|-dry-run=*) echo 'Cannot override dry-run mode.' >&2; exit 2 ;; esac; done
    @just sync --dry-run "$@"

# Check for drift without applying changes.
status *args:
    @for arg in "$@"; do case "$arg" in --status=*|-status=*) echo 'Cannot override status mode.' >&2; exit 2 ;; esac; done
    @just sync --status "$@"

# Inspect the source without syncing.
inventory *args:
    @just sync inventory "$@"

# Compare the Python manifest without modifying it.
legacy-inspect *args:
    @just sync legacy-inspect "$@"

# Import independent items into the saved default. Add --dry-run to preview.
import-from harness="" *args:
    @case "$1" in ""|-h|--help) just sync --help ;; *) just sync --import-from "$@" ;; esac

# Check or update the installed hs, not the temporary go run executable.
update *args:
    @go run ./cmd/hs __update-installed "$@"

# Show the local CLI version.
version *args:
    @just sync version "$@"

# Show the local CLI's help, not Just's help.
help:
    @just sync --help

# Build either CLI to an explicitly supplied output path.
build output:
    go build -o "$1" ./cmd/harness-sync

# Build hs to an explicitly supplied output path.
build-hs output:
    go build -o "$1" ./cmd/hs

# Install both executables into Go's bin directory; may overwrite existing binaries.
install:
    go install ./cmd/harness-sync ./cmd/hs

# Install only hs from source. Check the destination for an existing binary first.
install-hs:
    go install ./cmd/hs

# Build release assets in a new absolute directory, without publishing.
package-release tag output:
    sh scripts/package-release.sh "$1" "$2"

# Test a packaged installer against local assets without using GitHub.
test-install output tag:
    sh scripts/test-install.sh "$1" "$2"

# Check local sync health without applying changes.
doctor *args:
    @just sync doctor "$@"

# Validate authored definitions and portability.
validate *args:
    @just sync validate "$@"

# Compare planned native outputs with existing files.
diff *args:
    @just sync diff "$@"

# Review sync history, undo a change or recover an interrupted run.
rollback *args:
    @just sync rollback "$@"

# Read or manage the bundled guide. Pipe the output for raw Markdown.
skill *args:
    @just sync skill "$@"

# Monitor a source in the foreground. Add --dry-run to avoid writes.
watch *args:
    @just sync watch "$@"

# Review a diagnostic or copy its prompt and open an empty CLI.
assist *args:
    @just sync assist "$@"

# Choose the assistance harness without changing the synchronization source.
harness *args:
    @just sync harness "$@"

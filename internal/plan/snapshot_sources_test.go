package plan

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestSnapshotSourcesBindsDistinctRootsDeterministically(t *testing.T) {
	base := t.TempDir()
	first, second := filepath.Join(base, "config"), filepath.Join(base, "skills")
	for _, root := range []string{first, second} {
		if err := os.Mkdir(root, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "same-name"), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a, identities, err := SnapshotSourcesWithIdentities([]string{second, first})
	if err != nil {
		t.Fatal(err)
	}
	b, reorderedIdentities, err := SnapshotSourcesWithIdentities([]string{first, second})
	if err != nil || !reflect.DeepEqual(a, b) || !reflect.DeepEqual(identities, reorderedIdentities) || len(a) != 4 || len(identities) != 2 || identities[0].Value == "" || identities[1].Value == "" {
		t.Fatalf("snapshots %+v %+v, identities %+v: %v", a, b, identities, err)
	}
	resolvedFirst, err := ResolvePath(first)
	if err != nil {
		t.Fatal(err)
	}
	resolvedSecond, err := ResolvePath(second)
	if err != nil {
		t.Fatal(err)
	}
	primary, additional := "", ""
	for _, entry := range identities {
		if entry.Path == resolvedFirst {
			primary = entry.Value
		}
		if entry.Path == resolvedSecond {
			additional = entry.Value
		}
	}
	if primary == "" || additional == "" {
		t.Fatalf("root identities missing: %+v", identities)
	}
	input := ApprovalInput{Source: "codex", SourceRoot: resolvedFirst, SourceRootIdentity: primary, SourceRoots: []Entry{{Path: resolvedSecond, Value: additional}}, Inventory: a, ManifestGeneration: "absent"}
	before, err := ApprovalID(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(second, "same-name"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	input.Inventory, err = SnapshotSources([]string{first, second})
	if err != nil {
		t.Fatal(err)
	}
	after, err := ApprovalID(input)
	if err != nil || before == after {
		t.Fatalf("source change did not alter fingerprint: %v", err)
	}
}

func TestSnapshotSourcesCaseAliasesAreOrderIndependent(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("case aliases are platform-specific")
	}
	base := t.TempDir()
	upper, lower := filepath.Join(base, "MixedCase"), filepath.Join(base, "mixedcase")
	if err := os.Mkdir(upper, 0700); err != nil {
		t.Fatal(err)
	}
	a, aErr := os.Stat(upper)
	b, bErr := os.Stat(lower)
	if aErr != nil || bErr != nil || !os.SameFile(a, b) {
		t.Skip("fixture filesystem is case-sensitive")
	}
	first, firstRoots, err := SnapshotSourcesWithIdentities([]string{upper, lower})
	if err != nil {
		t.Fatal(err)
	}
	second, secondRoots, err := SnapshotSourcesWithIdentities([]string{lower, upper})
	if err != nil || !reflect.DeepEqual(first, second) || !reflect.DeepEqual(firstRoots, secondRoots) {
		t.Fatalf("case alias ordering differs: %v", err)
	}
}

func TestSnapshotSourcesAllowsSharedRootsButRejectsSymlinks(t *testing.T) {
	if _, err := SnapshotSources(nil); err == nil {
		t.Fatal("missing source roots accepted")
	}
	root := t.TempDir()
	one, err := SnapshotSources([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	shared, err := SnapshotSources([]string{root, root})
	if err != nil || !reflect.DeepEqual(one, shared) {
		t.Fatalf("shared source roots: %v", err)
	}
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := SnapshotSources([]string{root, nested}); err != nil {
		t.Fatalf("nested read-only roots: %v", err)
	}
	if _, err := SnapshotSources([]string{"relative"}); err == nil {
		t.Fatal("relative root accepted")
	}
	if _, err := SnapshotSources([]string{filepath.Join(root, "missing")}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing source error not preserved: %v", err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := SnapshotSources([]string{alias}); err == nil {
		t.Fatal("symlinked source root accepted")
	}
}

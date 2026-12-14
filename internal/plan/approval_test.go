package plan

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestApprovalIDBindsPlanAndIsOrderIndependent(t *testing.T) {
	root := t.TempDir()
	source, a, b := filepath.Join(root, "source"), filepath.Join(root, "a"), filepath.Join(root, "b")
	base := ApprovalInput{Source: "opencode", SourceRoot: source, SourceRootIdentity: "fixture-root", ManifestGeneration: "absent", Destinations: []Entry{{b, "b"}, {a, "a"}}, Inventory: []Entry{{filepath.Join(source, "a"), "sha256:one"}}, Preconditions: []Entry{{a, "absent"}}}
	id, err := ApprovalID(base)
	if err != nil {
		t.Fatal(err)
	}
	reordered := base
	reordered.Destinations = []Entry{{a, "a"}, {b, "b"}}
	other, err := ApprovalID(reordered)
	if err != nil || id != other {
		t.Fatalf("ordering changed ID: %s %s %v", id, other, err)
	}
	if base.Destinations[0].Path != b {
		t.Fatal("mutated input")
	}
	variants := []ApprovalInput{base, base, base, base, base, base, base, base, base, base, base, base, base}
	variants[0].Source = "pi"
	variants[1].SourceRoot = filepath.Join(root, "elsewhere")
	variants[2].ManifestGeneration = "next"
	variants[3].Prune = true
	variants[4].Bootstrap = true
	variants[5].Inventory = []Entry{{filepath.Join(source, "a"), "sha256:two"}}
	variants[6].Destinations = []Entry{{filepath.Join(root, "different"), "a"}}
	variants[7].Preconditions = []Entry{{a, "changed"}}
	variants[8].PreparePiAgents = true
	variants[9].PiCapability = PiCapability{Status: "unverified", CheckedScope: "user settings"}
	variants[10].SourceRoots = []Entry{{Path: filepath.Join(root, "other-root"), Value: "source-identity"}}
	variants[11].SourceRootIdentity = "replacement-root"
	variants[12].SkipUnrequested = true
	for _, variant := range variants {
		got, err := ApprovalID(variant)
		if err != nil || got == id {
			t.Fatalf("plan change not bound: %v %v", variant, err)
		}
	}
}

func TestApprovalIDRejectsCaseAmbiguousPathsWhereRelevant(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("case folding is platform-specific")
	}
	root := t.TempDir()
	input := ApprovalInput{Source: "opencode", SourceRoot: root, SourceRootIdentity: "fixture-root", ManifestGeneration: "absent", Destinations: []Entry{{Path: filepath.Join(root, "Target"), Value: "one"}, {Path: filepath.Join(root, "target"), Value: "two"}}}
	if _, err := ApprovalID(input); err == nil {
		t.Fatal("case-ambiguous target paths accepted")
	}
}

func TestApprovalIDRejectsAmbiguousInputs(t *testing.T) {
	root := t.TempDir()
	valid := ApprovalInput{Source: "opencode", SourceRoot: filepath.Join(root, "source"), SourceRootIdentity: "fixture-root", ManifestGeneration: "absent"}
	for _, entries := range [][]Entry{{{"", "v"}}, {{filepath.Join(root, "x"), ""}}, {{"x", "a"}, {"x", "b"}}, {{"../escape", "v"}}, {{"relative", "v"}, {filepath.Join(root, "absolute"), "v"}}} {
		input := valid
		input.Inventory = entries
		if _, err := ApprovalID(input); err == nil {
			t.Fatalf("accepted %v", entries)
		}
	}
	for _, bad := range []string{"relative", filepath.Join(root, "x") + string(filepath.Separator) + ".."} {
		input := valid
		input.SourceRoot = bad
		if _, err := ApprovalID(input); err == nil {
			t.Fatalf("accepted source root %q", bad)
		}
		input = valid
		input.Destinations = []Entry{{Path: bad, Value: "fixture"}}
		if _, err := ApprovalID(input); err == nil {
			t.Fatalf("accepted target path %q", bad)
		}
	}
	unverifiedPrune := valid
	unverifiedPrune.Prune, unverifiedPrune.SkipUnrequested = true, true
	if _, err := ApprovalID(unverifiedPrune); err == nil {
		t.Fatal("prune accepted for unverified source")
	}
	for _, identity := range []string{"unknown", "unverified", "not_checked", "absent", " "} {
		input := valid
		input.SourceRootIdentity = identity
		if _, err := ApprovalID(input); err == nil {
			t.Fatalf("unverified primary identity accepted: %q", identity)
		}
	}
	unverifiedAdditional := valid
	unverifiedAdditional.SourceRoots = []Entry{{Path: filepath.Join(root, "additional"), Value: "unknown"}}
	if _, err := ApprovalID(unverifiedAdditional); err == nil {
		t.Fatal("unverified additional root accepted")
	}
	missingIdentity := valid
	missingIdentity.SourceRootIdentity = ""
	if _, err := ApprovalID(missingIdentity); err == nil {
		t.Fatal("accepted missing source-root identity")
	}
	if _, err := ApprovalID(ApprovalInput{}); err == nil {
		t.Fatal("accepted empty plan")
	}
}

package plan

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestPiCaseVariantDoesNotAssumePathEquivalence(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("case aliases are platform-specific")
	}
	base := t.TempDir()
	left, right := filepath.Join(base, "Missing"), filepath.Join(base, "missing")
	equal, known, err := equivalentPiSetting(left, right)
	if err == nil || known || equal {
		t.Fatalf("unverified case alias equal=%v known=%v err=%v", equal, known, err)
	}
}

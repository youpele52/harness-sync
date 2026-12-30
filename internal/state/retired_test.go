package state

import (
	"path/filepath"
	"strings"
	"testing"
)

const oldCursorManifest = `{"managed_by":"harness-sync","version":1,"generation":"g","last_transaction":"t","last_applied_source":"cursor","last_applied_roots":[{"path":"ROOT","identity":"x"}],"entries":[],` +
	`"imports":[{"from":"cursor","root":"ROOT","into":"claude-code","name":"a","output":{"destination":"DEST","kind":"file","identity":"y","content_sha256":"HASH"}}]}`

func TestRetiredHarnessIsReadButNeverChosen(t *testing.T) {
	const message = "Cursor is no longer supported. Use grok instead."
	if !Known("cursor") || Active("cursor") || !Retired("cursor") || RetiredDisplayName("cursor") != "Cursor" || strings.Join(RetiredNames(), " ") != "cursor gemini" {
		t.Fatal("cursor is not retired")
	}
	for _, name := range []string{"grok", "antigravity", "muse", "omp"} {
		if !Active(name) || !Known(name) || Retired(name) || RetiredError(name) != nil {
			t.Error(name, "is not active")
		}
	}
	if err := RetiredError("gemini"); Active("gemini") || !Known("gemini") || RetiredDisplayName("gemini") != "Gemini CLI" || err == nil || err.Error() != "Gemini CLI is no longer supported. Use antigravity or muse instead." {
		t.Fatal("gemini is not retired", err)
	}
	if Known("unknown") || Known("") || RetiredError("") != nil {
		t.Fatal("unknown names accepted")
	}
	old, err := ParsePreference([]byte(`{"version":1,"source":"cursor"}`), false)
	if err != nil || old.Source != "cursor" {
		t.Fatal(old, err)
	}
	_, choose := NewPreference("cursor")
	_, fallback := ResolveSource(old, "")
	_, override := ResolveSource(Preference{Version: 1}, "cursor")
	for _, err := range []error{choose, fallback, override, RetiredError("cursor")} {
		if err == nil || err.Error() != message {
			t.Error(err)
		}
	}
	if source, err := ResolveSource(old, "codex"); err != nil || source != "codex" {
		t.Fatal(source, err)
	}
	if _, err := EncodePreference(old); err == nil {
		t.Fatal("wrote a retired default")
	}
	dir := t.TempDir()
	text := strings.NewReplacer("ROOT", jsonPath(dir), "DEST", jsonPath(dir+string(filepath.Separator)+"a.md"), "HASH", strings.Repeat("a", 64)).Replace(oldCursorManifest)
	m, err := ParseManifest([]byte(text))
	if err != nil || m.LastAppliedSource != "cursor" || m.Imports[0].From != "cursor" {
		t.Fatal(m, err)
	}
	if _, err := ParseManifest([]byte(strings.Replace(text, `"last_applied_source":"cursor"`, `"last_applied_source":"other"`, 1))); err == nil {
		t.Fatal("unknown source accepted")
	}
}

func jsonPath(path string) string { return strings.ReplaceAll(path, `\`, `\\`) }

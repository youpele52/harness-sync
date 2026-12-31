package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"harness-sync/internal/handoff"
	"harness-sync/internal/model"
	"harness-sync/internal/syncer"
)

func TestAssistOneSelection(t *testing.T) {
	for _, name := range assistantNames {
		for _, ssh := range []bool{false, true} {
			mode := "local"
			if ssh {
				mode = "ssh"
			}
			t.Run(name+"/"+mode, func(t *testing.T) {
				a := describe(syncer.AssistRecord{Operation: "doctor", Code: "health"})
				ui := &answers{t: t, keys: []string{"enter"}}
				var out bytes.Buffer
				var copied, events string
				launch := !model.OfflineAdapter(name)
				method, wantEvents, wantLabel := "", "copy-launch", "Copy prompt and open "+terminalName(name)
				if !launch {
					method, wantEvents, wantLabel = "copy", "copy", "Copy prompt only"
				}
				inspect := func(selected string) assistSession {
					if selected != name {
						t.Fatal(selected)
					}
					return assistSession{handoff.Capability{Harness: name, CanCopy: true, CanLaunch: launch, CanPrefill: name == "opencode" && !ssh, Remote: ssh, Forward: ssh}, func(text string) (bool, error) {
						copied = text
						events += "copy"
						return !ssh, nil
					}, func(draft string) (bool, error) {
						if draft != "" || ui.questions != 0 {
							t.Fatal(draft, ui.questions)
						}
						events += "-launch"
						return true, nil
					}}
				}
				if err := runAssistMenu(&out, ui, *a, name, method, false, inspect); err != nil {
					t.Fatal(err)
				}
				if events != wantEvents || copied != a.text(false) || strings.Contains(out.String(), copied) || strings.Contains(out.String(), "delivery unconfirmed") != ssh || ui.labels[0] != wantLabel {
					t.Fatal(events, copied, ui.labels, out.String())
				}
			})
		}
	}
}

func TestAssistMenuAlternatives(t *testing.T) {
	failure := errors.New("fixture error")
	for _, tc := range []struct {
		method, events     string
		copyErr, launchErr error
	}{
		{"copy-launch", "copy", failure, nil}, {"copy-launch", "copy-launch", nil, failure}, {"copy", "copy", nil, nil}, {"prefill", "draft", nil, nil}, {"display", "", nil, nil},
	} {
		t.Run(tc.method, func(t *testing.T) {
			a := describe(syncer.AssistRecord{Operation: "sync", Code: "conflict", ID: strings.Repeat("a", 32)})
			ui := &answers{t: t, keys: []string{"enter"}}
			if tc.method == "display" {
				ui.keys = append(ui.keys, "Exit")
			}
			var out bytes.Buffer
			var events string
			inspect := func(name string) assistSession {
				return assistSession{handoff.Capability{Harness: name, CanCopy: true, CanLaunch: true, CanPrefill: true}, func(text string) (bool, error) {
					if strings.Contains(text, a.ID) || strings.Contains(text, "another system") || strings.Contains(text, "hs assist show") || !strings.Contains(text, "Confirm the affected state directory") {
						t.Fatal(text)
					}
					events += "copy"
					return tc.copyErr == nil, tc.copyErr
				}, func(text string) (bool, error) {
					if text == "" {
						events += "-launch"
					} else if strings.Contains(text, "conflict") && !strings.Contains(text, a.ID) {
						events += "draft"
					}
					return false, tc.launchErr
				}}
			}
			err := runAssistMenu(&out, ui, *a, "opencode", tc.method, true, inspect)
			failed := tc.copyErr != nil || tc.launchErr != nil
			if (err != nil) != failed || events != tc.events || ui.questions != 0 || strings.Contains(out.String(), "conflict") != (failed || tc.method == "display") {
				t.Fatal(err, events, out.String())
			}
		})
	}
}

func TestAssistPortableCopyStillReviews(t *testing.T) {
	assistFixture(t)
	assistanceJSON(t, 3, "--source", "opencode", "--target", "claude-code")
	ui := answers{t: t}
	out := ui.run(130, "assist", "--portable", "--copy")
	if ui.questions != 1 || !strings.Contains(out, "Do not run local commands") {
		t.Fatal(ui.questions, out)
	}
}

package agentname

import (
	"maps"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func TestAssign(t *testing.T) {
	seven := []string{"scout", "reviewer", "security-reviewer", "task", "sonic", "main", "sub"}
	all := map[string]string{}
	for _, name := range seven {
		all[name] = name + "-custom"
	}
	for _, tc := range []struct {
		name, target string
		sources      []string
		hints        Hints
		want         map[string]string
	}{
		{"all native and reserved", "omp", append(slices.Clone(seven), "writer"), Hints{}, all},
		{"other targets", "claude", seven, Hints{}, nil},
		{"Muse digits", "muse", []string{"python3-expert", "3d", "v10beta-2", "0-9", "one"}, Hints{}, map[string]string{
			"python3-expert": "python-three-expert", "3d": "three-d", "v10beta-2": "v-one-zero-beta-two", "0-9": "zero-nine",
		}},
		{"Muse collisions", "muse", []string{"a2", "a-2", "a-two", "a-two-custom", "general-purpose", "general-purpose-custom", "workflow-subagent"},
			Hints{Occupied: []string{"a-two-custom-two"}}, map[string]string{
				"a-2": "a-two-custom-three", "a2": "a-two-custom-four", "general-purpose": "general-purpose-custom-two", "workflow-subagent": "workflow-subagent-custom",
			}},
		{"Muse receipt", "muse", []string{"writer-custom-2", "runner"}, Hints{Original: map[string]string{"writer-custom-2": "writer", "runner": "run3"}},
			map[string]string{"writer-custom-2": "writer", "runner": "run-three"}},
		{"restore Muse import elsewhere", "codex", []string{"python-three-expert", "three-d"}, Hints{Original: map[string]string{"python-three-expert": "python3-expert"}},
			map[string]string{"python-three-expert": "python3-expert"}},
		{"unknown target", "nope", seven, Hints{}, nil},
		{"existing custom", "omp", []string{"reviewer", "reviewer-custom"}, Hints{}, map[string]string{"reviewer": "reviewer-custom-2"}},
		{"existing custom two", "omp", []string{"reviewer", "reviewer-custom", "reviewer-custom-2"}, Hints{}, map[string]string{"reviewer": "reviewer-custom-3"}},
		{"kept original", "omp", []string{"reviewer", "task"}, Hints{Keep: map[string]bool{"reviewer": true}}, map[string]string{"task": "task-custom"}},
		{"occupied", "omp", []string{"reviewer"}, Hints{Occupied: []string{"reviewer-custom"}}, map[string]string{"reviewer": "reviewer-custom-2"}},
		{"restored original", "codex", []string{"reviewer-custom", "writer"}, Hints{Original: map[string]string{"reviewer-custom": "reviewer"}}, map[string]string{"reviewer-custom": "reviewer"}},
		{"original taken", "codex", []string{"reviewer", "reviewer-custom"}, Hints{Original: map[string]string{"reviewer-custom": "reviewer"}}, nil},
		{"kept original claims its name first", "claude", []string{"reviewer-custom", "reviewer-custom-2"}, Hints{
			Keep:     map[string]bool{"reviewer-custom-2": true},
			Original: map[string]string{"reviewer-custom": "reviewer", "reviewer-custom-2": "reviewer"},
		}, map[string]string{"reviewer-custom-2": "reviewer"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for range 10 {
				rand.Shuffle(len(tc.sources), func(i, j int) { tc.sources[i], tc.sources[j] = tc.sources[j], tc.sources[i] })
				if got := Table(nil).Assign(tc.target, Agent, tc.sources, tc.hints); !maps.Equal(got, tc.want) {
					t.Fatalf("got %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestReasonAndSource(t *testing.T) {
	var names Table
	if names.Reason("omp", Agent, "reviewer") != NativeAgent || names.Reason("omp", Agent, "main") != ReservedName || names.Reason("omp", Agent, "writer") != "" || names.Reason("claude", Agent, "reviewer") != "" {
		t.Fatal("wrong reason")
	}
	for output, want := range map[string]string{
		"reviewer-custom": "reviewer", "reviewer-custom-2": "reviewer", "main-custom-12": "main", "security-reviewer-custom": "security-reviewer",
		"reviewer": "", "writer-custom": "", "reviewer-custom-1": "", "reviewer-custom-02": "", "reviewer-custom-x": "",
	} {
		if got, ok := names.Source("omp", Agent, output); got != want || ok != (want != "") {
			t.Errorf("%s: %q %v", output, got, ok)
		}
	}
	if _, ok := names.Source("claude", Agent, "reviewer-custom"); ok {
		t.Fatal("renamed for a target without native names")
	}
}

func TestMuseNames(t *testing.T) {
	var names Table
	if names.Reason("muse", Agent, "v2") != UnsupportedName || names.Reason("muse", Agent, "general-purpose") != NativeAgent ||
		names.Reason("muse", Skill, "v2") != "" || names.Reason("omp", Agent, "v2") != "" {
		t.Fatal("wrong reason for rename")
	}
	if got := names.Assign("muse", Skill, []string{"v2", "web3d", "web3d-custom"}, Hints{}); !maps.Equal(got, map[string]string{"web3d": "web3d-custom-2"}) {
		t.Fatal(got)
	}
	for output, want := range map[string]string{
		"general-purpose-custom": "general-purpose", "workflow-subagent-custom-two": "workflow-subagent",
		"general-purpose-custom-one-zero": "general-purpose", "general-purpose-custom-one": "", "general-purpose-custom-zero-two": "",
		"python-three-expert": "", "python-three-expert-custom-two": "",
	} {
		if got, ok := names.Source("muse", Agent, output); got != want || ok != (want != "") {
			t.Errorf("%s: %q %v", output, got, ok)
		}
	}
}

func TestMentions(t *testing.T) {
	for text, want := range map[string]bool{
		"ask @reviewer.": true, "@reviewer": true, "`@agent::reviewer`": true, "use `reviewer`": true, `the "reviewer"`: true,
		"the reviewer agent": true, "a reviewer subagent,": true, "reviewer\nagent": true, "“reviewer”": true,
		"the reviewer": false, "@reviewer-custom": false, "`reviewer-custom`": false, "security-reviewer agent": false,
		"me@reviewer": false, "`run reviewer`": false, "reviewer agents": false, "reviewers agent": false, "": false,
	} {
		if got := Mentions(Agent, text, "reviewer"); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
	changed := map[string]string{"reviewer": "reviewer-custom", "task": "task-custom"}
	got := MentionWarning("task", changed, "Ask @reviewer", "the task agent")
	if !strings.Contains(got, "`task` still mentions `reviewer` (now `reviewer-custom`);") {
		t.Fatal(got)
	}
	if got := MentionWarning("reviewer", changed, "I am the reviewer agent. Do the main task."); got != "" {
		t.Fatal(got)
	}
}

func TestKindsAreSeparate(t *testing.T) {
	names := Table{"codex": {Agent: {"plan": NativeAgent}, Skill: {"doctor": NativeSkill}}}
	sources := []string{"plan", "doctor", "doctor-custom"}
	if got := names.Assign("codex", Agent, sources, Hints{}); !maps.Equal(got, map[string]string{"plan": "plan-custom"}) {
		t.Fatal(got)
	}
	if got := names.Assign("codex", Skill, sources, Hints{}); !maps.Equal(got, map[string]string{"doctor": "doctor-custom-2"}) {
		t.Fatal(got)
	}
	if _, ok := names.Source("codex", Agent, "doctor-custom"); ok || names.Reason("codex", Skill, "plan") != "" || !names.Has("codex") || names.Has("omp") {
		t.Fatal("kinds or tables mixed")
	}
}

func TestSkillMentions(t *testing.T) {
	for text, want := range map[string]bool{
		"run /plan": true, "/plan": true, "(/plan)": true, "Use $plan.": true, "`/plan`": true, "`plan`": true, "the 'plan'": true, "the plan skill": true, "plan Skill.": true, "see /plan.\nNext": true,
		"the plan": false, "docs/plan": false, "/plan/notes": false, "/plan.md": false, "../plan": false, "~/plan": false, "/plan-custom": false, "$planner": false, "$$plan": false, "plan skills": false, "@plan": false, "my-plan skill": false,
	} {
		if got := Mentions(Skill, text, "plan"); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
	changed := map[string]string{"plan": "plan-custom", "doctor": "doctor-custom"}
	if got := SkillMentionWarning(Skill, "plan", changed, "Run /plan, then /doctor"); got != "skill `plan` still mentions skill `doctor` (now `doctor-custom`); check its text" {
		t.Fatal(got)
	}
	if got := SkillMentionWarning(Agent, "plan", changed, "Run /plan"); got != "agent `plan` still mentions skill `plan` (now `plan-custom`); check its text" {
		t.Fatal(got)
	}
	if got := SkillMentionWarning(Agent, "lead", changed, "No plan here"); got != "" {
		t.Fatal(got)
	}
}

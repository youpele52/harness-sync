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
	if !Table(nil).Has("omp") || len(builtin.names("omp", Skill)) != 0 || len(builtin) != 4 || len(builtin.names("muse", Agent)) != 0 || len(builtin.names("muse", Skill)) != 28 {
		t.Fatal("only omp, grok, antigravity and muse skills have built-in names in this version")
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

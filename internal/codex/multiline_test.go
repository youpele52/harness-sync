package codex

import "testing"

func TestParseMultilineBasicInstructionsPreservesContent(t *testing.T) {
	data := "name = \"review\"\ndescription = \"Review\"\ndeveloper_instructions = \"\"\"\nFirst line  \nA \"quoted\" line and \\u263a.\n# Literal prompt\n\"\"\" # end\n"
	got, err := parseAgentTOML([]byte(data))
	want := "First line  \nA \"quoted\" line and ☺.\n# Literal prompt\n"
	if err != nil || got["developer_instructions"] != want {
		t.Fatalf("instructions %q: %v", got["developer_instructions"], err)
	}
}

func TestParseMultilineContinuationTrimsFollowingWhitespace(t *testing.T) {
	data := "name = \"review\"\ndescription = \"Review\"\ndeveloper_instructions = \"\"\"\nfirst\\  \n  \n  second\n\"\"\"\n"
	got, err := parseAgentTOML([]byte(data))
	if err != nil || got["developer_instructions"] != "firstsecond\n" {
		t.Fatalf("continuation %q: %v", got["developer_instructions"], err)
	}
}

func TestParseMultilineBasicTrailingQuote(t *testing.T) {
	data := "name = \"review\"\ndescription = \"Review\"\ndeveloper_instructions = \"\"\"ends in quote\"\"\"\"\n"
	got, err := parseAgentTOML([]byte(data))
	if err != nil || got["developer_instructions"] != "ends in quote\"" {
		t.Fatalf("fields %+v: %v", got, err)
	}
}

func TestParseMultilineRejectsMalformedForms(t *testing.T) {
	prefix := "name = \"review\"\ndescription = \"Review\"\ndeveloper_instructions = "
	for _, value := range []string{
		"\"\"\"unfinished",
		"\"\"\"invalid \\q\"\"\"",
		"\"\"\"invalid \\ud800\"\"\"",
		"\"\"\"bare\rcarriage\"\"\"",
	} {
		if _, err := parseAgentTOML([]byte(prefix + value)); err == nil {
			t.Fatalf("accepted %q", value)
		}
	}
	if _, err := parseAgentTOML([]byte(prefix + "\"\"\"unterminated")); err == nil {
		t.Fatalf("unterminated: %v", err)
	}
}

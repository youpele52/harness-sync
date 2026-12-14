package codex

import "testing"

func TestParseLiteralStringsWithoutEscapeTranslation(t *testing.T) {
	data := "name = 'review'\ndescription = 'Review \\n literally' # note\ndeveloper_instructions = '''\nKeep \\n and ''quotes'' literal.\n'' # prompt\n'''\n"
	got, err := parseAgentTOML([]byte(data))
	if err != nil || got["description"] != `Review \n literally` || got["developer_instructions"] != "Keep \\n and ''quotes'' literal.\n'' # prompt\n" {
		t.Fatalf("fields %+v: %v", got, err)
	}
}

func TestParseMultilineLiteralTrailingQuote(t *testing.T) {
	data := "name = 'review'\ndescription = 'Review'\ndeveloper_instructions = '''ends in apostrophe''''\n"
	got, err := parseAgentTOML([]byte(data))
	if err != nil || got["developer_instructions"] != "ends in apostrophe'" {
		t.Fatalf("fields %+v: %v", got, err)
	}
}

func TestParseLiteralStringsRejectMalformedForms(t *testing.T) {
	prefix := "name = 'review'\ndescription = 'Review'\ndeveloper_instructions = "
	for _, value := range []string{"'unterminated", "'value' trailing", "'''unterminated", "'bad\x01control'"} {
		if _, err := parseAgentTOML([]byte(prefix + value)); err == nil {
			t.Fatalf("accepted %q", value)
		}
	}
}

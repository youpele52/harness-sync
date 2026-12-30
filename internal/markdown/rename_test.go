package markdown

import (
	"strings"
	"testing"
)

func TestWithNameChangesOnlyTheName(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"plain", "---\nname: plan\ndescription: x\n---\nname: plan\n", "---\nname: plan-custom\ndescription: x\n---\nname: plan\n"},
		{"double", "---\nname: \"plan\"\ndescription: x\n---\n", "---\nname: \"plan-custom\"\ndescription: x\n---\n"},
		{"single", "---\ndescription: x\nname:   'plan'   # mine\n---\n", "---\ndescription: x\nname:   'plan-custom'   # mine\n---\n"},
		{"comment", "---\n# name: other\nname: plan # name: plan\ndescription: x\n---\nB", "---\n# name: other\nname: plan-custom # name: plan\ndescription: x\n---\nB"},
		{"crlf", "---\r\nname: plan\r\ndescription: x\r\n---\r\nBody\r\n", "---\r\nname: plan-custom\r\ndescription: x\r\n---\r\nBody\r\n"},
		{"mixed endings", "---\r\n# a\nname: plan\r\ndescription: x\n---\nBody\r\nend\n", "---\r\n# a\nname: plan-custom\r\ndescription: x\n---\nBody\r\nend\n"},
		{"missing", "---\ndescription: x\n---\nBody\n", "---\nname: plan-custom\ndescription: x\n---\nBody\n"},
		{"missing crlf", "---\r\n# c\r\ndescription: x\r\n---\r\n", "---\r\nname: plan-custom\r\n# c\r\ndescription: x\r\n---\r\n"},
		{"empty", "---\n---\nBody", "---\nname: plan-custom\n---\nBody"},
		{"nested name", "---\nmetadata:\n  name: plan\n  tags: [a, é]\nname: plan\ndescription: é\n---\n", "---\nmetadata:\n  name: plan\n  tags: [a, é]\nname: plan-custom\ndescription: é\n---\n"},
		{"quoted key", "---\n\"name\": plan\ndescription: x\n---\n", "---\n\"name\": plan-custom\ndescription: x\n---\n"},
		{"after block text", "---\ndescription: |\n  name: plan\n\n  more\nname: plan\n---\n", "---\ndescription: |\n  name: plan\n\n  more\nname: plan-custom\n---\n"},
		{"next line", "---\nname:\n  plan\ndescription: x\n---\n", "---\nname:\n  plan-custom\ndescription: x\n---\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := WithName([]byte(tc.in), "plan-custom")
			if err != nil || string(got) != tc.want {
				t.Fatalf("%q %v\nwant %q", got, err, tc.want)
			}
		})
	}
	for _, name := range []string{"123", "yes", "1e5", "null", "true"} {
		if got, err := WithName([]byte("---\nname: plan\ndescription: x\n---\n"), name); err != nil || !strings.Contains(string(got), `name: "`+name+`"`) {
			t.Fatalf("%s: %q %v", name, got, err)
		}
	}
}

func TestWithNameRefusesUnusualYAML(t *testing.T) {
	for name, front := range map[string]string{
		"duplicate": "name: plan\nname: plan\ndescription: x\n", "flow": "{name: plan, description: x}\n",
		"anchor": "name: &n plan\ndescription: *n\n", "alias": "description: &n plan\nname: *n\n", "tag": "name: !!str plan\ndescription: x\n",
		"block": "name: |-\n  plan\ndescription: x\n", "folded": "name: >-\n  plan\ndescription: x\n", "escape": "name: \"pl\\x61n\"\ndescription: x\n",
		"merge": "base: &b {description: x}\n<<: *b\nname: plan\n", "null": "name:\ndescription: x\n", "two lines": "name: plan\n  two\ndescription: x\n",
		"lone carriage return": "# a\rname: plan\ndescription: x\n", "next line character": "# a\u0085name: plan\ndescription: x\n",
		"indented without name": "  description: x\n  other: y\n", "list": "- name: plan\n", "document end": "name: plan\n...\ndescription: x\n",
	} {
		if got, err := WithName([]byte("---\n"+front+"---\nBody\n"), "plan-custom"); err == nil {
			t.Errorf("%s: %q", name, got)
		}
	}
	for _, text := range []string{"no frontmatter", "\ufeff---\nname: plan\n---\n", "---\nname: plan\n"} {
		if got, err := WithName([]byte(text), "plan-custom"); err == nil {
			t.Errorf("%q", got)
		}
	}
}

package jsoncheck

import (
	"strings"
	"testing"
)

func TestValidateUniqueNestedJSON(t *testing.T) {
	cases := []struct {
		data  string
		valid bool
	}{
		{`{"a":[{"b":1},{"b":2}]}`, true},
		{`{"agent":{"review":{},"review":{}}}`, false},
		{`{"agent":{},"agent":{}}`, false},
		{`{"a":1} {"b":2}`, false},
		{"{\"a\":1,\"" + string(rune(92)) + "u0061\":2}", false},
		{strings.Repeat("[", 66) + "0" + strings.Repeat("]", 66), false},
		{"{\"key\":\"" + string([]byte{0xff}) + "\"}", false},
		{"\"" + string(rune(92)) + "ud800\"", false},
		{"\"" + string(rune(92)) + "udc00\"", false},
		{"\"" + string(rune(92)) + "ud83d" + string(rune(92)) + "ude00\"", true},
		{"\"" + string(rune(92)) + string(rune(92)) + "ud800\"", true},
	}
	for _, tc := range cases {
		if err := Validate([]byte(tc.data)); (err == nil) != tc.valid {
			t.Errorf("Validate(%q) = %v", tc.data, err)
		}
	}
}

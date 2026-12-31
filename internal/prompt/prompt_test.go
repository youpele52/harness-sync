package prompt

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
)

func enableTestColor(t *testing.T) {
	t.Helper()
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
}

func TestChooseArrowKeysWrapAndSkipDisabled(t *testing.T) {
	enableTestColor(t)
	choices := []Choice{{Label: "first"}, {Label: strings.Repeat("long label ", 40), Disabled: true}, {Label: "last"}}
	var output bytes.Buffer
	got, err := choose(strings.NewReader("\x1b[B\x1b[B\r"), &output, "Pick", choices, 0, false)
	if err != nil {
		t.Fatalf("choose returned error: %v", err)
	}
	if got != 0 {
		t.Fatalf("choose returned %d, want wrap to 0", got)
	}
	text := output.String()
	if !strings.Contains(text, "   1) first") || !strings.Contains(text, "\x1b[36m > 3) last") || !strings.Contains(text, "\x1b[36m > 1) first") {
		t.Fatalf("arrow navigation did not redraw old and new rows: %q", text)
	}
}

func TestChooseNumberAndPlainFallback(t *testing.T) {
	var output bytes.Buffer
	got, err := choose(strings.NewReader("3\n"), &output, "Pick", []Choice{{Label: "one"}, {Label: "blocked", Disabled: true}, {Label: "three"}}, 0, true)
	if err != nil || got != 2 {
		t.Fatalf("choose returned (%d, %v), want (2, nil)", got, err)
	}
	if !strings.Contains(output.String(), "Number + Enter selects; Ctrl+C cancels: ") {
		t.Fatalf("plain prompt missing numbered instructions: %q", output.String())
	}
}

func TestInvalidNumberDoesNotAcceptInitialChoice(t *testing.T) {
	var output bytes.Buffer
	got, err := choose(strings.NewReader("9\r2\r"), &output, "Pick", []Choice{{Label: "first"}, {Label: "second"}}, 0, true)
	if err != nil || got != 1 {
		t.Fatalf("choose returned (%d, %v), want valid second choice", got, err)
	}
	if !strings.Contains(output.String(), "Invalid choice") {
		t.Fatalf("invalid choice was not reported: %q", output.String())
	}
}

func TestChooseCancellation(t *testing.T) {
	for name, input := range map[string]string{"Ctrl+C": "\x03", "Escape": "\x1b", "EOF": "", "Partial escape EOF": "\x1b["} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			_, err := choose(strings.NewReader(input), &out, "Pick", []Choice{{Label: "one"}}, 0, false)
			if !strings.HasSuffix(out.String(), "\r\n") {
				t.Fatal("canceled prompt left cursor on the same line")
			}
			if !errors.Is(err, ErrCanceled) {
				t.Fatalf("choose error = %v, want ErrCanceled", err)
			}
		})
	}
}

func TestConfirmDefaultsNoAndAcceptsYes(t *testing.T) {
	for _, test := range []struct {
		input string
		want  bool
	}{{input: "\r", want: false}, {input: "y\r", want: true}, {input: "N\r", want: false}, {input: "yes\r", want: true}, {input: "maybe\r", want: false}} {
		var output bytes.Buffer
		got, err := confirm(strings.NewReader(test.input), &output)
		if err != nil || got != test.want {
			t.Fatalf("confirm(%q) = (%t, %v), want (%t, nil)", test.input, got, err, test.want)
		}
	}
}

func TestConfirmCancellation(t *testing.T) {
	for name, input := range map[string]string{"Ctrl+C": "\x03", "Escape": "\x1b", "EOF": ""} {
		t.Run(name, func(t *testing.T) {
			_, err := confirm(strings.NewReader(input), &bytes.Buffer{})
			if !errors.Is(err, ErrCanceled) {
				t.Fatalf("confirm error = %v, want ErrCanceled", err)
			}
		})
	}
}

func TestTerminalIsNilWhenOutputIsNotTerminal(t *testing.T) {
	t.Setenv("CI", "")
	if ui := Terminal(&bytes.Buffer{}); ui != nil {
		t.Fatal("Terminal returned UI for non-terminal output")
	}
}

func TestChooseRedrawsBothRowsForNumberSelection(t *testing.T) {
	enableTestColor(t)
	choices := []Choice{{Label: "first"}, {Label: "second"}, {Label: "unavailable", Disabled: true}}
	var output bytes.Buffer
	got, err := choose(strings.NewReader("2\r"), &output, "Pick", choices, 0, false)
	if err != nil || got != 1 {
		t.Fatalf("choose returned (%d, %v), want (1, nil)", got, err)
	}
	text := output.String()
	if !strings.Contains(text, "\x1b[36m > 1) first\x1b[0m") || !strings.Contains(text, "\x1b[36m > 2) second\x1b[0m") {
		t.Fatalf("number selection did not repaint old and new active rows: %q", text)
	}
}

func TestChooseBackspaceAndInvalidNumber(t *testing.T) {
	var output bytes.Buffer
	got, err := choose(strings.NewReader("9\r2\b1\r"), &output, "Pick", []Choice{{Label: "one"}, {Label: "two"}}, 0, true)
	if err != nil || got != 0 {
		t.Fatalf("choose returned (%d, %v), want (0, nil)", got, err)
	}
	if !strings.Contains(output.String(), "Invalid choice") {
		t.Fatalf("invalid numeric entry was not reported: %q", output.String())
	}
}

func TestDisabledRowsHaveNoDashAndTrailingRowsHaveNoNumbers(t *testing.T) {
	choices := []Choice{{Label: "one"}, {Label: "unavailable", Disabled: true}, {Label: "three"}, {Label: "also unavailable", Disabled: true}}
	var output bytes.Buffer
	if err := writeChoices(&output, "Pick", choices, 0, true, false); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	if strings.Contains(text, " - ") {
		t.Fatalf("disabled marker should not be a dash: %q", text)
	}
	if !strings.Contains(text, "   2) unavailable") {
		t.Fatalf("middle disabled choice should retain its numeric index: %q", text)
	}
	if strings.Contains(text, "4) also unavailable") {
		t.Fatalf("trailing disabled choice should not display a number: %q", text)
	}
}

func TestChooseNoColorOmitsColorEscapes(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	var output bytes.Buffer
	_, err := choose(strings.NewReader("\x1b[B\r"), &output, "Pick", []Choice{{Label: "one"}, {Label: "two"}}, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "\x1b[36m") {
		t.Fatalf("NO_COLOR output contains color escapes: %q", output.String())
	}
}

func TestPickerFooterFitsMinimumInteractiveWidth(t *testing.T) {
	var output bytes.Buffer
	if err := printSelection(&output, "999"); err != nil {
		t.Fatal(err)
	}
	footer := strings.TrimPrefix(output.String(), "\r\x1b[2K")
	if len([]rune(footer)) > 46 {
		t.Fatalf("picker footer wraps at minimum interactive width: %q (%d columns)", footer, len([]rune(footer)))
	}
}

func TestInvalidInteractiveNumberKeepsFooterRowForArrows(t *testing.T) {
	enableTestColor(t)
	var output bytes.Buffer
	got, err := choose(strings.NewReader("9\r\x1b[B\r"), &output, "Pick", []Choice{{Label: "one"}, {Label: "two"}}, 0, false)
	if err != nil || got != 1 {
		t.Fatalf("choose returned (%d, %v), want (1, nil)", got, err)
	}
	text := output.String()
	if strings.Contains(text, "\r\nInvalid choice") || !strings.Contains(text, "Invalid choice; enter enabled #") {
		t.Fatalf("invalid feedback shifted or omitted the interactive footer: %q", text)
	}
	if !strings.Contains(text, "\x1b[36m > 2) two") {
		t.Fatalf("arrow navigation after invalid input did not repaint selection: %q", text)
	}
}

func TestPromptSeparatesFollowingReport(t *testing.T) {
	for _, keys := range []string{"\r", "\x1b", ""} {
		var out bytes.Buffer
		_, _ = choose(strings.NewReader(keys), &out, "Pick", []Choice{{Label: "Sync"}}, 0, false)
		if !strings.HasSuffix(out.String(), "\r\n\r\n") {
			t.Fatalf("picker footer touches next report: %q", out.String())
		}
		out.Reset()
		_, _ = confirm(strings.NewReader(keys), &out)
		if out.String() != "\r\n\r\n" {
			t.Fatalf("confirmation needs one blank row: %q", out.String())
		}
	}
}

func TestChoiceSpacingAndRedraw(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	choices := []Choice{{Label: "First"}, {Label: "Exit"}}
	for _, plain := range []bool{false, true} {
		var out bytes.Buffer
		if err := writeChoices(&out, "Pick", choices, 0, plain, false); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(out.String(), "Pick\r\n\r\n > 1) First\r\n   2) Exit\r\n\r\n") {
			t.Fatal(out.String())
		}
	}
	var out bytes.Buffer
	if _, err := updateSelection(&out, choices, 0, 1, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "\x1b[3A   1) First\x1b[3B") || !strings.Contains(out.String(), "\x1b[2A > 2) Exit\x1b[2B") {
		t.Fatalf("misaligned redraw: %q", out.String())
	}
}

// Package prompt provides small inline terminal prompts for command-line flows.
package prompt

import (
	"errors"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// ErrCanceled indicates that the user canceled a prompt with Ctrl+C, Esc, or EOF.
var ErrCanceled = errors.New("prompt canceled")

// Choice is one selectable prompt option.
type Choice struct {
	Label    string
	Disabled bool
}

// UI provides the interactive choices needed by command-line flows.
type UI interface {
	Choose(title string, choices []Choice, initial int) (int, error)
	Confirm(question string) (bool, error)
}

// Terminal returns a prompt UI only when stdin and out are real terminals and
// the process is not running in a CI environment.
func Terminal(out io.Writer) UI {
	output, ok := out.(*os.File)
	if !ok || output == nil || !interactiveInput() || !term.IsTerminal(int(output.Fd())) {
		return nil
	}
	return &terminalUI{input: os.Stdin, output: output, plain: plainTerminal(output)}
}

func interactiveInput() bool {
	return !ciEnabled() && os.Stdin != nil && term.IsTerminal(int(os.Stdin.Fd()))
}

// ReportTerminal probes an already verified output TTY without reading input,
// acquiring a prompt or changing console modes.
func ReportTerminal(output *os.File) bool {
	return interactiveInput() && !plainTerminal(output)
}

// terminalUI uses raw input so Ctrl+C can be returned as ErrCanceled instead
// of terminating the process. Every prompt restores the original mode.
type terminalUI struct {
	input  *os.File
	output *os.File
	plain  bool
}

func canceledOr(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrCanceled
	}
	return err
}

func ciEnabled() bool {
	value := strings.TrimSpace(os.Getenv("CI"))
	return value != "" && !strings.EqualFold(value, "false") && value != "0"
}

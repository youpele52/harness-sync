package prompt

import (
	"fmt"
	"io"
	"strings"

	"golang.org/x/term"
)

func (ui *terminalUI) Confirm(question string) (bool, error) {
	state, err := term.MakeRaw(int(ui.input.Fd()))
	if err != nil {
		return false, err
	}
	defer term.Restore(int(ui.input.Fd()), state)
	if _, err := fmt.Fprintf(ui.output, "%s [y/N] ", cleanText(question)); err != nil {
		return false, err
	}
	answer, err := confirm(ui.input, ui.output)
	if err != nil {
		return false, canceledOr(err)
	}
	return answer, nil
}

func confirm(input io.Reader, output io.Writer) (bool, error) {
	var answer []byte
	for {
		var one [1]byte
		if _, err := io.ReadFull(input, one[:]); err != nil {
			_ = finishPrompt(output)
			return false, canceledOr(err)
		}
		switch value := one[0]; value {
		case 3, 4, 27:
			_ = finishPrompt(output)
			return false, ErrCanceled
		case '\r', '\n':
			text := strings.ToLower(string(answer))
			return text == "y" || text == "yes", finishPrompt(output)
		case 8, 127:
			if len(answer) > 0 {
				answer = answer[:len(answer)-1]
				if _, err := io.WriteString(output, "\b \b"); err != nil {
					return false, err
				}
			}
		default:
			if value < 32 || value > 126 || len(answer) >= 16 {
				_ = finishPrompt(output)
				return false, ErrCanceled
			}
			answer = append(answer, value)
			if _, err := output.Write(one[:]); err != nil {
				return false, err
			}
		}
	}
}

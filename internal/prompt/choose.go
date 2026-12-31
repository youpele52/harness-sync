package prompt

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/term"
)

func (ui *terminalUI) Choose(title string, choices []Choice, initial int) (int, error) {
	if len(choices) == 0 {
		return -1, fmt.Errorf("choose requires at least one choice")
	}
	initial = firstEnabled(choices, initial)
	if initial < 0 {
		return -1, fmt.Errorf("choose requires an enabled choice")
	}
	state, err := term.MakeRaw(int(ui.input.Fd()))
	if err != nil {
		return -1, err
	}
	defer term.Restore(int(ui.input.Fd()), state)
	width, height, err := term.GetSize(int(ui.output.Fd()))
	plain := ui.plain || err != nil || height < len(choices)+4 || width < 46
	for _, item := range choices {
		if len(item.Label)+6 >= width {
			plain = true
		}
	}
	return choose(ui.input, ui.output, title, choices, initial, plain)
}

func choose(input io.Reader, out io.Writer, title string, choices []Choice, initial int, plain bool) (int, error) {
	selected := initial
	color := !plain && noColorDisabled()
	if err := writeChoices(out, title, choices, selected, plain, color); err != nil {
		return -1, err
	}
	var number strings.Builder
	for {
		key, err := readKey(input)
		if err != nil {
			_ = finishPrompt(out)
			return -1, canceledOr(err)
		}
		if key == keyCancel {
			_ = finishPrompt(out)
			return -1, ErrCanceled
		}
		if key == keyEnter {
			if number.Len() > 0 {
				candidate, parseErr := strconv.Atoi(number.String())
				if parseErr != nil || !enabledChoice(choices, candidate-1) {
					number.Reset()
					if err := showInvalidChoice(out, plain); err != nil {
						return -1, err
					}
					continue
				}
				selected = candidate - 1
			}
			if err := finishPrompt(out); err != nil {
				return -1, err
			}
			return selected, nil
		}
		if key == keyBackspace {
			if number.Len() > 0 {
				text := number.String()[:number.Len()-1]
				number.Reset()
				number.WriteString(text)
				if !plain {
					if parsed, parseErr := strconv.Atoi(text); parseErr == nil && enabledChoice(choices, parsed-1) {
						selected, err = updateSelection(out, choices, selected, parsed-1, color)
						if err != nil {
							return -1, err
						}
					}
					if err := printSelection(out, number.String()); err != nil {
						return -1, err
					}
				} else if err := eraseCharacter(out); err != nil {
					return -1, err
				}
			}
			continue
		}
		if key >= '0' && key <= '9' {
			if number.Len() >= len(strconv.Itoa(len(choices))) {
				continue
			}
			number.WriteByte(key)
			if !plain {
				if candidate, parseErr := strconv.Atoi(number.String()); parseErr == nil && enabledChoice(choices, candidate-1) {
					selected, err = updateSelection(out, choices, selected, candidate-1, color)
					if err != nil {
						return -1, err
					}
				}
				if err := printSelection(out, number.String()); err != nil {
					return -1, err
				}
			} else if _, err := fmt.Fprintf(out, "%c", key); err != nil {
				return -1, err
			}
			continue
		}
		if plain {
			continue
		}
		number.Reset()
		updated := selected
		switch key {
		case keyUp:
			updated = nextEnabled(choices, selected, -1)
		case keyDown:
			updated = nextEnabled(choices, selected, 1)
		}
		if updated >= 0 && updated != selected {
			selected, err = updateSelection(out, choices, selected, updated, color)
			if err != nil {
				return -1, err
			}
			if err := printSelection(out, ""); err != nil {
				return -1, err
			}
		}
	}
}

func writeChoices(out io.Writer, title string, choices []Choice, initial int, plain, color bool) error {
	if err := writePromptLine(out, cleanText(title)); err != nil {
		return err
	}
	if err := writeCRLF(out); err != nil {
		return err
	}
	for i := range choices {
		if err := writeChoiceLine(out, choices, i, initial, color); err != nil {
			return err
		}
		if err := writeCRLF(out); err != nil {
			return err
		}
	}
	if err := writeCRLF(out); err != nil {
		return err
	}
	if plain {
		_, err := io.WriteString(out, "Number + Enter selects; Ctrl+C cancels: ")
		return err
	}
	return printSelection(out, "")
}

func writeChoiceLine(out io.Writer, choices []Choice, index, selected int, color bool) error {
	choice := choices[index]
	marker := " "
	if index == selected {
		marker = ">"
	}
	optionNumber := fmt.Sprintf("%d)", index+1)
	if choice.Disabled && trailingDisabled(choices, index) {
		optionNumber = "  "
	}
	line := fmt.Sprintf(" %s %s %s", marker, optionNumber, cleanText(choice.Label))
	if color && index == selected {
		line = "\x1b[36m" + line + "\x1b[0m"
	}
	_, err := io.WriteString(out, line)
	return err
}

func trailingDisabled(choices []Choice, index int) bool {
	for _, choice := range choices[index:] {
		if !choice.Disabled {
			return false
		}
	}
	return true
}

func updateSelection(out io.Writer, choices []Choice, old, updated int, color bool) (int, error) {
	if old == updated {
		return updated, nil
	}
	for _, index := range []int{old, updated} {
		rows := len(choices) - index + 1 // Include the blank line above the footer.
		if _, err := fmt.Fprintf(out, "\r\x1b[2K\x1b[%dA", rows); err != nil {
			return old, err
		}
		if err := writeChoiceLine(out, choices, index, updated, color); err != nil {
			return old, err
		}
		if _, err := fmt.Fprintf(out, "\x1b[%dB", rows); err != nil {
			return old, err
		}
	}
	return updated, nil
}

func showInvalidChoice(out io.Writer, plain bool) error {
	if plain {
		if err := writeCRLF(out); err != nil {
			return err
		}
		if err := writePromptLine(out, "Invalid choice. Enter an enabled option number."); err != nil {
			return err
		}
		_, err := io.WriteString(out, "Number + Enter selects; Ctrl+C cancels: ")
		return err
	}
	_, err := io.WriteString(out, "\r\x1b[2KInvalid choice; enter enabled #")
	return err
}

func eraseCharacter(out io.Writer) error {
	_, err := io.WriteString(out, "\b \b")
	return err
}

func noColorDisabled() bool {
	_, disabled := os.LookupEnv("NO_COLOR")
	return !disabled
}

func cleanText(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return ' '
		}
		return r
	}, text)
}

func writePromptLine(out io.Writer, text string) error {
	if _, err := io.WriteString(out, text); err != nil {
		return err
	}
	return writeCRLF(out)
}

// Draw only after selection so the divider never affects cursor redraws.
// Leave the last column free to avoid wrapping in raw mode.
func finishPrompt(out io.Writer) error {
	const gap = "\r\n\r\n\r\n" // Two empty terminal rows on each side.
	end := "\r\n\r\n"
	if f, ok := out.(*os.File); ok && !plainTerminal(f) {
		if width, _, err := term.GetSize(int(f.Fd())); err == nil && width > 1 {
			// Box-drawing characters can take two cells in some terminals.
			end = gap + strings.Repeat("_", min(width-1, 100)) + gap
		}
	}
	_, err := io.WriteString(out, end)
	return err
}

func writeCRLF(out io.Writer) error {
	_, err := io.WriteString(out, "\r\n")
	return err
}

func printSelection(out io.Writer, number string) error {
	text := "  ↑/↓ or #    Enter OK    Esc cancel"
	if number != "" {
		text += "  [" + number + "]"
	}
	_, err := fmt.Fprintf(out, "\r\x1b[2K%s", text)
	return err
}

func enabledChoice(choices []Choice, index int) bool {
	return index >= 0 && index < len(choices) && !choices[index].Disabled
}

func firstEnabled(choices []Choice, initial int) int {
	if initial >= 0 && initial < len(choices) && !choices[initial].Disabled {
		return initial
	}
	return nextEnabled(choices, initial, 1)
}

func nextEnabled(choices []Choice, current, direction int) int {
	current = ((current % len(choices)) + len(choices)) % len(choices)
	for count := 0; count < len(choices); count++ {
		current = (current + direction + len(choices)) % len(choices)
		if !choices[current].Disabled {
			return current
		}
	}
	return -1
}

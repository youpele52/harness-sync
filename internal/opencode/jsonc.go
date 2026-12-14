package opencode

import (
	"fmt"
	"unicode/utf8"
)

// stripJSONComments preserves strings and line boundaries while supporting
// documented JSONC trailing commas. It does not infer OpenCode semantics.
func stripJSONComments(input []byte) ([]byte, error) {
	if !utf8.Valid(input) {
		return nil, fmt.Errorf("JSONC must be UTF-8")
	}
	output := append([]byte{}, input...)
	inString := false
	for i := 0; i < len(output); i++ {
		if inString {
			if output[i] == '\\' {
				i++
				continue
			}
			if output[i] == '"' {
				inString = false
			}
			continue
		}
		if output[i] == '"' {
			inString = true
			continue
		}
		if output[i] != '/' || i+1 >= len(output) {
			continue
		}
		switch output[i+1] {
		case '/':
			output[i], output[i+1] = ' ', ' '
			i += 2
			for i < len(output) && output[i] != '\n' && output[i] != '\r' {
				output[i] = ' '
				i++
			}
			i--
		case '*':
			output[i], output[i+1] = ' ', ' '
			i += 2
			closed := false
			for i < len(output) {
				if output[i] == '*' && i+1 < len(output) && output[i+1] == '/' {
					output[i], output[i+1] = ' ', ' '
					i++
					closed = true
					break
				}
				if output[i] != '\n' && output[i] != '\r' {
					output[i] = ' '
				}
				i++
			}
			if !closed {
				return nil, fmt.Errorf("unterminated JSONC block comment")
			}
		}
	}
	stripTrailingCommas(output)
	return output, nil
}

func stripTrailingCommas(data []byte) {
	inString := false
	var previous byte
	for i := 0; i < len(data); i++ {
		if inString {
			if data[i] == '\\' {
				i++
				continue
			}
			if data[i] == '"' {
				inString = false
				previous = '"'
			}
			continue
		}
		if data[i] == '"' {
			inString = true
			continue
		}
		if data[i] == ' ' || data[i] == '\t' || data[i] == '\n' || data[i] == '\r' {
			continue
		}
		if data[i] == ',' && previous != 0 && previous != '{' && previous != '[' && previous != ',' && previous != ':' {
			next := i + 1
			for next < len(data) && (data[next] == ' ' || data[next] == '\t' || data[next] == '\n' || data[next] == '\r') {
				next++
			}
			if next < len(data) && (data[next] == '}' || data[next] == ']') {
				data[i] = ' '
				continue
			}
		}
		previous = data[i]
	}
}

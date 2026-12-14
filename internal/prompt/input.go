package prompt

import "io"

const (
	keyEnter     byte = '\r'
	keyCancel    byte = 3
	keyUp        byte = 0xf1
	keyDown      byte = 0xf2
	keyBackspace byte = 8
)

func readKey(input io.Reader) (byte, error) {
	var one [1]byte
	if _, err := io.ReadFull(input, one[:]); err != nil {
		return 0, err
	}
	switch one[0] {
	case 3, 4:
		return keyCancel, nil
	case 27:
		return readEscape(input)
	case '\r', '\n':
		return keyEnter, nil
	case 8, 127:
		return keyBackspace, nil
	default:
		return one[0], nil
	}
}

func readEscape(input io.Reader) (byte, error) {
	first, err := readEscapePrefix(input)
	if err != nil {
		return 0, err
	}
	if first != '[' && first != 'O' {
		return keyCancel, nil
	}
	second, err := readEscapePrefix(input)
	if err != nil {
		return 0, err
	}
	switch second {
	case keyCancel:
		return keyCancel, nil
	case 'A':
		return keyUp, nil
	case 'B':
		return keyDown, nil
	default:
		return 0, nil
	}
}

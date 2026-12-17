package handoff

import (
	"encoding/base64"
	"fmt"
	"io"
)

// writeOSC52 emits only a clipboard-set request. It never reads terminal data.
var writeOSC52 = func(w io.Writer, text string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	_, err := fmt.Fprintf(w, "\x1b]52;c;%s\x07", encoded)
	return err
}

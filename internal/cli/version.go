package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"runtime"
)

// Version can be set by the release build; development builds remain explicit.
var Version = "dev"

func version(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("version", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printOptions(flags, "Usage: hs version [--json]") }
	machine := flags.Bool("json", false, "emit JSON")
	if code, done := parseOptions(flags, args, stdout); done {
		return code
	}
	var err error
	if *machine {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(struct {
			FormatVersion int    `json:"format_version"`
			Version       string `json:"version"`
			GoVersion     string `json:"go_version"`
			OS            string `json:"os"`
			Arch          string `json:"arch"`
		}{1, Version, runtime.Version(), runtime.GOOS, runtime.GOARCH})
	} else {
		_, err = fmt.Fprintln(stdout, Version)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 3
	}
	return 0
}

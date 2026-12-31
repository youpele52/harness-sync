package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"harness-sync/internal/prompt"
)

// skillCommand implements the offline operating guide and managed skill-copy lifecycle.
func skillCommand(args []string, stdout, stderr io.Writer, ui prompt.UI) int {
	if len(args) == 0 {
		return printSkillBundle(stdout, false)
	}
	if args[0] == "--help" || args[0] == "-h" {
		o := newOutput(stdout)
		if o.rich && len(args) == 1 {
			o.title(1, bold, "Usage")
			o.command("hs skill [options]")
			o.command("hs skill [--full]")
			o.command("hs skill install|status|update|uninstall")
			_ = o.flush(stdout)
		} else {
			fmt.Fprintln(stdout, "Usage: hs skill [options]\n  hs skill [--full]\n  hs skill install|status|update|uninstall")
		}
		return 0
	}
	if args[0] == "--full" {
		if len(args) != 1 {
			fmt.Fprintln(stderr, "hs skill --full accepts no other arguments")
			return 2
		}
		return printSkillBundle(stdout, true)
	}
	switch args[0] {
	case "install", "status", "update", "uninstall":
		return runSkillOperation(args[0], args[1:], stdout, stderr, ui)
	default:
		if len(args) == 1 && !strings.HasPrefix(args[0], "-") {
			message(stderr, failure, fmt.Sprintf("unknown skill subcommand %q", args[0]))
		} else {
			fmt.Fprintf(stderr, "unknown skill subcommand %q\n", args[0])
		}
		return 2
	}
}

func skillFlags(name string, args []string, out, stderr io.Writer) (*flag.FlagSet, *skillOptions, int, bool) {
	flags := flag.NewFlagSet("skill "+name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printOptions(flags, "Usage: hs skill "+name+" [options]") }
	opts := &skillOptions{}
	flags.BoolVar(&opts.machine, "json", false, "emit JSON")
	flags.BoolVar(&opts.all, "all", false, "install for automatic targets only, or maintain all registered copies")
	flags.BoolVar(&opts.dry, "dry-run", false, "preview without writing")
	flags.BoolVar(&opts.yes, "yes", false, "confirm this explicit operation (for automation)")
	flags.StringVar(&opts.target, "target", "", "select a single harness target")
	if name == "install" {
		flags.StringVar(&opts.root, "target-root", "", "absolute user config root for --target droid or --target kiro (CLI V3)")
	}
	flags.StringVar(&opts.stateDir, "state-dir", "", "private skill registration state directory")
	if code, done := parseOptions(flags, args, out); done {
		return flags, opts, code, true
	}
	if opts.root != "" && (!filepath.IsAbs(opts.root) || opts.target != "droid" && opts.target != "kiro") {
		flags.Usage()
		return flags, opts, 2, true
	}
	if opts.all && opts.target != "" || opts.yes && (opts.dry || name == "status") {
		flags.Usage()
		return flags, opts, 2, true
	}
	return flags, opts, 0, false
}

type skillOptions struct {
	machine, all, dry, yes bool
	target, root, stateDir string
}

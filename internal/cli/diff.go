package cli

import (
	"bytes"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/plan"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/syncer"
)

type fileChange struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

func (d *diagnostic) filterDiff(f diagnosticFlags) {
	p := f.projection
	sources := map[string]string{}
	for _, rename := range append(slices.Clone(d.AgentRenames), d.SkillRenames...) {
		sources[rename.Destination] = rename.SourceName
	}
	match := func(path string) bool {
		if f.agent == "" && f.skill == "" {
			return true
		}
		item := p.Desired[path]
		kind := item.Kind
		if kind == "" {
			kind = p.Observed[path].Object.Kind
		}
		name := filepath.Base(path)
		if kind != "file" {
			return f.skill != "" && (sources[path] == f.skill || staleSource(*p, path) == f.skill || name == f.skill)
		}
		return f.agent != "" && (sources[path] == f.agent || name == f.agent+".md" || name == f.agent+".agent.md" || name == f.agent+".toml" || staleSource(*p, path) == f.agent)
	}
	d.Operations = slices.DeleteFunc(d.Operations, func(op plan.Intent) bool { return !match(op.Destination) })
	d.Stale = slices.DeleteFunc(d.Stale, func(path string) bool { return !match(path) })
	changed := map[string]bool{}
	for _, op := range d.Operations {
		changed[op.Destination] = true
	}
	for _, c := range d.Conflicts {
		changed[c.Destination] = true
	}
	for path := range p.Desired {
		if match(path) && !changed[path] {
			d.Unchanged = append(d.Unchanged, path)
		}
	}
	sort.Strings(d.Unchanged)
	if (f.agent != "" || f.skill != "") && d.Status != "error" && len(d.Conflicts) == 0 && len(d.Operations)+len(d.Stale) == 0 {
		if len(d.Unchanged) == 0 {
			d.Status = "no_matches"
		} else {
			d.Status = "clean"
		}
	}
	if !f.full {
		return
	}
	budget := 2 << 20
	for _, op := range d.Operations {
		if budget <= 0 {
			d.Warnings = append(d.Warnings, "Full output limit reached. Filter by agent or skill.")
			break
		}
		text := changeText(*p, op)
		budget -= len(text)
		d.Details = append(d.Details, fileChange{op.Destination, text})
	}
}

// staleSource finds the source name of a renamed output that is no longer planned.
func staleSource(p syncer.Projection, path string) string {
	if _, planned := p.Desired[path]; planned {
		return ""
	}
	for _, target := range p.Input.Targets {
		skills, agents, suffix, err := inspection.OutputPaths(target)
		if err != nil {
			continue
		}
		renderer, name := inspection.Renderer(target.Name), filepath.Base(path)
		switch filepath.Dir(path) {
		case agents:
			if renderer == "muse" {
				data, _ := p.ReadBefore(path)
				return mdsource.MuseSourceName(data)
			}
			source, _ := p.Input.Names.Source(renderer, agentname.Agent, strings.TrimSuffix(name, suffix))
			return source
		case skills:
			source, _ := p.Input.Names.Source(renderer, agentname.Skill, name)
			return source
		}
	}
	return ""
}

func changeText(p syncer.Projection, op plan.Intent) string {
	before := p.Observed[op.Destination]
	switch op.Kind {
	case "link":
		return fmt.Sprintf("Link: %q -> %q (live source contents are not versioned)", before.Object.Target, op.Value)
	case "copy":
		old, next := map[string]string{}, map[string]string{}
		if before.Exists {
			files, hash, err := skillcopy.FileHashes(op.Destination)
			if err != nil || hash != before.Object.ContentSHA256 {
				return "Copy unavailable or changed during comparison"
			}
			old = files
		}
		if op.Action != "remove" {
			files, hash, err := p.Copies[op.Destination].FileHashes()
			if err != nil || hash != op.Value {
				return "Source changed during comparison"
			}
			next = files
		}
		var paths []string
		for k, v := range old {
			if v != next[k] {
				paths = append(paths, k)
			}
		}
		for k := range next {
			if old[k] == "" {
				paths = append(paths, k)
			}
		}
		sort.Strings(paths)
		var text strings.Builder
		for _, k := range paths {
			if text.Len() > 64<<10 {
				text.WriteString("Additional assets omitted")
				break
			}
			fmt.Fprintf(&text, "%s  %s -> %s\n", k, old[k], next[k])
		}
		if text.Len() == 0 {
			return "Directory structure changed"
		}
		return strings.TrimSuffix(text.String(), "\n")
	default:
		old, err := p.ReadBefore(op.Destination)
		if err != nil {
			return err.Error()
		}
		return unifiedText(old, p.Payload[op.Destination])
	}
}

func unifiedText(old, next []byte) string {
	if len(old)+len(next) > 128<<10 {
		return "Text exceeds the 128 KiB preview limit"
	}
	for _, data := range [][]byte{old, next} {
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			return "Binary content omitted"
		}
	}
	a, b := bytes.SplitAfter(old, []byte("\n")), bytes.SplitAfter(next, []byte("\n"))
	if len(a[len(a)-1]) == 0 {
		a = a[:len(a)-1]
	}
	if len(b[len(b)-1]) == 0 {
		b = b[:len(b)-1]
	}
	prefix := 0
	for prefix < min(len(a), len(b)) && bytes.Equal(a[prefix], b[prefix]) {
		prefix++
	}
	suffix := 0
	for suffix < min(len(a), len(b))-prefix && bytes.Equal(a[len(a)-1-suffix], b[len(b)-1-suffix]) {
		suffix++
	}
	var out strings.Builder
	fmt.Fprintf(&out, "--- current\n+++ planned\n@@ -%d,%d +%d,%d @@\n", min(1, len(a)), len(a), min(1, len(b)), len(b))
	emit := func(sign string, lines [][]byte) {
		for _, line := range lines {
			out.WriteString(sign)
			out.Write(line)
			if line[len(line)-1] != '\n' {
				out.WriteString("\n\\ No newline at end of file\n")
			}
		}
	}
	emit(" ", a[:prefix])
	emit("-", a[prefix:len(a)-suffix])
	emit("+", b[prefix:len(b)-suffix])
	emit(" ", a[len(a)-suffix:])
	return strings.TrimSuffix(out.String(), "\n")
}

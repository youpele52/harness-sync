package mdsource

import (
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
)

// claudeHookTools has LS and the names in claudeGuarded as Claude writes them, because
// hook patterns are case-sensitive.
var claudeHookTools = []string{
	"Read", "Grep", "Glob", "Bash", "PowerShell", "Monitor", "Edit", "MultiEdit", "NotebookEdit", "Write",
	"WebSearch", "WebFetch", "TodoWrite", "TodoRead", "AskUserQuestion", "Task", "Agent", "LS",
}

var (
	plainHookFilter = regexp.MustCompile(`^[A-Za-z0-9_, |-]+$`)
	// foreignSyntax compiles in Go but can mean something else in JavaScript.
	foreignSyntax = regexp.MustCompile(`\\[AzQECapPx]|\[\^?\]|\[\[:|\(\?[^:]`)
)

// guardClaudeHooks removes the tools that a PreToolUse hook would have checked.
func (l *limiter) guardClaudeHooks(hooks any) {
	for _, matcher := range hookMatchers(hooks, "PreToolUse") {
		if matcher == "" || matcher == "*" {
			l.limit("a `PreToolUse` hook for every tool does not run in "+l.target.Name, true, policyTools...)
			l.fetchDenied = true
			continue
		}
		var tools []string
		mcp := false
		cover := func(name string) {
			tools = append(tools, claudeGuarded[name])
			l.fetchDenied = l.fetchDenied || name == "webfetch"
			l.listDenied = l.listDenied || name == "ls"
		}
		if plainHookFilter.MatchString(matcher) {
			for _, name := range strings.FieldsFunc(strings.ToLower(matcher), func(r rune) bool { return r == '|' || r == ',' }) {
				name = strings.TrimSpace(name)
				mcp = mcp || isClaudeMCP(name)
				cover(name)
			}
		} else if patterns := hookPatterns(matcher); patterns != nil {
			mcp = slices.ContainsFunc(patterns, mayMatchMCP)
			for _, pattern := range patterns {
				compiled := regexp.MustCompile(pattern)
				for _, name := range claudeHookTools {
					if compiled.MatchString(name) {
						cover(strings.ToLower(name))
					}
				}
			}
		} else {
			tools, mcp, l.fetchUnclear, l.listDenied = slices.Clone(writeTools), true, true, true
			for name := range claudeGuarded {
				if strings.Contains(strings.ToLower(matcher), name) {
					cover(name)
				}
			}
		}
		l.limit("the `PreToolUse` hook for `"+matcher+"` does not run in "+l.target.Name, mcp, tools...)
	}
}

// hookPatterns returns the matcher as written and ignoring case, or nil if Go
// cannot interpret it as JavaScript does.
func hookPatterns(matcher string) []string {
	patterns := []string{matcher, "(?i)" + matcher}
	for _, pattern := range patterns {
		if _, err := regexp.Compile(pattern); err != nil || foreignSyntax.MatchString(matcher) {
			return nil
		}
	}
	return patterns
}

// mayMatchMCP reports whether a pattern could match some name that starts with
// "mcp__". It is false only when every way to match is ruled out by then.
func mayMatchMCP(pattern string) bool {
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return true
	}
	program, err := syntax.Compile(parsed.Simplify())
	if err != nil {
		return true
	}
	var waiting map[uint32]bool // instructions that read the next character
	matched, anywhere := false, true
	var follow func(pc uint32, start bool, seen map[uint32]bool)
	follow = func(pc uint32, start bool, seen map[uint32]bool) {
		if seen[pc] {
			return
		}
		seen[pc] = true
		switch in := &program.Inst[pc]; in.Op {
		case syntax.InstMatch:
			matched = true
		case syntax.InstAlt, syntax.InstAltMatch:
			follow(in.Out, start, seen)
			follow(in.Arg, start, seen)
		case syntax.InstCapture, syntax.InstNop:
			follow(in.Out, start, seen)
		case syntax.InstEmptyWidth:
			// "mcp__" is never a whole name, so its first characters are not the end.
			need := syntax.EmptyOp(in.Arg)
			if (start || need&syntax.EmptyBeginText == 0) && (anywhere || need&syntax.EmptyEndText == 0) {
				follow(in.Out, start, seen)
			}
		case syntax.InstFail:
		default:
			waiting[pc] = true
		}
	}
	// A match that need not begin at the start could be anywhere in the name.
	waiting = map[uint32]bool{}
	follow(uint32(program.Start), false, map[uint32]bool{})
	if matched || len(waiting) > 0 {
		return true
	}
	anywhere = false
	follow(uint32(program.Start), true, map[uint32]bool{})
	for _, r := range "mcp__" {
		current, seen := waiting, map[uint32]bool{}
		waiting = map[uint32]bool{}
		for pc := range current {
			if in := &program.Inst[pc]; in.MatchRune(r) {
				follow(in.Out, false, seen)
			}
		}
	}
	return matched || len(waiting) > 0
}

// hookMatchers returns "" for a hook that covers every tool, including a
// malformed one.
func hookMatchers(hooks any, event string) []string {
	if hooks == nil {
		return nil
	}
	events, ok := hooks.(map[string]any)
	if !ok {
		return []string{""}
	}
	value := events[event]
	if value == nil {
		return nil
	}
	entries, ok := value.([]any)
	if !ok {
		return []string{""}
	}
	var matchers []string
	for _, item := range entries {
		entry, _ := item.(map[string]any)
		if commands, ok := entry["hooks"].([]any); ok && len(commands) == 0 {
			continue
		}
		matcher, _ := entry["matcher"].(string)
		matchers = append(matchers, strings.TrimSpace(matcher))
	}
	return matchers
}

package cli

import (
	"strings"

	"github.com/clipperhouse/displaywidth"
)

const maxTableGap = 3

type tableColumn struct {
	title string
	width int
}

func (c tableColumn) padding(value string, gap int) string {
	return strings.Repeat(" ", c.width+gap-displaywidth.String(value))
}

// A terminal table streams rows. The final column takes the remaining space
// and wraps independently, so paths never shift the columns to their left.
type terminalTable struct {
	o          *output
	columns    []tableColumn
	lastIndent int
	gap        int
	literalKey bool
	started    bool
	stack      bool
}

func (o *output) table(columns ...tableColumn) terminalTable {
	t := terminalTable{o: o, columns: columns, lastIndent: 2}
	if !o.rich {
		return t
	}
	for i, c := range columns {
		columns[i].width = max(c.width, displaywidth.String(c.title))
		if i+1 < len(columns) {
			t.lastIndent += columns[i].width
		}
	}
	// Narrow the gutters before replacing rows with labeled blocks.
	space := o.width - t.lastIndent - columns[len(columns)-1].width
	t.gap = min(maxTableGap, space/max(1, len(columns)-1))
	t.stack = t.gap < 1
	t.lastIndent += t.gap * (len(columns) - 1)
	return t
}

func (o *output) historyTable(id string, result, detail tableColumn) terminalTable {
	t := o.table(tableColumn{id, 32}, tableColumn{"Created", 20}, result, detail)
	t.literalKey = true
	return t
}

func (o *output) fileTable() terminalTable {
	return o.table(tableColumn{"Action", 9}, tableColumn{"Kind", 8}, tableColumn{"Destination", 16})
}

func (t *terminalTable) header() {
	o := t.o
	o.WriteString("  ")
	for i, c := range t.columns {
		o.WriteString(o.paint(bold, c.title))
		if i+1 < len(t.columns) {
			o.WriteString(c.padding(c.title, t.gap))
		}
	}
	o.WriteByte('\n')
}

// Two-column reports historically used the same key/value layout in pipes.
func (t *terminalTable) pair(key, value string) {
	if !t.o.rich {
		t.o.row(key, value)
		return
	}
	t.row(key, value)
}

func (t *terminalTable) row(values ...string) {
	t.styledRow(-1, normal, values...)
}

func (t *terminalTable) styledRow(accent int, style tone, values ...string) {
	o := t.o
	if !t.stack && !t.started {
		t.header()
		t.started = true
	}
	cellStyle := func(i int) tone {
		if i == accent {
			return style
		}
		return normal
	}
	stack := t.stack
	for i, v := range values {
		values[i] = terminalText(v)
		if !stack && i+1 < len(values) && displaywidth.String(values[i]) > t.columns[i].width {
			stack = true
		}
	}
	if stack {
		if t.literalKey {
			// Only the terminal may wrap copyable IDs, commands and flags.
			o.WriteString("  ")
			o.WriteString(o.paint(bold, values[0]))
			o.WriteByte('\n')
		} else {
			o.styled(bold, "  %s", values[0])
		}
		for i := 1; i < len(values); i++ {
			if values[i] != "" {
				o.styled(cellStyle(i), "    %s: %s", t.columns[i].title, values[i])
			}
		}
		return
	}
	last := len(values) - 1
	for last > 0 && values[last] == "" {
		last--
	}
	o.WriteString("  ")
	for i, v := range values[:last+1] {
		s := cellStyle(i)
		if i < len(t.columns)-1 {
			o.WriteString(o.paint(s, v))
			if i < last {
				o.WriteString(t.columns[i].padding(v, t.gap))
			}
			continue
		}
		wrap(v, o.width-t.lastIndent, 0, func(start, end int) {
			if start > 0 {
				o.WriteByte('\n')
				o.WriteString(strings.Repeat(" ", t.lastIndent))
			}
			o.WriteString(o.paint(s, v[start:end]))
		})
	}
	o.WriteByte('\n')
}

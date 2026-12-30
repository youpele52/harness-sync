package inspection

import "fmt"

// Incomplete reports whether the source holds anything that hs left out, so an
// item that is missing from the inventory may still be wanted.
func (q Request) Incomplete() bool { return len(q.Issues)+len(q.Managed)+len(q.Linked) > 0 }

// SkippedCopies describes the links and hs outputs that were left out. It is
// information, not a problem with a file.
func (q Request) SkippedCopies() string {
	if n := len(q.Managed) + len(q.Linked); n > 0 {
		return fmt.Sprintf("%d managed or linked definitions skipped", n)
	}
	return ""
}

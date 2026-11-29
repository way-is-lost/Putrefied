package diff

import (
	"strings"

	"github.com/aymanbagabas/go-udiff"
)

// Stats holds the count of inserted and deleted lines across a diff.
type Stats struct {
	Added   int `json:"added"`
	Removed int `json:"removed"`
}

// Result contains the line-change statistics and standard unified diff text.
type Result struct {
	Stats   Stats  `json:"stats"`
	Unified string `json:"unified"`
}

// Compute normalizes line endings to LF in memory and returns the unified diff
// and exact added/removed line counts between oldText and newText.
func Compute(oldName, newName, oldText, newText string) Result {
	oldNorm := normalizeLineEndings(oldText)
	newNorm := normalizeLineEndings(newText)
	if oldNorm == newNorm {
		return Result{}
	}

	edits := udiff.Lines(oldNorm, newNorm)
	u, err := udiff.ToUnifiedDiff(oldName, newName, oldNorm, edits, udiff.DefaultContextLines)
	if err != nil {
		return Result{}
	}

	var stats Stats
	for _, h := range u.Hunks {
		for _, l := range h.Lines {
			switch l.Kind {
			case udiff.Insert:
				stats.Added++
			case udiff.Delete:
				stats.Removed++
			}
		}
	}

	return Result{
		Stats:   stats,
		Unified: u.String(),
	}
}

func normalizeLineEndings(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

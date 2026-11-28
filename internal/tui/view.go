package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/key"

	"github.com/nnutter/httpYat/internal/client"
)

func panes(m Model) (left, right, body int) {
	body = max(m.height-2, 8)
	left = min(42, max(m.width/3, 24))
	right = max(m.width-left, 20)
	return left, right, body
}

func requestHeight(bodyH, varsH int) int {
	return max(bodyH-varsH, 5)
}

// focusHelp keeps the shortcut legend truthful per pane: with the
// variables pane focused Enter edits instead of sending, so the send
// hint (also Enter) is hidden there in favor of the edit hint.
type focusHelp struct {
	keys  keyMap
	focus focus
}

func (f focusHelp) FullHelp() [][]key.Binding {
	return f.keys.FullHelp()
}

func (f focusHelp) ShortHelp() []key.Binding {
	keys := f.keys
	if f.focus == focusVars {
		keys.Edit.SetHelp("enter", "edit var")
		keys.Send.SetEnabled(false)
	}
	return keys.ShortHelp()
}

// responseViewportHeight shares a bodyH-tall pane between the border,
// title, status line, and viewport so the footer stays on screen.
func responseViewportHeight(bodyH int, st status) int {
	const chrome = 3 // pane border (2) + title (1)
	extra := 0
	switch st {
	case statusDone, statusFailed, statusLoading:
		extra = 1 // status, spinner, or error line
	}
	return max(bodyH-chrome-extra, 1)
}

// listRows returns how many body rows fit in a height-tall pane under
// its title.
func listRows(height int) int {
	return max(height-3, 1)
}

func hasWindowRows(n, capacity int) bool {
	if n == 0 {
		return false
	}
	return capacity > 0
}

func startsGroup(grouped bool, doc, previous int) bool {
	if !grouped {
		return false
	}
	return doc != previous
}

func isRowIndex(index, n int) bool {
	if index < 0 {
		return false
	}
	return index < n
}

// windowRange returns the [start, end) slice of n rows fitting cap
// lines starting from offset.
func windowRange(n, offset, cap int) (int, int) {
	if !hasWindowRows(n, cap) {
		return 0, 0
	}
	start := min(max(offset, 0), n-1)
	return start, min(start+cap, n)
}

// windowEntries returns the [start, end) entries fitting cap lines,
// counting one line per request plus a heading per file group.
func windowEntries(entries []entry, grouped bool, offset, cap int) (int, int) {
	n := len(entries)
	if !hasWindowRows(n, cap) {
		return 0, 0
	}
	start := min(max(offset, 0), n-1)
	used := 0
	lastDoc := -1
	if grouped {
		used = 1 // sticky heading for the first visible group
		lastDoc = entries[start].doc
	}
	end := start
	for end < n {
		need := 1
		if startsGroup(grouped, entries[end].doc, lastDoc) {
			need = 2 // new group heading + request
		}
		if used+need > cap {
			break
		}
		used += need
		if grouped {
			lastDoc = entries[end].doc
		}
		end++
	}
	if end == start {
		end = start + 1 // cap too small: show the row anyway
	}
	return start, end
}

func renderResult(m Model) string {
	var b strings.Builder
	if m.showHeads {
		for name, values := range m.result.Headers {
			fmt.Fprintf(&b, "%s: %s\n", name, strings.Join(values, ", "))
		}
		b.WriteByte('\n')
	}
	b.WriteString(client.Body(m.result.Body, m.result.ContentType, true))
	return b.String()
}

func displayFile(path string) string {
	if path == "" {
		return "untitled.http"
	}
	return filepath.Base(path)
}

func stripForWidth(s string) string {
	return s
}

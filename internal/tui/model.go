package tui

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"

	"github.com/nnutter/httpYat/internal/client"
	"github.com/nnutter/httpYat/internal/httpfile"
)

type focus int

const (
	focusRequests focus = iota
	focusVars
	focusResponse
)

const focusCount = 3

type status int

const (
	statusIdle status = iota
	statusLoading
	statusDone
	statusFailed
)

// entry identifies one request within the workspace docs.
type entry struct {
	doc int
	req int
}

// Model is the Bubble Tea application state.
type Model struct {
	docs    []httpfile.Document
	entries []entry
	sender  client.Sender
	timeout time.Duration

	selected  int
	varCursor int
	focus     focus
	reqOffset int
	varOffset int
	pendingG  bool
	overlay   map[string]string
	editing   bool
	showHeads bool
	seq       int

	status status
	result client.Result
	err    error
	notice string
	yank   func(string) error

	width  int
	height int

	input    textinput.Model
	viewport viewport.Model
	spinner  spinner.Model
	help     help.Model
	keys     keyMap
	styles   styles
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model as a thin wrapper around apply.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return apply(m, msg)
}

// View implements tea.Model.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (m Model) bodyHeight() int {
	return max(m.height-lipgloss.Height(m.renderHeader())-lipgloss.Height(m.renderFooter()), 1)
}

func (m Model) clientTimeout() time.Duration {
	if m.timeout > 0 {
		return m.timeout
	}
	return 30 * time.Second
}

func (m Model) headerPath() string {
	if len(m.docs) == 1 {
		if m.docs[0].Path == "" {
			return "untitled.http"
		}
		return m.docs[0].Path
	}
	if len(m.docs) == 0 {
		return "untitled.http"
	}
	dir := filepath.Dir(m.docs[0].Path)
	for _, d := range m.docs[1:] {
		if filepath.Dir(d.Path) != dir {
			return fmt.Sprintf("%d files", len(m.docs))
		}
	}
	switch dir {
	case "", ".":
		return fmt.Sprintf("%d files", len(m.docs))
	}
	return dir
}

func (m Model) isVariableCursor(i int) bool { return i == m.varCursor }

func (m Model) paneStyle(f focus) lipgloss.Style {
	if m.focus == f {
		return m.styles.active
	}
	return m.styles.border
}

func (m Model) render() string {
	header := m.renderHeader()
	footer := m.renderFooter()
	bodyH := max(m.height-lipgloss.Height(header)-lipgloss.Height(footer), 1)
	leftW, rightW, _ := panes(m)
	left := lipgloss.JoinVertical(lipgloss.Left,
		m.renderRequests(leftW, requestHeight(bodyH, m.varsHeight(bodyH))),
		m.renderVars(leftW, m.varsHeight(bodyH)),
	)
	right := m.renderResponse(rightW, bodyH)
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderFooter() string {
	legend := m.help.View(focusHelp{keys: m.keys, focus: m.focus})
	if m.notice == "" {
		return legend
	}
	style := m.styles.muted
	if !strings.HasPrefix(m.notice, "copied") {
		style = m.styles.statusFail
	}
	return legend + "\n" + style.Render(m.notice)
}

func (m Model) renderHeader() string {
	path := m.headerPath()
	count := fmt.Sprintf("%d requests", len(m.entries))
	title := m.styles.header.Render("httpYat")
	meta := m.styles.muted.Render("  " + path + "  " + count)
	line := title + meta
	return ansi.Truncate(line, m.width, "…")
}

func (m Model) renderRequests(width, height int) string {
	style := m.paneStyle(focusRequests).Width(width - 2).Height(height - 2)
	var b strings.Builder
	b.WriteString(m.styles.title.Render("Requests"))
	b.WriteByte('\n')
	if len(m.entries) == 0 {
		b.WriteString(m.styles.muted.Render("no requests"))
		return style.Render(b.String())
	}
	grouped := len(m.docs) > 1
	rows := listRows(height)
	start, end := windowEntries(m.entries, grouped, m.reqOffset, rows)
	lastDoc := -1
	for i := start; i < end; i++ {
		e := m.entries[i]
		if startsGroup(grouped, e.doc, lastDoc) {
			lastDoc = e.doc
			b.WriteString(m.styles.muted.Render(displayFile(m.docs[e.doc].Path)))
			b.WriteByte('\n')
		}
		req := m.docs[e.doc].Requests[e.req]
		cursor := "  "
		if i == m.selected {
			cursor = m.styles.cursor.Render("> ")
		}
		method := m.styles.methodStyle(req.Method).Render(req.Method)
		name := req.DisplayName()
		if after, ok := strings.CutPrefix(name, req.Method+" "); ok {
			name = after
		}
		line := cursor + method + " " + name
		if i == m.selected && m.requestsFocused() {
			line = m.styles.cursor.Render(ansi.Truncate(stripForWidth(line), width-6, "…"))
		} else {
			line = ansi.Truncate(line, width-6, "…")
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return style.Render(strings.TrimRight(b.String(), "\n"))
}

func (m Model) renderResponse(width, height int) string {
	style := m.paneStyle(focusResponse).Width(width - 2).Height(height - 2)
	var b strings.Builder
	b.WriteString(m.styles.title.Render("Response"))
	b.WriteByte('\n')
	switch m.status {
	case statusIdle:
		b.WriteString(m.styles.muted.Render("press enter to send"))
	case statusLoading:
		b.WriteString(m.spinner.View() + " sending")
	case statusFailed:
		b.WriteString(m.styles.statusFail.Render("error"))
		b.WriteByte('\n')
		b.WriteString(m.viewport.View())
	case statusDone:
		b.WriteString(m.statusLine())
		b.WriteByte('\n')
		b.WriteString(m.viewport.View())
	}
	return style.Render(b.String())
}

func (m Model) renderVars(width, height int) string {
	style := m.paneStyle(focusVars).Width(width - 2).Height(height - 2)
	var b strings.Builder
	b.WriteString(m.styles.title.Render("Variables"))
	b.WriteByte('\n')
	vars := m.vars()
	if len(vars) == 0 {
		b.WriteString(m.styles.muted.Render("none"))
		return style.Render(b.String())
	}
	rows := listRows(height)
	start, end := windowRange(len(vars), m.varOffset, rows)
	for k := start; k < end; k++ {
		v := vars[k]
		cursor := "  "
		if k == m.varCursor {
			cursor = m.styles.cursor.Render("> ")
		}
		value := v.Value
		if m.editing && m.isVariableCursor(k) {
			value = m.input.View()
		} else if value == "" {
			value = m.styles.muted.Render("unset")
		}
		line := cursor + v.Name + " = " + value
		b.WriteString(ansi.Truncate(line, width-6, "…"))
		b.WriteByte('\n')
	}
	return style.Render(strings.TrimRight(b.String(), "\n"))
}

func (m Model) requestsFocused() bool { return m.focus == focusRequests }

func (m Model) selectedEntry() (httpfile.Document, httpfile.Request, bool) {
	if !isRowIndex(m.selected, len(m.entries)) {
		return httpfile.Document{}, httpfile.Request{}, false
	}
	e := m.entries[m.selected]
	return m.docs[e.doc], m.docs[e.doc].Requests[e.req], true
}

func (m Model) statusLine() string {
	st := m.styles.statusOK
	if !hasSuccessfulStatus(m.result.StatusCode) {
		st = m.styles.statusFail
	}
	parts := []string{
		st.Render(m.result.Status),
		m.styles.muted.Render(m.result.Duration.Truncate(time.Millisecond).String()),
	}
	if m.result.ContentType != "" {
		parts = append(parts, m.styles.muted.Render(m.result.ContentType))
	}
	if m.result.Truncated {
		parts = append(parts, m.styles.statusFail.Render("truncated"))
	}
	return strings.Join(parts, "  ")
}

func (m Model) vars() []httpfile.Variable {
	doc, req, ok := m.selectedEntry()
	if !ok {
		if len(m.docs) == 0 {
			return httpfile.DisplayVars(httpfile.Document{}, httpfile.Request{}, m.overlay)
		}
		return httpfile.DisplayVars(m.docs[0], httpfile.Request{}, m.overlay)
	}
	return httpfile.DisplayVars(doc, req, m.overlay)
}

func (m Model) varsHeight(bodyH int) int {
	n := max(len(m.vars()), 1) + 3 // title + rows + pane border
	limit := max(bodyH/3, 4)
	return min(n, limit)
}

func (m Model) withOverlay(name, value string) Model {
	next := maps.Clone(m.overlay)
	if next == nil {
		next = map[string]string{}
	}
	next[name] = value
	m.overlay = next
	return m
}

func hasSuccessfulStatus(code int) bool {
	if code == 0 {
		return false
	}
	return code < 400
}

// New constructs a TUI model for a parsed document.
func New(doc httpfile.Document, sender client.Sender, timeout time.Duration) Model {
	return NewWorkspace([]httpfile.Document{doc}, sender, timeout)
}

// NewWorkspace constructs a TUI model for multiple parsed documents.
func NewWorkspace(docs []httpfile.Document, sender client.Sender, timeout time.Duration) Model {
	in := textinput.New()
	in.Prompt = ""
	in.Placeholder = "value"
	sp := spinner.New(spinner.WithSpinner(spinner.Dot))
	vp := viewport.New()
	vp.SoftWrap = true
	h := help.New()
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	if sender == nil {
		sender = client.New(client.Options{Timeout: timeout})
	}
	entries := make([]entry, 0)
	for di := range docs {
		for ri := range docs[di].Requests {
			entries = append(entries, entry{doc: di, req: ri})
		}
	}
	return Model{
		docs:     docs,
		entries:  entries,
		sender:   sender,
		timeout:  timeout,
		yank:     clipboard.WriteAll,
		overlay:  map[string]string{},
		width:    80,
		height:   24,
		input:    in,
		viewport: vp,
		spinner:  sp,
		help:     h,
		keys:     newKeyMap(),
		styles:   newStyles(),
	}
}

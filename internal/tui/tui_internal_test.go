package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/nnutter/httpYat/internal/client"
	"github.com/nnutter/httpYat/internal/httpfile"
)

func TestViewListsRequestsAndVariables(t *testing.T) {
	m := newTestModel(t, `@host = https://example.com
### List
GET {{host}}/users
### Create
POST {{host}}/users
`, nil)
	view := m.render()
	require.Contains(t, view, "httpYat")
	require.Contains(t, view, "List")
	require.Contains(t, view, "Create")
	require.Contains(t, view, "host")
}

func TestNavigationAndFocus(t *testing.T) {
	m := newTestModel(t, "GET https://example.com/a\n###\nGET https://example.com/b\n", nil)
	m, _ = apply(m, press("j"))
	require.Equal(t, 1, m.selected)
	m, _ = apply(m, press("k"))
	require.Equal(t, 0, m.selected)
	m, _ = apply(m, press("tab"))
	require.Equal(t, focusVars, m.focus)
	m, _ = apply(m, press("tab"))
	require.Equal(t, focusResponse, m.focus)
}

func TestEditVariableThenSend(t *testing.T) {
	var got client.Input
	src := "@host = https://example.com\n# @name getItem\n@id = 1\nGET {{host}}/items/{{id}}\n"
	m := newTestModel(t, src, client.SendFunc(func(_ context.Context, in client.Input) (client.Result, error) {
		got = in
		return client.Result{
			Status:      "200 OK",
			StatusCode:  http.StatusOK,
			ContentType: "application/json",
			Body:        []byte(`{"ok":true,"id":3}`),
			Headers:     http.Header{"Content-Type": []string{"application/json"}},
		}, nil
	}))
	m.docs[0].Path = "api.http"
	m, _ = apply(m, press("tab"))
	m, _ = apply(m, press("j"))
	m, cmd := apply(m, press("enter"))
	require.True(t, m.editing)
	_ = cmd
	m.input.SetValue("3")
	m, _ = apply(m, press("enter"))
	require.False(t, m.editing)
	require.Equal(t, "3", m.overlay["id"])

	m.focus = focusRequests
	m, cmd = apply(m, press("enter"))
	m = applyMsgs(t, m, cmd)
	require.Equal(t, statusDone, m.status)
	assert.Equal(t, "api.http", got.File)
	assert.Equal(t, "getItem", got.Name)
	assert.Equal(t, "3", got.Vars["id"])
	view := m.render()
	require.Contains(t, view, "200")
	require.Contains(t, view, "ok")
}

func TestSendErrorAndHeadersToggle(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", client.SendFunc(func(context.Context, client.Input) (client.Result, error) {
		return client.Result{
			Status:     "418 I'm a teapot",
			StatusCode: http.StatusTeapot,
			Headers: http.Header{
				"X-Trace":      []string{"abc"},
				"Content-Type": []string{"application/json"},
			},
			ContentType: "application/json",
			Body:        []byte(`{"err":"nope"}`),
		}, nil
	}))
	m, cmd := apply(m, press("r"))
	m = applyMsgs(t, m, cmd)
	require.Equal(t, http.StatusTeapot, m.result.StatusCode)
	m, _ = apply(m, press("H"))
	require.True(t, m.showHeads)
	body := renderResult(m)
	require.Contains(t, strings.ToLower(body), "x-trace")
}

func TestQuitAndEmptyDocument(t *testing.T) {
	m := New(httpfile.Document{}, client.SendFunc(func(context.Context, client.Input) (client.Result, error) {
		return client.Result{}, errors.New("unused")
	}), time.Second)
	m = resize(m, 100, 30)
	view := m.render()
	require.Contains(t, view, "no requests")
	_, cmd := apply(m, press("q"))
	require.NotNil(t, cmd)
	_, cmd = apply(m, press("enter"))
	require.Nil(t, cmd)
}

func TestCancelEdit(t *testing.T) {
	m := newTestModel(t, "@id = 1\nGET /{{id}}\n", nil)
	m, _ = apply(m, press("tab"))
	m, _ = apply(m, press("e"))
	m.input.SetValue("99")
	m, _ = apply(m, press("esc"))
	require.False(t, m.editing)
	require.NotEqual(t, "99", m.overlay["id"])
}

func TestHelpToggleAndStaleResultIgnored(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", nil)
	m, _ = apply(m, press("?"))
	require.True(t, m.help.ShowAll)
	m.seq = 2
	m = applyResult(m, resultMsg{seq: 1, err: io.EOF})
	require.NotEqual(t, statusFailed, m.status)
}

func TestInitAndWindowSize(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", nil)
	{
		cmd := m.Init()
		require.Nil(t, cmd)
	}
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	got := next.(Model)
	require.Equal(t, 120, got.width)
	require.Equal(t, 40, got.height)
}

func TestWorkspaceGroupsByFile(t *testing.T) {
	a := mustDoc(t, "GET https://example.com/a\n", "a.http")
	b := mustDoc(t, "GET https://example.com/b\n", "b.http")
	m := NewWorkspace([]httpfile.Document{a, b}, nil, time.Second)
	m = resize(m, 120, 36)
	view := m.render()
	ia := indexOf(view, "a.http")
	ib := indexOf(view, "b.http")
	require.GreaterOrEqual(t, ia, 0)
	require.GreaterOrEqual(t, ib, 0)
	require.GreaterOrEqual(t, ib, ia)
	require.Len(t, m.entries, 2)
}

func TestDuplicateNamesAcrossFilesSendCorrectFile(t *testing.T) {
	src := "# @name dup\nGET https://example.com/x\n"
	a := mustDoc(t, src, "a.http")
	b := mustDoc(t, src, "b.http")
	var got []client.Input
	m := NewWorkspace([]httpfile.Document{a, b}, client.SendFunc(func(_ context.Context, in client.Input) (client.Result, error) {
		got = append(got, in)
		return client.Result{StatusCode: http.StatusOK}, nil
	}), time.Second)
	m = resize(m, 120, 36)
	m, cmd := apply(m, press("enter"))
	m = applyMsgs(t, m, cmd)
	m, _ = apply(m, press("tab")) // results focus response; go back
	m, _ = apply(m, press("j"))
	m, cmd = apply(m, press("enter"))
	_ = applyMsgs(t, m, cmd)
	require.Len(t, got, 2)
	assert.Equal(t, "a.http", got[0].File)
	assert.Equal(t, "dup", got[0].Name)
	assert.Equal(t, "b.http", got[1].File)
	assert.Equal(t, "dup", got[1].Name)
}

func TestYankCopiesPrettyBodyWithoutColor(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", nil)
	raw := []byte(`{"b":[true,null],"a":1}`)
	m.status = statusDone
	m.result = client.Result{
		Status:      "200 OK",
		StatusCode:  http.StatusOK,
		ContentType: "application/json",
		Body:        raw,
	}
	var copied string
	m.yank = func(s string) error {
		copied = s
		return nil
	}
	m, _ = apply(m, press("y"))
	want := client.Body(raw, "application/json", false)
	require.Equal(t, want, copied)
	require.NotContains(t, copied, "\x1b")
	require.Contains(t, m.notice, "copied")
	require.Contains(t, m.renderFooter(), "copy")
}

func TestYankWithoutResult(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", nil)
	m.yank = func(string) error {
		require.FailNow(t, "clipboard should not be called")
		return nil
	}
	m, _ = apply(m, press("y"))
	require.Equal(t, "nothing to copy", m.notice)
}

func TestYankFailureKeepsResult(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", nil)
	m.status = statusDone
	m.result = client.Result{StatusCode: http.StatusOK, Body: []byte("hi")}
	m.yank = func(string) error { return errors.New("no pbcopy") }
	m, _ = apply(m, press("y"))
	require.Contains(t, m.notice, "copy failed")
	require.Equal(t, statusDone, m.status)
}

func TestFooterStaysVisibleAfterSend(t *testing.T) {
	m := newTestModel(t, "GET https://example.com/a\n###\nGET https://example.com/b\n", client.SendFunc(func(context.Context, client.Input) (client.Result, error) {
		return client.Result{Status: "200 OK", StatusCode: http.StatusOK, ContentType: "application/json", Body: []byte(`{"ok":true}`)}, nil
	}))
	m = resize(m, 120, 24)
	assertFits(t, m.render(), 24)
	m, cmd := apply(m, press("enter"))
	m = applyMsgs(t, m, cmd)
	view := m.render()
	assertFits(t, view, 24)
	require.Contains(t, view, "copy")
}

func TestLongRequestListScrollsWithinPane(t *testing.T) {
	var b strings.Builder
	for i := range 30 {
		fmt.Fprintf(&b, "GET https://example.com/%02d\n###\n", i)
	}
	m := newTestModel(t, b.String(), nil)
	m = resize(m, 120, 24)
	assertFits(t, m.render(), 24)
	for range 40 {
		m, _ = apply(m, press("j"))
	}
	require.Equal(t, 29, m.selected)
	view := m.render()
	assertFits(t, view, 24)
	require.Contains(t, view, "/29")
	require.NotContains(t, view, "/00")
}

func TestManyVarsStayWithinPane(t *testing.T) {
	var b strings.Builder
	for i := range 25 {
		fmt.Fprintf(&b, "@v%02d = %d\n", i, i)
	}
	b.WriteString("GET https://example.com/{{v00}}\n")
	m := newTestModel(t, b.String(), nil)
	m = resize(m, 120, 24)
	assertFits(t, m.render(), 24)
	m, _ = apply(m, press("tab"))
	for range 30 {
		m, _ = apply(m, press("j"))
	}
	view := m.render()
	assertFits(t, view, 24)
	require.Contains(t, view, "v24")
}

func assertFits(t *testing.T, view string, height int) {
	t.Helper()
	{
		h := lipgloss.Height(view)
		require.LessOrEqual(t, h, height)
	}
}

func TestResultFocusesResponse(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", client.SendFunc(func(context.Context, client.Input) (client.Result, error) {
		return client.Result{StatusCode: http.StatusOK}, nil
	}))
	m.focus = focusRequests
	m, cmd := apply(m, press("enter"))
	m = applyMsgs(t, m, cmd)
	require.Equal(t, statusDone, m.status)
	require.Equal(t, focusResponse, m.focus)
}

func TestFailedResultFocusesResponse(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", client.SendFunc(func(context.Context, client.Input) (client.Result, error) {
		return client.Result{}, errors.New("boom")
	}))
	m.focus = focusRequests
	m, cmd := apply(m, press("enter"))
	m = applyMsgs(t, m, cmd)
	require.Equal(t, statusFailed, m.status)
	require.Equal(t, focusResponse, m.focus)
}

func TestStaleResultKeepsFocus(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", nil)
	m.focus = focusRequests
	m.seq = 2
	m = applyResult(m, resultMsg{seq: 1, result: client.Result{StatusCode: http.StatusOK}})
	require.Equal(t, focusRequests, m.focus)
}

func TestFooterLegendContextualEditHint(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", nil)
	m.focus = focusRequests
	{
		got := m.renderFooter()
		require.Contains(t, got, "send")
	}
	m.focus = focusVars
	got := m.renderFooter()
	require.Contains(t, got, "enter")
	require.Contains(t, got, "edit")
	require.NotContains(t, got, "send")
}

func TestPaneMovementWithHL(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", nil)
	require.Equal(t, focusRequests, m.focus)
	m, _ = apply(m, press("l"))
	require.Equal(t, focusVars, m.focus)
	m, _ = apply(m, press("l"))
	require.Equal(t, focusResponse, m.focus)
	m, _ = apply(m, press("l"))
	require.Equal(t, focusRequests, m.focus)
	m, _ = apply(m, press("h"))
	require.Equal(t, focusResponse, m.focus)
}

func longListModel(t *testing.T, n int) Model {
	t.Helper()
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "GET https://example.com/%02d\n###\n", i)
	}
	m := newTestModel(t, b.String(), nil)
	return resize(m, 120, 24)
}

func TestFirstLastRequests(t *testing.T) {
	m := longListModel(t, 30)
	m, _ = apply(m, press("G"))
	require.Equal(t, 29, m.selected)
	view := m.render()
	assertFits(t, view, 24)
	require.Contains(t, view, "/29")
	m, _ = apply(m, press("g"))
	require.Equal(t, 29, m.selected)
	m, _ = apply(m, press("g"))
	require.Equal(t, 0, m.selected)
	view = m.render()
	assertFits(t, view, 24)
	require.Contains(t, view, "/00")
}

func TestFirstLastResponse(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", nil)
	m.status = statusDone
	m.result = client.Result{Body: []byte(strings.Repeat("line\n", 100))}
	m = refreshResult(m)
	m = resize(m, 120, 24)
	m.focus = focusResponse
	m, _ = apply(m, press("G"))
	require.True(t, m.viewport.AtBottom())
	m, _ = apply(m, press("g"))
	m, _ = apply(m, press("g"))
	require.True(t, m.viewport.AtTop())
}

func TestPagingRequests(t *testing.T) {
	m := longListModel(t, 30)
	rows := listRows(requestHeight(m.bodyHeight(), m.varsHeight(m.bodyHeight())))
	m, _ = apply(m, press("ctrl+f"))
	require.Equal(t, rows, m.selected)
	assertFits(t, m.render(), 24)
	m, _ = apply(m, press("ctrl+b"))
	require.Equal(t, 0, m.selected)
}

func TestPagingResponse(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", nil)
	m.status = statusDone
	m.result = client.Result{Body: []byte(strings.Repeat("line\n", 100))}
	m = refreshResult(m)
	m = resize(m, 120, 24)
	m.focus = focusResponse
	for range 10 {
		m, _ = apply(m, press("ctrl+f"))
		if m.viewport.AtBottom() {
			break
		}
	}
	require.True(t, m.viewport.AtBottom())
	for range 10 {
		m, _ = apply(m, press("ctrl+b"))
		if m.viewport.AtTop() {
			break
		}
	}
	require.True(t, m.viewport.AtTop())
	assertFits(t, m.render(), 24)
}

func click(x, y int) tea.MouseClickMsg {
	return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}
}

func TestClickSelectsPane(t *testing.T) {
	m := newTestModel(t, "@id = 1\nGET https://example.com/{{id}}\n", nil)
	m.focus = focusRequests
	m, _ = apply(m, click(60, 10))
	require.Equal(t, focusResponse, m.focus)
	m, _ = apply(m, click(5, 33))
	require.Equal(t, focusVars, m.focus)
	m, _ = apply(m, click(5, 5))
	require.Equal(t, focusRequests, m.focus)
}

func TestClickIgnoresChromeAndRightButton(t *testing.T) {
	m := newTestModel(t, "GET https://example.com\n", nil)
	m.focus = focusRequests
	m, _ = apply(m, click(5, 0))
	m, _ = apply(m, click(5, 35))
	m, _ = apply(m, tea.MouseClickMsg{X: 60, Y: 10, Button: tea.MouseRight})
	require.Equal(t, focusRequests, m.focus)
}

func TestClickIgnoredWhileEditing(t *testing.T) {
	m := newTestModel(t, "@id = 1\nGET https://example.com/{{id}}\n", nil)
	m, _ = apply(m, press("tab"))
	m, _ = apply(m, press("e"))
	require.True(t, m.editing)
	m, _ = apply(m, click(60, 10))
	require.Equal(t, focusVars, m.focus)
	require.True(t, m.editing)
}

func TestGotoBottomReachesFinalLine(t *testing.T) {
	var b strings.Builder
	for i := range 60 {
		fmt.Fprintf(&b, "line %02d\n", i)
	}
	m := newTestModel(t, "GET https://example.com\n", nil)
	m = resize(m, 171, 50)
	m.seq = 1
	m, _ = apply(m, resultMsg{seq: 1, result: client.Result{StatusCode: http.StatusOK, Body: []byte(b.String())}})
	m, _ = apply(m, press("G"))
	view := m.render()
	assertFits(t, view, 50)
	require.Contains(t, view, "line 59")
}

func mustDoc(t *testing.T, src, path string) httpfile.Document {
	t.Helper()
	doc, err := httpfile.Parse(src, "")
	require.NoError(t, err)
	doc.Path = path
	return doc
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func newTestModel(t *testing.T, src string, sender client.Sender) Model {
	t.Helper()
	doc, err := httpfile.Parse(src, "")
	require.NoError(t, err)
	if sender == nil {
		sender = client.SendFunc(func(context.Context, client.Input) (client.Result, error) {
			return client.Result{}, errors.New("unexpected send")
		})
	}
	m := New(doc, sender, time.Second)
	return resize(m, 120, 36)
}

func press(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "ctrl+f":
		return tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl}
	case "ctrl+b":
		return tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl}
	default:
		r := []rune(s)
		return tea.KeyPressMsg{Text: s, Code: r[0]}
	}
}

func applyMsgs(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for _, msg := range flatten(cmd) {
		require.LessOrEqual(t, time.Now(), deadline)
		var next tea.Cmd
		m, next = apply(m, msg)
		_ = next
	}
	return m
}

func flatten(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, c := range batch {
		out = append(out, flatten(c)...)
	}
	return out
}

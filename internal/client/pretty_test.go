package client

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBodyPrettyPrintsJSON(t *testing.T) {
	got := Body([]byte(`{"a":1,"b":[true,null,"x"]}`), "application/json", false)
	require.Contains(t, got, "\n")
	require.Contains(t, got, `"a"`)
	require.NotContains(t, got, "\x1b")
}

func TestBodyDetectsJSONWithoutContentType(t *testing.T) {
	got := Body([]byte(`[{"n": 2}]`), "", false)
	require.Contains(t, got, `"n"`)
}

func TestBodyLeavesPlainText(t *testing.T) {
	got := Body([]byte("hello"), "text/plain", false)
	require.Equal(t, "hello", got)
}

func TestBodyInvalidJSONWithJSONContentType(t *testing.T) {
	got := Body([]byte("not-json"), "application/json; charset=utf-8", false)
	require.Equal(t, "not-json", got)
}

func TestBodyColorizesJSON(t *testing.T) {
	got := Body([]byte(`{"ok":true,"n":1,"s":"hi","z":null}`), "application/json", true)
	require.Contains(t, got, "\x1b")
	plain := stripANSI(got)
	require.Contains(t, plain, `"ok"`)
	require.Contains(t, plain, "true")
}

func TestColorizeJSONHandlesEscapesAndNumbers(t *testing.T) {
	src := "{\n  \"k\\\"ey\": -2.5e+3\n}"
	got := stripANSI(colorizeJSON(src))
	require.Equal(t, src, got)
}

func stripANSI(s string) string {
	var b strings.Builder
	i := 0
	for i < len(s) {
		if s[i] == '\x1b' {
			for i < len(s) {
				if s[i] == 'm' {
					break
				}
				i++
			}
			if i < len(s) {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

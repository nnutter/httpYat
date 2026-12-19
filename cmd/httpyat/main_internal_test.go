package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nnutter/httpYat/internal/tui"
)

func TestExecuteVersion(t *testing.T) {
	var out bytes.Buffer
	code := execute([]string{"--version"}, &out, ioDiscard(), func(tui.Model) error { return nil })
	require.Equal(t, 0, code)
	require.Contains(t, out.String(), version)
}

func TestExecuteUsage(t *testing.T) {
	var errBuf bytes.Buffer
	code := execute([]string{"a.http", "b.http"}, ioDiscard(), &errBuf, func(tui.Model) error { return nil })
	require.Equal(t, 1, code)
	require.Contains(t, strings.ToLower(errBuf.String()), "accepts at most 1 arg")
}

func TestExecuteDefaultsToCurrentDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("api.http", []byte("GET https://example.com/ping\n"), 0o600))
	var started bool
	code := execute([]string{}, ioDiscard(), ioDiscard(), func(tui.Model) error {
		started = true
		return nil
	})
	require.Equal(t, 0, code)
	require.True(t, started)
}

func TestExecuteMissingFile(t *testing.T) {
	var errBuf bytes.Buffer
	code := execute([]string{filepath.Join(t.TempDir(), "nope.http")}, ioDiscard(), &errBuf, func(tui.Model) error { return nil })
	require.Equal(t, 1, code)
}

func TestExecuteParsesAndStarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api.http")
	require.NoError(t, os.WriteFile(path, []byte("GET https://example.com/ping\n"), 0o600))
	var started bool
	code := execute([]string{"--timeout", "1s", path}, ioDiscard(), ioDiscard(), func(m tui.Model) error {
		started = true
		return nil
	})
	require.Equal(t, 0, code)
	require.True(t, started)
}

func TestExecuteOpensDirectory(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.http", "b.rest"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("GET https://example.com/x\n"), 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ignore.txt"), []byte("nope"), 0o600))
	var started bool
	code := execute([]string{dir}, ioDiscard(), ioDiscard(), func(tui.Model) error {
		started = true
		return nil
	})
	require.Equal(t, 0, code)
	require.True(t, started)
}

func TestExecuteEmptyDirectory(t *testing.T) {
	var errBuf bytes.Buffer
	code := execute([]string{t.TempDir()}, ioDiscard(), &errBuf, func(tui.Model) error { return nil })
	require.Equal(t, 1, code)
}

func TestExecuteStartError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api.http")
	require.NoError(t, os.WriteFile(path, []byte("GET https://example.com\n"), 0o600))
	var errBuf bytes.Buffer
	code := execute([]string{path}, ioDiscard(), &errBuf, func(tui.Model) error {
		return errors.New("boom")
	})
	require.Equal(t, 1, code)
	require.Contains(t, strings.ToLower(errBuf.String()), "boom")
}

func TestExecuteBadFlag(t *testing.T) {
	var errBuf bytes.Buffer
	code := execute([]string{"--nope"}, ioDiscard(), &errBuf, func(tui.Model) error { return nil })
	require.Equal(t, 1, code)
	require.Contains(t, strings.ToLower(errBuf.String()), "unknown flag")
}

func ioDiscard() *bytes.Buffer {
	return &bytes.Buffer{}
}

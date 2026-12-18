package httpfile_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nnutter/httpYat/internal/httpfile"
)

func TestLoadPathSingleFile(t *testing.T) {
	docs, err := httpfile.LoadPath(filepath.Join("testdata", "simple.http"))
	require.NoError(t, err)
	require.Len(t, docs, 1)
	require.Len(t, docs[0].Requests, 1)
}

func TestLoadPathMissing(t *testing.T) {
	{
		_, err := httpfile.LoadPath(filepath.Join(t.TempDir(), "nope.http"))
		require.Error(t, err)
	}
}

func TestLoadDirCollectsSortedHTTPAndRest(t *testing.T) {
	dir := t.TempDir()
	writeHTTP(t, filepath.Join(dir, "b.http"), "GET https://example.com/b\n")
	writeHTTP(t, filepath.Join(dir, "a.rest"), "GET https://example.com/a\n")
	writeHTTP(t, filepath.Join(dir, "ignore.txt"), "GET https://example.com/skip\n")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755))
	writeHTTP(t, filepath.Join(dir, "sub", "nested.http"), "GET https://example.com/nested\n")

	docs, err := httpfile.LoadDir(dir)
	require.NoError(t, err)
	require.Len(t, docs, 2)
	{
		got := filepath.Base(docs[0].Path)
		assert.Equal(t, "a.rest", got)
	}
	{
		got := filepath.Base(docs[1].Path)
		assert.Equal(t, "b.http", got)
	}

	viaPath, err := httpfile.LoadPath(dir)
	require.NoError(t, err)
	require.Len(t, viaPath, 2)
}

func TestLoadDirEmpty(t *testing.T) {
	{
		_, err := httpfile.LoadDir(t.TempDir())
		require.Error(t, err)
	}
}

func TestLoadDirParseError(t *testing.T) {
	dir := t.TempDir()
	writeHTTP(t, filepath.Join(dir, "bad.http"), "POST https://example.com/x\n\n< missing.json\n")
	{
		_, err := httpfile.LoadDir(dir)
		require.Error(t, err)
	}
}

func writeHTTP(t *testing.T, path, src string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(src), 0o600))
}

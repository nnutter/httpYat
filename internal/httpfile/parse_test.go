package httpfile

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFileSimpleGET(t *testing.T) {
	doc := parseTestdata(t, "simple.http")
	require.Len(t, doc.Requests, 1)
	req := doc.Requests[0]
	assert.Equal(t, "GET", req.Method)
	assert.Equal(t, "https://example.com/users", req.URL)
	require.Len(t, req.Headers, 1)
	assert.Equal(t, "Accept", req.Headers[0].Name)
}

func TestParseFileMultipleRequestsAndGlobals(t *testing.T) {
	doc := parseTestdata(t, "multiple.http")
	require.Len(t, doc.Globals, 1)
	require.Equal(t, "host", doc.Globals[0].Name)
	require.Len(t, doc.Requests, 3)
	assert.Equal(t, "listUsers", doc.Requests[0].Name)
	assert.Equal(t, "createUser", doc.Requests[1].Name)
	assert.Equal(t, "Register a user", doc.Requests[1].Description)
	assert.Equal(t, "POST", doc.Requests[1].Method)
	{
		want := "{\n  \"name\": \"{{name}}\"\n}"
		assert.Equal(t, want, doc.Requests[1].Body)
	}
	assert.Equal(t, "GET {{host}}/health", doc.Requests[2].Name)
}

func TestParseFileCommentsAndDescription(t *testing.T) {
	doc := parseTestdata(t, "comments.http")
	require.Len(t, doc.Requests, 1)
	assert.Equal(t, "first comment becomes description", doc.Requests[0].Description)
	assert.Equal(t, "{{host}}/thing", doc.Requests[0].URL)
}

func TestParseFileStoredResponseIgnored(t *testing.T) {
	doc := parseTestdata(t, "stored.http")
	require.Len(t, doc.Requests, 1)
	assert.Empty(t, doc.Requests[0].Body)
}

func TestParseFileMultilineURL(t *testing.T) {
	doc := parseTestdata(t, "multiline.http")
	{
		got := doc.Requests[0].URL
		assert.Equal(t, "https://example.com/search?q={{query}}&limit=10", got)
	}
}

func TestParseFileIncludeBody(t *testing.T) {
	doc := parseTestdata(t, "include.http")
	{
		got := doc.Requests[0].Body
		assert.JSONEq(t, `{"id": 7, "ok": true}`, got)
	}
}

func TestParseDefaultGETAndRelativeURL(t *testing.T) {
	doc := mustParse(t, "https://example.com/plain\n\n###\n/status\n")
	require.Len(t, doc.Requests, 2)
	assert.Equal(t, "GET", doc.Requests[0].Method)
	assert.Equal(t, "https://example.com/plain", doc.Requests[0].URL)
	assert.Equal(t, "GET", doc.Requests[1].Method)
	assert.Equal(t, "/status", doc.Requests[1].URL)
}

func TestParseCRLFAndRequestVersion(t *testing.T) {
	doc := mustParse(t, "POST https://example.com/v1 HTTP/1.1\r\nContent-Type: application/json\r\n\r\n{\"a\":1}\r\n")
	req := doc.Requests[0]
	assert.Equal(t, "POST", req.Method)
	assert.Equal(t, "HTTP/1.1", req.Version)
	assert.JSONEq(t, `{"a":1}`, req.Body)
}

func TestParseRequestScopedVarsAndTitle(t *testing.T) {
	src := "@global = 1\n### Shown Title\n@id := 42\nGET /items/{{id}}\n"
	doc := mustParse(t, src)
	require.Len(t, doc.Globals, 1)
	require.Equal(t, "1", doc.Globals[0].Value)
	req := doc.Requests[0]
	assert.Equal(t, "Shown Title", req.Name)
	require.Len(t, req.Vars, 1)
	assert.Equal(t, "id", req.Vars[0].Name)
	assert.Equal(t, "42", req.Vars[0].Value)
}

func TestParseMetadataNameWinsOverTitle(t *testing.T) {
	src := "### From Separator\n# @title From Title\n# @name fromName\nGET /x\n"
	doc := mustParse(t, src)
	assert.Equal(t, "fromName", doc.Requests[0].Name)
	assert.Equal(t, "fromName", doc.Requests[0].MetaName())
}

func TestParseSeparatorTitleIsNotMetaName(t *testing.T) {
	doc := mustParse(t, "### Shown Title\nGET /x\n")
	assert.Equal(t, "Shown Title", doc.Requests[0].Name)
	assert.Empty(t, doc.Requests[0].MetaName())
}

func TestParseSkipsScripts(t *testing.T) {
	src := "GET https://example.com/x\n\n{\"ok\": true}\n\n> {% client.log('hi') %}\n"
	doc := mustParse(t, src)
	assert.JSONEq(t, `{"ok": true}`, doc.Requests[0].Body)
}

func TestParseFileMissing(t *testing.T) {
	_, err := ParseFile(filepath.Join(t.TempDir(), "missing.http"))
	require.Error(t, err)
}

func TestParseIncludeMissingFile(t *testing.T) {
	_, err := Parse("POST /x\n\n< no-such.json\n", t.TempDir())
	require.Error(t, err)
}

func TestParseEmptyAndUnknownPreamble(t *testing.T) {
	doc := mustParse(t, "\n\nnot a request\n")
	require.Empty(t, doc.Requests)
}

func parseTestdata(t *testing.T, name string) Document {
	t.Helper()
	doc, err := ParseFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return doc
}

func mustParse(t *testing.T, src string) Document {
	t.Helper()
	doc, err := Parse(src, "")
	require.NoError(t, err)
	return doc
}

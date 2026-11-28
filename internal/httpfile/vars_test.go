package httpfile

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrepareSubstitutesAndPrefixesHost(t *testing.T) {
	doc := parseTestdata(t, "host.http")
	req := doc.Requests[0]
	values := Resolve(doc, req, nil)
	got := Prepare(req, values)
	assert.Equal(t, "https://httpbin.org/post", got.URL)
	assert.Equal(t, "GET", got.Method)
}

func TestPrepareNestedVariablesAndOverlay(t *testing.T) {
	doc := parseTestdata(t, "variables.http")
	req := doc.Requests[0]
	values := Resolve(doc, req, map[string]string{"token": "secret"})
	got := Prepare(req, values)
	assert.Equal(t, "https://example.com/anything?q=bar_Extended", got.URL)
	require.Len(t, got.Headers, 1)
	assert.Equal(t, "Bearer secret", got.Headers[0].Value)
}

func TestPrepareLeavesUnknownPlaceholders(t *testing.T) {
	req := Request{
		Method: "GET",
		URL:    "https://example.com/{{missing}}",
		Headers: []Header{
			{Name: "X-Id", Value: "{{id}}"},
		},
		Body: `{"n":"{{name}}"}`,
	}
	got := Prepare(req, map[string]string{"id": "9"})
	assert.Equal(t, "https://example.com/{{missing}}", got.URL)
	assert.Equal(t, "9", got.Headers[0].Value)
	assert.JSONEq(t, `{"n":"{{name}}"}`, got.Body)
}

func TestPrepareUnescapesMustaches(t *testing.T) {
	req := Request{Method: "POST", URL: "https://example.com", Body: `\{\{literal\}\}`}
	got := Prepare(req, nil)
	assert.Equal(t, "{{literal}}", got.Body)
}

func TestPrepareRequestVarsOverrideGlobals(t *testing.T) {
	doc := Document{
		Globals: []Variable{{Name: "id", Value: "global"}},
		Requests: []Request{{
			Method: "GET",
			URL:    "/{{id}}",
			Vars:   []Variable{{Name: "id", Value: "local"}},
		}},
	}
	req := doc.Requests[0]
	values := Resolve(doc, req, map[string]string{"id": "overlay"})
	got := Prepare(req, values)
	assert.Equal(t, "/overlay", got.URL)
}

func TestDisplayVarsIncludesReferencedAndDefined(t *testing.T) {
	doc := parseTestdata(t, "multiple.http")
	req := doc.Requests[1]
	vars := DisplayVars(doc, req, map[string]string{"name": "Ada"})
	got := map[string]string{}
	for _, v := range vars {
		got[v.Name] = v.Value
	}
	assert.Equal(t, "https://api.example.com", got["host"])
	assert.Equal(t, "Ada", got["name"])
}

func TestReferencedExtractsSimpleIdentifiers(t *testing.T) {
	req := Request{
		URL: "{{host}}/users/{{id}}",
		Headers: []Header{
			{Value: "Bearer {{token}}"},
		},
		Body: `{{foo.bar}} and {{name}}`,
	}
	got := Referenced(req)
	want := []string{"host", "id", "token", "name"}
	require.Equal(t, want, got)
}

func TestPrepareEmptyMethodDefaultsToGET(t *testing.T) {
	got := Prepare(Request{URL: "https://example.com"}, nil)
	assert.Equal(t, "GET", got.Method)
}

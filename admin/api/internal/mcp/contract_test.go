package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/eetr-ai/home-lab/admin/api/internal/openapi"
)

// examples has a call for every tool, with every argument set. A tool without one
// fails the test below, so adding a tool means saying how it is called.
var examples = map[string]map[string]any{
	"whoami":                      {},
	"postgres_list_databases":     {},
	"postgres_list_roles":         {},
	"postgres_list_extensions":    {"database": "app"},
	"postgres_list_tables":        {"database": "app"},
	"postgres_get_privileges":     {"database": "app", "role": "app_user"},
	"postgres_query":              {"database": "app", "sql": "SELECT 1"},
	"mongo_list_databases":        {},
	"mongo_list_collections":      {"database": "app"},
	"mongo_list_users":            {"database": "app"},
	"mongo_find":                  {"database": "app", "collection": "c", "filter": map[string]any{"a": 1}, "projection": map[string]any{"a": 1}, "sort": []any{map[string]any{"field": "a", "direction": 1}}, "limit": 5},
	"secrets_list":                {"namespace": "app"},
	"namespaces_list":             {},
	"namespaces_get_status":       {"namespace": "app"},
	"helm_list_deployments":       {"namespace": "app"},
	"helm_get_deployment":         {"deployment": "id-1"},
	"helm_get_job":                {"job": "job-1", "logLines": 5},
	"helm_list_releases":          {},
	"helm_get_release_history":    {"namespace": "app", "release": "web"},
	"postgres_create_database":    {"name": "app", "owner": "app_user"},
	"postgres_set_database_owner": {"database": "app", "owner": "app_user"},
	"postgres_add_extension":      {"database": "app", "extension": "vector"},
	"postgres_create_role": {"name": "app_user", "credential": map[string]any{"namespace": "app", "name": "s", "usernameKey": "u", "passwordKey": "p", "databaseKey": "d"}, "database": "app",
		"canCreateDatabase": true, "canCreateRole": true},
	"postgres_rotate_password": {"role": "app_user", "credential": map[string]any{"namespace": "app", "name": "s", "usernameKey": "u", "passwordKey": "p", "databaseKey": "d"}, "database": "app"},
	"postgres_change_privileges": {"database": "app", "role": "app_user", "changes": []any{map[string]any{
		"action": "grant", "target": "table", "schema": "public", "objects": []any{"t"},
		"privileges": []any{"SELECT"}, "owner": "app_user"}}},
	"postgres_drop_database":  {"database": "app", "confirm": "app"},
	"postgres_drop_role":      {"role": "app_user", "confirm": "app_user"},
	"mongo_create_database":   {"name": "app", "collection": "c"},
	"mongo_create_collection": {"database": "app", "collection": "c"},
	"mongo_create_user":       {"database": "app", "user": "app_user", "roles": []any{map[string]any{"name": "readWrite", "database": "app"}}, "credential": map[string]any{"namespace": "app", "name": "s", "usernameKey": "u", "passwordKey": "p", "databaseKey": "d"}},
	"mongo_set_roles":         {"database": "app", "user": "app_user", "roles": []any{map[string]any{"name": "readWrite", "database": "app"}}},
	"mongo_rotate_password":   {"database": "app", "user": "app_user", "credential": map[string]any{"namespace": "app", "name": "s", "usernameKey": "u", "passwordKey": "p", "databaseKey": "d"}},
	"mongo_drop_database":     {"database": "app", "confirm": "app"},
	"mongo_drop_collection":   {"database": "app", "collection": "c", "confirm": "c"},
	"mongo_drop_user":         {"database": "app", "user": "app_user", "confirm": "app_user"},
	"secrets_create":          {"namespace": "app", "name": "s", "data": map[string]any{"a": map[string]any{"generate": "password", "length": 20}, "b": map[string]any{"value": "x"}}},
	"secrets_edit":            {"namespace": "app", "name": "s", "replace": map[string]any{"a": map[string]any{"generate": "password", "length": 20}, "b": map[string]any{"value": "x"}}, "add": map[string]any{"a": map[string]any{"generate": "password", "length": 20}, "b": map[string]any{"value": "x"}}, "remove": []any{"k"}},
	"secrets_delete":          {"namespace": "app", "name": "s", "confirm": "s"},
	"namespaces_create":       {"namespace": "app"},
	"namespaces_enrol_helm":   {"namespace": "app"},
	"namespaces_revoke_helm":  {"namespace": "app", "confirm": "app"},
	"namespaces_delete":       {"namespace": "app", "confirm": "app", "force": true},
	"helm_declare_deployment": {"namespace": "app", "name": "web", "chartRef": "oci://registry.example.invalid/charts/app",
		"chartVersion": "1.0.0", "valuesYaml": "a: 1"},
	"helm_save_version":        {"deployment": "id-1", "chartVersion": "1.0.0", "valuesYaml": "a: 1"},
	"helm_roll_out":            {"deployment": "id-1", "version": 1, "rollbackOnFailure": true},
	"helm_patch_and_roll_out":  {"deployment": "id-1", "chartVersion": "1.0.0", "values": map[string]any{"a": 1}, "rollbackOnFailure": true},
	"helm_roll_back":           {"namespace": "app", "release": "web", "revision": 1},
	"helm_uninstall":           {"namespace": "app", "release": "web", "confirm": "web"},
	"helm_forget_deployment":   {"deployment": "id-1", "confirm": "web"},
	"helm_list_chart_versions": {"chartRef": "oci://registry.example.invalid/charts/app"},
}

// readsWithPOST are the tools that read through a route that is not a GET.
var readsWithPOST = []string{"mongo_find"}

// Every tool has to call routes that exist, with parameters and body fields those
// routes know. The API refuses an unknown field, so a renamed one would otherwise
// be found by an agent rather than by the build.
func TestEveryToolMatchesTheDescribedAPI(t *testing.T) {
	api := newContract(t)
	session := newHarness(t, newProvider(), api, operator).connect(t)

	listed, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range listed.Tools {
		names[tool.Name] = true
		t.Run(tool.Name, func(t *testing.T) {
			arguments, ok := examples[tool.Name]
			if !ok {
				t.Fatal("no example call; add one to examples")
			}
			properties, _ := tool.InputSchema.(map[string]any)["properties"].(map[string]any)
			for property := range properties {
				if _, ok := arguments[property]; !ok {
					t.Errorf("the example does not set %q", property)
				}
			}

			api.reset()
			if text, failed := callTool(t, session, tool.Name, arguments); failed {
				t.Fatalf("the call failed: %s", text)
			}
			if len(api.methods) == 0 {
				t.Fatal("the tool called no route")
			}
			for _, problem := range api.problems {
				t.Error(problem)
			}

			onlyGets := !slices.ContainsFunc(api.methods, func(m string) bool { return m != http.MethodGet })
			if tool.Annotations.ReadOnlyHint && !onlyGets && !slices.Contains(readsWithPOST, tool.Name) {
				t.Errorf("marked as reading, and it sends %v", api.methods)
			}
			if slices.Contains(api.methods, http.MethodDelete) && arguments["confirm"] == nil {
				t.Error("it deletes something without asking for the name twice")
			}
			if tool.Description == "" || tool.Annotations.DestructiveHint == nil {
				t.Error("no description, or no word on whether it destroys anything")
			}
		})
	}
	for name := range examples {
		if !names[name] {
			t.Errorf("there is an example for %s, which is not a tool", name)
		}
	}
}

// contract is an API that accepts what the OpenAPI document describes and nothing
// else, and answers with an example of what it says it returns.
type contract struct {
	document struct {
		Paths      map[string]map[string]operation `json:"paths"`
		Components struct {
			Schemas map[string]schema `json:"schemas"`
		} `json:"components"`
	}

	mu       sync.Mutex
	methods  []string
	problems []string
}

type operation struct {
	Parameters []struct {
		Name string `json:"name"`
		In   string `json:"in"`
	} `json:"parameters"`
	RequestBody *struct {
		Content map[string]struct {
			Schema schema `json:"schema"`
		} `json:"content"`
	} `json:"requestBody"`
}

type schema struct {
	Ref                  string            `json:"$ref"`
	OneOf                []schema          `json:"oneOf"`
	Properties           map[string]schema `json:"properties"`
	Items                *schema           `json:"items"`
	AdditionalProperties json.RawMessage   `json:"additionalProperties"`
}

func newContract(t *testing.T) *contract {
	t.Helper()
	c := &contract{}
	if err := json.Unmarshal(openapi.Spec(), &c.document); err != nil {
		t.Fatalf("parse the embedded spec: %v", err)
	}
	return c
}

func (c *contract) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.methods, c.problems = nil, nil
}

func (c *contract) problem(format string, args ...any) {
	c.problems = append(c.problems, fmt.Sprintf(format, args...))
}

func (c *contract) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.methods = append(c.methods, r.Method)

	found, ok := c.find(r)
	if !ok {
		c.problem("%s %s is not described", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	for name := range r.URL.Query() {
		if !slices.ContainsFunc(found.Parameters, func(p struct {
			Name string `json:"name"`
			In   string `json:"in"`
		}) bool {
			return p.In == "query" && p.Name == name
		}) {
			c.problem("%s %s takes no %q parameter", r.Method, r.URL.Path, name)
		}
	}
	c.checkBody(r, found)
	c.answer(w, r)
}

func (c *contract) find(r *http.Request) (operation, bool) {
	got := strings.Split(r.URL.EscapedPath(), "/")
	for path, operations := range c.document.Paths {
		want := strings.Split(path, "/")
		if len(want) != len(got) {
			continue
		}
		matches := true
		for i := range want {
			matches = matches && (want[i] == got[i] || strings.HasPrefix(want[i], "{"))
		}
		if found, ok := operations[strings.ToLower(r.Method)]; matches && ok {
			return found, true
		}
	}
	return operation{}, false
}

func (c *contract) checkBody(r *http.Request, found operation) {
	raw, _ := io.ReadAll(r.Body)
	if found.RequestBody == nil {
		if len(raw) > 0 {
			c.problem("%s %s takes no body", r.Method, r.URL.Path)
		}
		return
	}
	var body any
	if err := json.Unmarshal(raw, &body); err != nil {
		c.problem("%s %s needs a JSON body: %v", r.Method, r.URL.Path, err)
		return
	}
	c.checkValue("body", body, found.RequestBody.Content["application/json"].Schema)
}

func (c *contract) checkValue(at string, value any, s schema) {
	s = c.resolve(s)
	switch typed := value.(type) {
	case map[string]any:
		if len(s.Properties) == 0 {
			if len(s.AdditionalProperties) == 0 && at == "body" {
				c.problem("%s has no described fields", at)
			}
			return
		}
		for name, field := range typed {
			described, ok := s.Properties[name]
			if !ok {
				c.problem("%s has no field %q", at, name)
				continue
			}
			c.checkValue(at+"."+name, field, described)
		}
	case []any:
		if s.Items == nil {
			c.problem("%s is not a list", at)
			return
		}
		for _, item := range typed {
			c.checkValue(at+"[]", item, *s.Items)
		}
	}
}

// resolve follows a reference, including the oneOf the generator wraps bodies in.
func (c *contract) resolve(s schema) schema {
	for _, option := range s.OneOf {
		if option.Ref != "" {
			s = option
		}
	}
	if s.Ref != "" {
		return c.document.Components.Schemas[strings.TrimPrefix(s.Ref, "#/components/schemas/")]
	}
	return s
}

// answer is enough of a reply for the tools that read one before going on.
func (c *contract) answer(w http.ResponseWriter, r *http.Request) {
	body := `{}`
	if r.Method == http.MethodGet {
		switch r.URL.Path {
		case "/api/secret-values":
			body = `{"value":"generated"}`
		case "/api/kubernetes/namespaces/app":
			body = `{"helmManaged":true}`
		case "/api/kubernetes/namespaces/app/secrets":
			body = `[]`
		case "/api/postgres/roles":
			body = `[{"name":"app_user","canLogin":true,"connectionLimit":-1}]`
		case "/api/helm/deployments/id-1":
			body = `{"namespace":"app","releaseName":"web"}`
		case "/api/mongo/databases/app/users":
			body = `[{"name":"app_user","roles":[{"name":"readWrite","database":"app"}]}]`
		}
	}
	_, _ = w.Write([]byte(body))
}

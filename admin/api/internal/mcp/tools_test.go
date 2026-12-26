package mcp

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/eetr-ai/home-lab/admin/api/internal/auth"
	httpx "github.com/eetr-ai/home-lab/admin/api/internal/http"
)

func TestAToolActsAsThePersonWhoSignedIn(t *testing.T) {
	var seen auth.Subject
	h := newHarness(t, newProvider(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen, _ = auth.SubjectFrom(r.Context())
		httpx.JSON(w, http.StatusOK, map[string]string{})
	}), operator)

	if text, failed := callTool(t, h.connect(t), "whoami", nil); failed {
		t.Fatal(text)
	}
	want := auth.Subject{ID: "user-1", Email: operator, ClientID: "agent-client", Via: "mcp"}
	if seen != want {
		t.Errorf("the route saw %+v, want %+v", seen, want)
	}
}

// Two replicas serve this with nothing pinning a client to either, so a session
// that lived in one would fail on every other request.
func TestReplicasAreInterchangeable(t *testing.T) {
	api := answering(http.StatusOK, `[]`)
	first, second := newHarness(t, newProvider(), api, operator), newHarness(t, newProvider(), api, operator)

	turn := 0
	alternating := http.NewServeMux()
	alternating.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		turn++
		target := first
		if turn%2 == 0 {
			target = second
		}
		target.server.Config.Handler.ServeHTTP(w, r)
	})
	h := newHarness(t, newProvider(), api, operator)
	h.server.Config.Handler = alternating

	session := h.connect(t)
	for range 4 {
		if text, failed := callTool(t, session, "namespaces_list", nil); failed || text != "[]" {
			t.Fatalf("got %q, failed %v", text, failed)
		}
	}
	if turn < 5 {
		t.Fatalf("only %d requests reached the replicas; the test proved nothing", turn)
	}
}

func TestTheAuditLineNamesTheCallAndNotItsArguments(t *testing.T) {
	h := newHarness(t, newProvider(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.Error(w, http.StatusBadRequest, "invalid_query", "syntax error near hunter2")
	}), operator)

	text, failed := callTool(t, h.connect(t), "postgres_query",
		map[string]any{"database": "app", "sql": "SELECT 'hunter2'"})
	if !failed || !strings.Contains(text, "syntax error") {
		t.Errorf("the caller was not told why: %q", text)
	}

	logs := h.logs.String()
	for _, want := range []string{"postgres_query", `"target":"app"`, operator + " via mcp", "agent-client", `"status":400`} {
		if !strings.Contains(logs, want) {
			t.Errorf("the log does not say %q: %s", want, logs)
		}
	}
	if strings.Contains(logs, "hunter2") {
		t.Errorf("an argument reached the log: %s", logs)
	}
}

func TestADeploymentKeepsOnlyItsCurrentValues(t *testing.T) {
	asked := ""
	h := newHarness(t, newProvider(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.RawQuery
		answering(http.StatusOK, `{"current":{"version":2,"valuesYaml":"now: 1"},
			"versions":[{"version":2,"valuesYaml":""},{"version":1,"valuesYaml":""}]}`).ServeHTTP(w, r)
	}), operator)

	text, failed := callTool(t, h.connect(t), "helm_get_deployment", map[string]any{"deployment": "id"})
	if failed {
		t.Fatal(text)
	}
	// Filtering here alone would be too late for a history past the size limit.
	if asked != "currentValuesOnly=true" {
		t.Errorf("the API was asked for %q", asked)
	}
	if !strings.Contains(text, "now: 1") || strings.Count(text, "valuesYaml") != 1 {
		t.Errorf("got %s", text)
	}
	if strings.Count(text, `"version"`) != 3 {
		t.Errorf("the versions themselves have to stay: %s", text)
	}
}

// The SDK hands a tool its arguments through a map, so the order has to travel as
// a list and only become MongoDB's document on the way out.
func TestACompoundSortReachesTheAPIInOrder(t *testing.T) {
	var body []byte
	h := newHarness(t, newProvider(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		httpx.JSON(w, http.StatusOK, map[string]string{})
	}), operator)

	text, failed := callTool(t, h.connect(t), "mongo_find", map[string]any{
		"database": "app", "collection": "jobs", "sort": []any{
			map[string]any{"field": "priority", "direction": -1},
			map[string]any{"field": "createdAt", "direction": 1},
			map[string]any{"field": `a"b`, "direction": map[string]any{"$meta": "textScore"}},
		},
	})
	if failed {
		t.Fatal(text)
	}
	if want := `"sort":{"priority":-1,"createdAt":1,"a\"b":{"$meta":"textScore"}}`; !strings.Contains(string(body), want) {
		t.Errorf("sent %s, want %s in it", body, want)
	}
}

func TestAJobIsReportedBeforeItHasALog(t *testing.T) {
	h := newHarness(t, newProvider(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/logs") {
			httpx.Error(w, http.StatusNotFound, "not_found", "no pod yet")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"phase": "pending"})
	}), operator)

	text, failed := callTool(t, h.connect(t), "helm_get_job", map[string]any{"job": "j"})
	if failed || !strings.Contains(text, `"phase":"pending"`) || !strings.Contains(text, "no pod yet") {
		t.Errorf("got %q, failed %v", text, failed)
	}
}

func TestAnAnswerTooLargeForAConversationIsRefused(t *testing.T) {
	h := newHarness(t, newProvider(), answering(http.StatusOK, `"`+strings.Repeat("x", maxResultBytes)+`"`), operator)
	if text, failed := callTool(t, h.connect(t), "namespaces_list", nil); !failed || len(text) > 500 {
		t.Errorf("failed = %v with %d bytes", failed, len(text))
	}
}

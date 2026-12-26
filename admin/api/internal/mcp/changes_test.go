package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	httpx "github.com/eetr-ai/home-lab/admin/api/internal/http"
)

const minted = "minted-password-value"

// lab is a fake API that keeps what was sent to it. A route can be replaced to
// make it fail; the rest answer the way a healthy lab with one login would.
type lab struct {
	calls   []string
	bodies  map[string]map[string]any
	replace map[string]http.HandlerFunc
}

func newLab() *lab {
	return &lab{bodies: map[string]map[string]any{}, replace: map[string]http.HandlerFunc{}}
}

var labReads = map[string]string{
	"GET /api/secret-values":                     `{"value":"` + minted + `"}`,
	"GET /api/kubernetes/namespaces/app":         `{"helmManaged":true}`,
	"GET /api/kubernetes/namespaces/app/secrets": `[]`,
	"GET /api/helm/deployments/id-1":             `{"namespace":"app","releaseName":"web"}`,
	"GET /api/helm/deployments/own":              `{"namespace":"panel","releaseName":"home-lab-admin"}`,
}

func (l *lab) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	call := r.Method + " " + r.URL.Path
	if r.Method != http.MethodGet {
		l.calls = append(l.calls, call)
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		l.bodies[call] = body
	}
	if handler, ok := l.replace[call]; ok {
		handler(w, r)
		return
	}
	if body, ok := labReads[call]; ok {
		_, _ = w.Write([]byte(body))
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"done": call})
}

func reply(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

const (
	appSecrets  = "/api/kubernetes/namespaces/app/secrets" //nolint:gosec // a path, not a credential
	theSecret   = appSecrets + "/app-user-credentials"
	createRole  = "POST /api/postgres/roles"
	rotateRole  = "PUT /api/postgres/roles/app_user/password"
	readSecrets = "GET " + appSecrets
)

func TestADeleteWithTheWrongNameSendsNothing(t *testing.T) {
	api := newLab()
	session := newHarness(t, newProvider(), api, operator).connect(t)

	checked := 0
	for name, arguments := range examples {
		confirm, ok := arguments["confirm"].(string)
		if !ok {
			continue
		}
		checked++
		for _, wrong := range []string{"", strings.ToUpper(confirm), confirm + " ", "other"} {
			changed := map[string]any{}
			for key, value := range arguments {
				changed[key] = value
			}
			changed["confirm"] = wrong
			if text, failed := callTool(t, session, name, changed); !failed || !strings.Contains(text, "nothing was removed") {
				t.Errorf("%s accepted %q: %s", name, wrong, text)
			}
		}
	}
	if len(api.calls) > 0 {
		t.Errorf("the API was sent %v", api.calls)
	}
	if checked == 0 {
		t.Fatal("no tool asks for confirmation; the test proved nothing")
	}
}

func TestIssuingACredentialSavesItAndSaysNothingOfIt(t *testing.T) {
	tests := []struct {
		name     string
		tool     string
		login    string
		existing string
		args     map[string]any
		secret   string
		saved    map[string]any
	}{
		{name: "a new role", tool: "postgres_create_role", login: createRole, secret: "PUT " + theSecret,
			args: map[string]any{"name": "app_user", "database": "app",
				"credential": map[string]any{"namespace": "app", "databaseKey": "db"}},
			saved: map[string]any{"overwrite": false,
				"data": map[string]any{"username": "app_user", "password": minted, "db": "app"}}},
		{name: "a rotated role", tool: "postgres_rotate_password", login: rotateRole, secret: "PATCH " + theSecret,
			existing: `[{"name":"app-user-credentials","keys":["password","other"],"removable":true}]`,
			args:     map[string]any{"role": "app_user", "credential": map[string]any{"namespace": "app"}},
			saved: map[string]any{"replace": map[string]any{"password": minted},
				"add": map[string]any{"username": "app_user"}}},
		{name: "a new user", tool: "mongo_create_user", login: "POST /api/mongo/databases/app/users",
			secret: "PUT " + theSecret,
			args: map[string]any{"database": "app", "user": "app_user", "roles": []any{map[string]any{"name": "read"}},
				"credential": map[string]any{"namespace": "app"}},
			saved: map[string]any{"overwrite": false,
				"data": map[string]any{"username": "app_user", "password": minted}}},
		{name: "a rotated user with no Secret yet", tool: "mongo_rotate_password",
			login: "PUT /api/mongo/databases/app/users/app_user/password", secret: "PUT " + theSecret,
			args: map[string]any{"database": "app", "user": "app_user", "credential": map[string]any{"namespace": "app"}},
			saved: map[string]any{"overwrite": false,
				"data": map[string]any{"username": "app_user", "password": minted}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			api := newLab()
			if test.existing != "" {
				api.replace[readSecrets] = reply(http.StatusOK, test.existing)
			}
			h := newHarness(t, newProvider(), api, operator)
			text, failed := callTool(t, h.connect(t), test.tool, test.args)
			if failed {
				t.Fatal(text)
			}
			if want := []string{test.login, test.secret}; !slices.Equal(api.calls, want) {
				t.Fatalf("sent %v, want %v", api.calls, want)
			}
			if got := api.bodies[test.login]["password"]; got != minted {
				t.Errorf("the login was given %v", got)
			}
			got, _ := json.Marshal(api.bodies[test.secret])
			want, _ := json.Marshal(test.saved)
			if string(got) != string(want) {
				t.Errorf("saved %s, want %s", got, want)
			}
			if strings.Contains(text, minted) || strings.Contains(h.logs.String(), minted) {
				t.Error("the password is in the result or the log")
			}
		})
	}
}

// Sending any other setting would undo a change made to it in the meantime.
func TestRotatingSendsOnlyThePassword(t *testing.T) {
	api := newLab()
	session := newHarness(t, newProvider(), api, operator).connect(t)
	credential := map[string]any{"namespace": "app"}

	callTool(t, session, "postgres_rotate_password", map[string]any{"role": "app_user", "credential": credential})
	callTool(t, session, "mongo_rotate_password",
		map[string]any{"database": "app", "user": "app_user", "credential": credential})
	for _, call := range []string{rotateRole, "PUT /api/mongo/databases/app/users/app_user/password"} {
		if body := api.bodies[call]; len(body) != 1 || body["password"] != minted {
			t.Errorf("%s was sent %v", call, body)
		}
	}
}

// Clients may run a tool that is not marked as destructive without asking.
func TestToolsThatReplaceSomethingSaySo(t *testing.T) {
	session := newHarness(t, newProvider(), newLab(), operator).connect(t)
	listed, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	replacing := []string{"postgres_set_database_owner", "postgres_change_privileges", "postgres_rotate_password",
		"mongo_set_roles", "mongo_rotate_password", "secrets_edit"}
	found := 0
	for _, tool := range listed.Tools {
		if slices.Contains(replacing, tool.Name) {
			found++
			if !*tool.Annotations.DestructiveHint {
				t.Errorf("%s is not marked as destructive", tool.Name)
			}
		}
	}
	if found != len(replacing) {
		t.Errorf("found %d of the %d tools", found, len(replacing))
	}
}

// Anything that can be known to go wrong has to be found while there is nothing
// to undo.
func TestACredentialThatCannotBeSavedIsNotIssued(t *testing.T) {
	const namespace = "GET /api/kubernetes/namespaces/app"
	existing := `[{"name":"app-user-credentials","keys":["password"],"removable":true}]`
	heldByHelm := `[{"name":"app-user-credentials","reason":"held by Helm"}]`
	tests := []struct {
		name       string
		tool       string
		credential map[string]any
		replace    map[string]string
		want       string
	}{
		{name: "protected", replace: map[string]string{namespace: `{"protected":true,"protectedReason":"off limits"}`},
			want: "off limits"},
		{name: "not enrolled", replace: map[string]string{namespace: `{}`}, want: "namespaces_enrol_helm"},
		{name: "the Secret exists", replace: map[string]string{readSecrets: existing}, want: "already exists"},
		{name: "the Secret is not the panel's to edit", tool: "postgres_rotate_password",
			replace: map[string]string{readSecrets: heldByHelm}, want: "held by Helm"},
		{name: "an illegal name", credential: map[string]any{"name": "App_Secret"}, want: "not a valid Secret name"},
		{name: "an illegal key", credential: map[string]any{"passwordKey": "a b"}, want: "not a valid Secret key"},
		{name: "one key for two things", credential: map[string]any{"passwordKey": "username"}, want: "both to be saved"},
		{name: "a key with nothing to hold", credential: map[string]any{"databaseKey": "db"}, want: "no database was named"},
		{name: "nothing generated", replace: map[string]string{"GET /api/secret-values": `{}`},
			want: "could not be generated"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			api := newLab()
			for call, body := range test.replace {
				api.replace[call] = reply(http.StatusOK, body)
			}
			credential := map[string]any{"namespace": "app"}
			for key, value := range test.credential {
				credential[key] = value
			}
			tool, arguments := "postgres_create_role", map[string]any{"name": "app_user", "credential": credential}
			if test.tool != "" {
				tool, arguments = test.tool, map[string]any{"role": "app_user", "credential": credential}
			}

			text, failed := callTool(t, newHarness(t, newProvider(), api, operator).connect(t), tool, arguments)
			if !failed || !strings.Contains(text, test.want) {
				t.Errorf("got %q, want %q", text, test.want)
			}
			if len(api.calls) > 0 {
				t.Errorf("the API was sent %v", api.calls)
			}
		})
	}
}

func TestALostCredentialIsReportedWithItsRepair(t *testing.T) {
	api := newLab()
	api.replace["PUT "+theSecret] = func(w http.ResponseWriter, _ *http.Request) {
		httpx.Error(w, http.StatusInternalServerError, "internal_error", "the request could not be completed")
	}
	h := newHarness(t, newProvider(), api, operator)
	text, failed := callTool(t, h.connect(t), "postgres_create_role",
		map[string]any{"name": "app_user", "credential": map[string]any{"namespace": "app"}})

	if !failed || !strings.Contains(text, "nobody has it") || !strings.Contains(text, "rotate password") {
		t.Errorf("got %q", text)
	}
	if strings.Contains(text, minted) || strings.Contains(h.logs.String(), minted) {
		t.Error("the password is in the error or the log")
	}
}

// A refusal changed nothing, and saying otherwise would send the caller to repair
// something that is not broken. Any other failure might have changed it.
func TestAFailedPasswordChangeSaysWhetherItMayHaveHappened(t *testing.T) {
	for status, uncertain := range map[int]bool{http.StatusConflict: false, http.StatusInternalServerError: true} {
		api := newLab()
		api.replace[createRole] = reply(status, `{"error":"x","message":"it said no"}`)
		text, failed := callTool(t, newHarness(t, newProvider(), api, operator).connect(t), "postgres_create_role",
			map[string]any{"name": "app_user", "credential": map[string]any{"namespace": "app"}})
		if !failed || strings.Contains(text, "may now have a new password") != uncertain {
			t.Errorf("%d: got %q", status, text)
		}
		if len(api.calls) != 1 {
			t.Errorf("%d: sent %v", status, api.calls)
		}
	}
}

// Once the password is in force, a caller that hangs up must not stop it from
// being saved.
func TestSavingOutlivesTheCaller(t *testing.T) {
	api := newLab()
	ctx, cancel := context.WithCancel(t.Context())
	api.replace[createRole] = func(w http.ResponseWriter, _ *http.Request) {
		cancel()
		_, _ = w.Write([]byte(`{}`))
	}
	var savedWith error
	api.replace["PUT "+theSecret] = func(w http.ResponseWriter, r *http.Request) {
		savedWith = r.Context().Err()
		_, _ = w.Write([]byte(`{}`))
	}
	_, err := createPostgresRole(ctx, &backend{routes: api},
		postgresCreateRoleInput{Name: "app_user", Credential: &credentialSecret{Namespace: "app"}})
	if err != nil || savedWith != nil {
		t.Errorf("err = %v, saved with a context that was %v", err, savedWith)
	}
	if !slices.Contains(api.calls, "PUT "+theSecret) {
		t.Errorf("nothing was saved; sent %v", api.calls)
	}
}

func TestARoleWithoutACredentialCannotLogIn(t *testing.T) {
	api := newLab()
	session := newHarness(t, newProvider(), api, operator).connect(t)
	if text, failed := callTool(t, session, "postgres_create_role", map[string]any{"name": "a_group"}); failed {
		t.Fatal(text)
	}
	if body := api.bodies[createRole]; body["canLogin"] != false || body["password"] != "" {
		t.Errorf("sent %v", body)
	}

	// The API refuses one a password, and then there is nothing to save.
	const rotate = "PUT /api/postgres/roles/a_group/password"
	api.replace[rotate] = reply(http.StatusBadRequest, `{"error":"invalid_request","message":"it cannot log in"}`)
	api.calls = nil
	text, failed := callTool(t, session, "postgres_rotate_password",
		map[string]any{"role": "a_group", "credential": map[string]any{"namespace": "app"}})
	if !failed || !strings.Contains(text, "cannot log in") || !slices.Equal(api.calls, []string{rotate}) {
		t.Errorf("rotating a group's password: %q after %v", text, api.calls)
	}
}

func TestSecretValuesAreStoredAndNotRepeated(t *testing.T) {
	const given = "given-by-the-person"
	api := newLab()
	h := newHarness(t, newProvider(), api, operator)
	session := h.connect(t)
	put, patch := "PUT "+appSecrets+"/s", "PATCH "+appSecrets+"/s"
	values := map[string]any{"a": map[string]any{"value": given}, "b": map[string]any{"generate": "hex"}}

	created, _ := callTool(t, session, "secrets_create", map[string]any{"namespace": "app", "name": "s", "data": values})
	edited, _ := callTool(t, session, "secrets_edit",
		map[string]any{"namespace": "app", "name": "s", "replace": values, "remove": []any{"c"}})

	for call, field := range map[string]string{put: "data", patch: "replace"} {
		sent, _ := json.Marshal(api.bodies[call][field])
		if string(sent) != `{"a":"`+given+`","b":"`+minted+`"}` {
			t.Errorf("%s sent %s", call, sent)
		}
	}
	if api.bodies[put]["overwrite"] != false {
		t.Error("creating a Secret would replace one that is there")
	}
	for _, secret := range []string{given, minted} {
		if strings.Contains(created+edited+h.logs.String(), secret) {
			t.Errorf("%q is in a result or the log", secret)
		}
	}

	for name, value := range map[string]any{"neither": map[string]any{}, "both": map[string]any{"value": "x", "generate": "hex"}} {
		sent := len(api.calls)
		text, failed := callTool(t, session, "secrets_create",
			map[string]any{"namespace": "app", "name": "s", "data": map[string]any{"k": value}})
		if !failed || !strings.Contains(text, "and not both") || len(api.calls) != sent {
			t.Errorf("%s was accepted: %s", name, text)
		}
	}
}

func TestANamespaceIsForcedOnlyWhenAsked(t *testing.T) {
	var query string
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		w.WriteHeader(http.StatusNoContent)
	})
	session := newHarness(t, newProvider(), api, operator).connect(t)
	for force, want := range map[bool]string{false: "", true: "force=true"} {
		text, failed := callTool(t, session, "namespaces_delete",
			map[string]any{"namespace": "app", "confirm": "app", "force": force})
		if failed || text != `{"ok":true}` || query != want {
			t.Errorf("force %v: query %q, answer %q", force, query, text)
		}
	}
}

// An agent that could change the panel's own values could change who is admitted.
func TestAgentsCannotChangeThePanelItself(t *testing.T) {
	api := newLab()
	session := newHarness(t, newProvider(), api, operator).connect(t)

	checked := 0
	for name, arguments := range examples {
		if !strings.HasPrefix(name, "helm_") || strings.HasPrefix(name, "helm_get") || strings.HasPrefix(name, "helm_list") {
			continue
		}
		checked++
		changed := map[string]any{}
		for key, value := range arguments {
			changed[key] = value
		}
		if _, ok := changed["deployment"]; ok {
			changed["deployment"] = "own"
		} else {
			changed["namespace"] = "panel"
		}
		if text, failed := callTool(t, session, name, changed); !failed || !strings.Contains(text, "make them in the panel") {
			t.Errorf("%s was let through: %s", name, text)
		}
	}
	if len(api.calls) > 0 {
		t.Errorf("the API was sent %v", api.calls)
	}
	if checked != 7 {
		t.Errorf("checked %d tools, want the 7 that change Helm", checked)
	}
}

// A deployment that does not say where it goes cannot be shown not to be the panel.
func TestADeploymentWithoutANamespaceIsNotChanged(t *testing.T) {
	api := newLab()
	api.replace["GET /api/helm/deployments/id-1"] = reply(http.StatusOK, `{}`)
	session := newHarness(t, newProvider(), api, operator).connect(t)
	if text, failed := callTool(t, session, "helm_roll_out", map[string]any{"deployment": "id-1"}); !failed || len(api.calls) > 0 {
		t.Errorf("got %q and sent %v", text, api.calls)
	}
}

// Every tool that takes a deployment reads it first, and an answer with the whole
// history in it can be too large to accept.
func TestADeploymentIsReadWithoutItsHistory(t *testing.T) {
	api, read := newLab(), ""
	session := newHarness(t, newProvider(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			read = r.URL.RawQuery
		}
		api.ServeHTTP(w, r)
	}), operator).connect(t)

	checked := 0
	for name, arguments := range examples {
		if _, ok := arguments["deployment"]; !ok {
			continue
		}
		checked++
		read = ""
		_, _ = callTool(t, session, name, arguments)
		if read != "currentValuesOnly=true" {
			t.Errorf("%s asked for %q", name, read)
		}
	}
	if checked != 5 {
		t.Errorf("checked %d tools, want the 5 that take a deployment", checked)
	}
}

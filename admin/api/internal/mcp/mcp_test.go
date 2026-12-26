package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eetr-ai/home-lab/admin/api/internal/auth"
)

const (
	testResource = "https://admin.example.invalid/mcp"
	operator     = "operator@example.invalid"
)

// fakeProvider stands in for the identity provider. Tokens are names here.
type fakeProvider struct {
	mu      sync.Mutex
	grants  map[string]auth.Grant
	info    auth.UserInfo
	infoErr error
	lookups int
}

func newProvider() *fakeProvider {
	return &fakeProvider{
		grants: map[string]auth.Grant{"good": {
			Subject: auth.Subject{ID: "user-1", ClientID: "agent-client"},
			Expiry:  time.Now().Add(time.Hour),
			Scopes:  []string{"openid", "profile", "email"},
		}},
		info: auth.UserInfo{ID: "user-1", Email: operator, EmailVerified: true},
	}
}

func (f *fakeProvider) VerifyGrant(_ context.Context, token string) (auth.Grant, error) {
	grant, ok := f.grants[token]
	if !ok {
		return auth.Grant{}, errors.New("expected audience x, got y")
	}
	return grant, nil
}

func (f *fakeProvider) UserInfo(context.Context, string) (auth.UserInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookups++
	return f.info, f.infoErr
}

// harness is the endpoint over a fake API, with what it logged.
type harness struct {
	url    string
	logs   *bytes.Buffer
	server *httptest.Server
}

func newHarness(t *testing.T, identities provider, api http.Handler, allowed ...string) *harness {
	t.Helper()
	logs := &bytes.Buffer{}
	handler, err := NewHandler(Config{
		ResourceURL: testResource, Issuer: "https://auth.example.invalid", AllowedEmails: allowed,
		OwnNamespace: "panel",
	}, identities, api, slog.New(slog.NewJSONHandler(logs, nil)))
	if err != nil {
		t.Fatalf("build the handler: %v", err)
	}
	mux := http.NewServeMux()
	handler.Register(mux)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return &harness{url: server.URL, logs: logs, server: server}
}

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r) //nolint:wrapcheck // a transport passes errors through
}

// connect opens a real client session against the endpoint.
func (h *harness) connect(t *testing.T) *sdk.ClientSession {
	t.Helper()
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint: h.url + Path, HTTPClient: &http.Client{Transport: bearer{"good"}}, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// callTool runs a tool and returns its text and whether it failed.
func callTool(t *testing.T, session *sdk.ClientSession, name string, args any) (string, bool) {
	t.Helper()
	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	var text strings.Builder
	for _, content := range result.Content {
		if block, ok := content.(*sdk.TextContent); ok {
			text.WriteString(block.Text)
		}
	}
	return text.String(), result.IsError
}

// post sends one raw protocol message, for the cases a client library hides.
func (h *harness) post(t *testing.T, token string) (status int, challenge, body string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, h.url+Path,
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	return response.StatusCode, response.Header.Get("WWW-Authenticate"), readAll(t, response.Body)
}

func answering(status int, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
}

func readAll(t *testing.T, r io.Reader) string {
	t.Helper()
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func mustJSON(t *testing.T, raw string, into any) {
	t.Helper()
	if err := json.Unmarshal([]byte(raw), into); err != nil {
		t.Fatalf("parse %s: %v", raw, err)
	}
}

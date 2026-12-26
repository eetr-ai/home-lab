package mcp

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eetr-ai/home-lab/admin/api/internal/auth"
)

func TestWhoMayUseTheEndpoint(t *testing.T) {
	tests := []struct {
		name    string
		token   string
		allowed []string
		change  func(*fakeProvider)
		want    int
		// challenged is whether the client is told to go and sign in.
		challenged bool
	}{
		{name: "someone on the list", token: "good", allowed: []string{operator}, want: http.StatusOK},
		{name: "the list ignores case and spaces", token: "good", allowed: []string{" Operator@Example.invalid "},
			want: http.StatusOK},
		{name: "no token", allowed: []string{operator}, want: http.StatusUnauthorized, challenged: true},
		{name: "a token the verifier refuses", token: "for-the-panel", allowed: []string{operator},
			want: http.StatusUnauthorized, challenged: true},
		{name: "an expired token", token: "good", allowed: []string{operator},
			change: func(f *fakeProvider) {
				grant := f.grants["good"]
				grant.Expiry = time.Now().Add(-time.Minute)
				f.grants["good"] = grant
			}, want: http.StatusUnauthorized, challenged: true},
		{name: "a token for an application", token: "good", allowed: []string{operator},
			change: func(f *fakeProvider) {
				grant := f.grants["good"]
				grant.Subject.ID = ""
				f.grants["good"] = grant
			}, want: http.StatusUnauthorized, challenged: true},
		{name: "a token without the email scope", token: "good", allowed: []string{operator},
			change: func(f *fakeProvider) {
				grant := f.grants["good"]
				grant.Scopes = []string{"openid"}
				f.grants["good"] = grant
			}, want: http.StatusForbidden, challenged: true},
		{name: "an empty list admits nobody", token: "good", want: http.StatusForbidden},
		{name: "a blank entry admits nobody", token: "good", allowed: []string{" "},
			change: func(f *fakeProvider) { f.info.Email = "" }, want: http.StatusForbidden},
		{name: "someone else", token: "good", allowed: []string{"other@example.invalid"}, want: http.StatusForbidden},
		{name: "an unverified address", token: "good", allowed: []string{operator},
			change: func(f *fakeProvider) { f.info.EmailVerified = false }, want: http.StatusForbidden},
		{name: "the provider names another person", token: "good", allowed: []string{operator},
			change: func(f *fakeProvider) { f.info.ID = "user-2" }, want: http.StatusUnauthorized, challenged: true},
		{name: "the provider refuses the token", token: "good", allowed: []string{operator},
			change: func(f *fakeProvider) { f.infoErr = auth.ErrTokenRefused },
			want:   http.StatusUnauthorized, challenged: true},
		{name: "the provider is down", token: "good", allowed: []string{operator},
			change: func(f *fakeProvider) { f.infoErr = errors.New("connection refused") },
			want:   http.StatusServiceUnavailable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			identities := newProvider()
			if test.change != nil {
				test.change(identities)
			}
			h := newHarness(t, identities, http.NotFoundHandler(), test.allowed...)

			status, challenge, body := h.post(t, test.token)
			if status != test.want {
				t.Fatalf("status = %d, want %d: %s", status, test.want, body)
			}
			if got := strings.Contains(challenge, "resource_metadata="); got != test.challenged {
				t.Errorf("challenge = %q, want one: %v", challenge, test.challenged)
			}
			if strings.Contains(body, "expected audience") || strings.Contains(body, "connection refused") {
				t.Errorf("the reason for a refusal reached the caller: %s", body)
			}
		})
	}
}

func TestIdentityIsRememberedNoLongerThanTheTokenLasts(t *testing.T) {
	identities := newProvider()
	g := newGate(identities, []string{operator}, "", nil)
	now := time.Now()
	g.now = func() time.Time { return now }

	ask := func(token string, expiry time.Time) {
		t.Helper()
		if _, err := g.identify(t.Context(), token, expiry); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(want int, when string) {
		t.Helper()
		if identities.lookups != want {
			t.Errorf("%s: %d lookups, want %d", when, identities.lookups, want)
		}
	}

	long, short := now.Add(time.Hour), now.Add(time.Minute)
	ask("a", long)
	ask("a", long)
	expect(1, "the same token twice")
	ask("b", short)
	expect(2, "another token")

	now = now.Add(2 * time.Minute)
	ask("a", long)
	expect(2, "within the time to live")
	ask("b", short)
	expect(3, "after the token expired")

	now = now.Add(identityTTL)
	ask("a", long)
	expect(4, "after the time to live")

	identities.infoErr = errors.New("down")
	if _, err := g.identify(t.Context(), "c", long); err == nil {
		t.Fatal("a failed lookup was reported as an identity")
	}
	identities.infoErr = nil
	ask("c", long)
	expect(6, "a failure is not remembered")
}

func TestMetadataSaysWhereToSignInAndWhatToAskFor(t *testing.T) {
	h := newHarness(t, newProvider(), http.NotFoundHandler(), operator)

	for _, path := range []string{metadataPath, rootMetadataPath} {
		response, err := http.Get(h.url + path) //nolint:noctx // a test against a local server
		if err != nil {
			t.Fatal(err)
		}
		var metadata struct {
			Resource string   `json:"resource"`
			Servers  []string `json:"authorization_servers"`
			Scopes   []string `json:"scopes_supported"`
		}
		mustJSON(t, readAll(t, response.Body), &metadata)
		_ = response.Body.Close()

		if metadata.Resource != testResource {
			t.Errorf("%s: resource = %q", path, metadata.Resource)
		}
		if len(metadata.Servers) != 1 || metadata.Servers[0] != "https://auth.example.invalid" {
			t.Errorf("%s: authorization servers = %v", path, metadata.Servers)
		}
		if got := strings.Join(metadata.Scopes, " "); got != "openid profile email" {
			t.Errorf("%s: scopes = %q; without email nobody can be identified", path, got)
		}
	}
}

func TestResourceURL(t *testing.T) {
	tests := []struct {
		url  string
		want string
	}{
		{url: "https://admin.example.invalid/mcp",
			want: "https://admin.example.invalid/.well-known/oauth-protected-resource/mcp"},
		{url: "http://localhost:8090/mcp", want: "http://localhost:8090/.well-known/oauth-protected-resource/mcp"},
		{url: "https://admin.example.invalid"},
		{url: "https://admin.example.invalid/mcp/"},
		{url: "https://admin.example.invalid/mcp?x=1"},
		{url: "admin.example.invalid/mcp"},
		{url: "ftp://admin.example.invalid/mcp"},
		{url: "https:///mcp"},
	}
	for _, test := range tests {
		t.Run(test.url, func(t *testing.T) {
			got, err := metadataURLFor(test.url)
			if got != test.want || (err == nil) != (test.want != "") {
				t.Errorf("metadataURLFor() = %q, %v; want %q", got, err, test.want)
			}
		})
	}
}

// The SDK splits the header on any space, so a tab is a token it has accepted.
func TestTheTokenLookedUpIsTheOneThatWasVerified(t *testing.T) {
	for header, want := range map[string]string{
		"Bearer good": "good", "Bearer\tgood": "good", "bearer  good ": "good", "Bearer": "", "": "",
	} {
		request := &http.Request{Header: http.Header{"Authorization": {header}}}
		if got := rawToken(request); got != want {
			t.Errorf("rawToken(%q) = %q, want %q", header, got, want)
		}
	}
}

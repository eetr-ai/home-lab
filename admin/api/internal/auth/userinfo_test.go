package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func TestVerifyGrantReadsExpiryAndScopes(t *testing.T) {
	issuer := newFakeIssuer(t)
	verifier, err := NewOIDCVerifier(t.Context(), issuer.url, testAudience)
	if err != nil {
		t.Fatalf("build verifier: %v", err)
	}

	tests := []struct {
		name  string
		scope any
		want  []string
	}{
		{name: "a delimited string", scope: "openid email", want: []string{"openid", "email"}},
		{name: "an array", scope: []string{"openid", "email"}, want: []string{"openid", "email"}},
		{name: "an empty string", scope: "", want: nil},
		{name: "an unreadable shape", scope: 7, want: nil},
		{name: "no claim", want: nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := issuer.validClaims()
			c.Scope = test.scope
			grant, err := verifier.VerifyGrant(t.Context(), issuer.signWith(t, issuer.key, c))
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			if len(grant.Scopes)+len(test.want) > 0 && !reflect.DeepEqual(grant.Scopes, test.want) {
				t.Errorf("scopes = %v, want %v", grant.Scopes, test.want)
			}
			if !grant.Expiry.Equal(c.Expiry.Time()) || grant.Expiry.Before(time.Now()) {
				t.Errorf("expiry = %v, want the token's %v", grant.Expiry, c.Expiry.Time())
			}
			if grant.Subject.ID != "user-abc" {
				t.Errorf("subject = %q", grant.Subject.ID)
			}
		})
	}
}

// A refusal and an outage have to stay distinguishable: one sends the caller to
// sign in again, and the other must not.
func TestUserInfoTellsARefusalFromAnOutage(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		body        string
		wantRefused bool
		wantErr     bool
	}{
		{name: "an answer", status: http.StatusOK,
			body: `{"sub":"user-abc","email":"a@example.invalid","email_verified":true}`},
		{name: "401", status: http.StatusUnauthorized, wantRefused: true, wantErr: true},
		{name: "403", status: http.StatusForbidden, wantRefused: true, wantErr: true},
		{name: "500", status: http.StatusInternalServerError, wantErr: true},
		{name: "not JSON", status: http.StatusOK, body: "<html>", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Authorization"); got != "Bearer the-token" {
					t.Errorf("authorization = %q", got)
				}
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			info, err := (&OIDCVerifier{userInfoEndpoint: server.URL}).UserInfo(t.Context(), "the-token")
			if (err != nil) != test.wantErr || errors.Is(err, ErrTokenRefused) != test.wantRefused {
				t.Fatalf("err = %v, want error %v and refused %v", err, test.wantErr, test.wantRefused)
			}
			if err == nil && (info.ID != "user-abc" || info.Email != "a@example.invalid" || !info.EmailVerified) {
				t.Errorf("info = %+v", info)
			}
		})
	}
}

func TestActor(t *testing.T) {
	tests := []struct {
		name    string
		subject Subject
		want    string
	}{
		{name: "a person", subject: Subject{ID: "u", Email: "a@example.invalid", ClientID: "c"}, want: "a@example.invalid"},
		{name: "a pipeline", subject: Subject{ClientID: "home-lab-ci"}, want: "home-lab-ci"},
		{name: "only an id", subject: Subject{ID: "u"}, want: "u"},
		{name: "nobody", want: "unknown"},
		{name: "a person's agent", subject: Subject{Email: "a@example.invalid", Via: "mcp"}, want: "a@example.invalid via mcp"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.subject.Actor(); got != test.want {
				t.Errorf("Actor() = %q, want %q", got, test.want)
			}
		})
	}
}

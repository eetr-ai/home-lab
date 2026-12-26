// Package auth authenticates callers of the admin API.
//
// The API is an OAuth 2.1 resource server and nothing else: every caller presents
// a bearer access token issued by the configured OpenID Connect provider, and the
// token is the only credential. There are no API keys, because the two callers
// that matter — the panel's own server and, later, an assistant agent — both act
// on behalf of a person who signed in, and a second credential type would be a
// second thing that can be leaked while proving less.
package auth

import (
	"context"
	"net/http"
	"strings"
)

// Subject identifies the caller a verified token belongs to.
type Subject struct {
	// ID is the provider's stable subject claim. It is the identifier to key
	// anything per-user on, and it does not change between sign-ins.
	ID string
	// Email is present when the token carries the email claim, and empty
	// otherwise. Useful for logs; never an identifier.
	Email string
	// ClientID is the application the token was issued to, from client_id or azp.
	//
	// It is the only identity a client_credentials token carries: this provider
	// leaves `sub` empty for one, so without this a pipeline's changes are
	// attributed to nobody.
	ClientID string
	// Via names what the caller came through when it was not this API's own front
	// door, and is empty when it was. An agent acts with a person's identity, so
	// without this the record could not tell what they did from what it did.
	Via string
}

// Actor names the caller for a record of who changed something.
//
// The email for a person, and the client id for a pipeline, which is the only
// identity a client_credentials token carries here. Never empty: an unattributed
// entry in a history is the one nobody can explain later.
func (s Subject) Actor() string {
	name := "unknown"
	for _, candidate := range []string{s.Email, s.ClientID, s.ID} {
		if candidate != "" {
			name = candidate
			break
		}
	}
	if s.Via != "" {
		return name + " via " + s.Via
	}
	return name
}

// TokenVerifier verifies a raw bearer token and reports whose it is.
//
// Declared here rather than beside its implementation because this is where it is
// consumed, which is what lets the middleware be tested without an identity
// provider on the other end of a network call.
type TokenVerifier interface {
	Verify(ctx context.Context, rawToken string) (Subject, error)
}

type contextKey struct{}

var subjectKey contextKey

// SubjectFrom returns the verified caller carried on a request context, and
// whether there was one. A handler behind Middleware can rely on it being there.
func SubjectFrom(ctx context.Context) (Subject, bool) {
	subject, ok := ctx.Value(subjectKey).(Subject)
	return subject, ok
}

// WithSubject puts a verified caller on a context.
//
// Middleware is the only production caller; it is exported because the context
// key is not, and a handler test otherwise has no way to stand in for
// authentication short of an identity provider.
func WithSubject(ctx context.Context, subject Subject) context.Context {
	return context.WithValue(ctx, subjectKey, subject)
}

// Middleware rejects any request that does not carry a token the verifier
// accepts, and puts the caller on the context of the ones that do.
//
// This is the whole of the API's access control, and it is worth being plain
// about what that means today: it establishes *who* is calling, and nothing
// establishes *what they may do*. Any token this issuer signed for this audience
// can reach every route. Authorization is deliberately not here — it is coming
// as a module in the platform that decides per subject and per action — and
// until it lands, a credential that reaches this API is a fully privileged one.
//
// The seam is Subject on the request context. An authorization layer plugs in
// after this middleware and before the routes, reads the subject, and refuses;
// nothing else has to move.
func Middleware(verifier TokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rawToken, ok := bearerToken(r.Header.Get("Authorization"))
			if !ok {
				unauthorized(w, "a bearer token is required")
				return
			}

			subject, err := verifier.Verify(r.Context(), rawToken)
			if err != nil {
				// Deliberately not echoed. Whether a token expired, was signed by
				// an unknown key, or names the wrong audience is useful to an
				// operator reading logs and useful to an attacker reading
				// responses; only one of them gets it.
				unauthorized(w, "the bearer token is not valid")
				return
			}

			next.ServeHTTP(w, r.WithContext(WithSubject(r.Context(), subject)))
		})
	}
}

// bearerToken pulls the credential out of an Authorization header. RFC 6750
// names the scheme case-insensitively and clients differ, so the comparison is
// too. A header carrying anything other than exactly one token is refused rather
// than guessed at.
func bearerToken(header string) (string, bool) {
	fields := strings.Fields(strings.TrimSpace(header))
	if len(fields) != 2 {
		return "", false
	}
	if !strings.EqualFold(fields[0], "Bearer") {
		return "", false
	}
	return fields[1], true
}

// unauthorized answers a request that carried no usable credential. RFC 6750
// requires the challenge header: without it a client is told no and given nothing
// to act on.
func unauthorized(w http.ResponseWriter, detail string) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="home-lab-admin"`)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"error":"unauthorized","message":"` + detail + `"}`))
}

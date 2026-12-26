package mcp

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/eetr-ai/home-lab/admin/api/internal/auth"
	httpx "github.com/eetr-ai/home-lab/admin/api/internal/http"
)

const (
	// identityTTL is how long an answer about who a token belongs to is reused. It
	// is also how long somebody whose address changed keeps the old one here.
	identityTTL = 5 * time.Minute
	// maxIdentities bounds the cache. Only tokens the issuer signed for this
	// resource reach it, so passing this means something is wrong, and starting
	// over costs one lookup per caller.
	maxIdentities = 1024
	// identityTimeout bounds one question to the identity provider.
	identityTimeout = 10 * time.Second

	// via is what a change made through here says it came through.
	via = "mcp"

	subjectKey = "subject"
)

// provider is what this package needs of the identity provider.
type provider interface {
	VerifyGrant(ctx context.Context, rawToken string) (auth.Grant, error)
	UserInfo(ctx context.Context, rawToken string) (auth.UserInfo, error)
}

// gate decides who may use the endpoint.
//
// Holding a valid token is not enough here, unlike the rest of the API. Clients
// register themselves, and the issuer gives a token to anyone in the environment
// all self-registered clients share. Nothing about that says the person runs this
// lab, so the list of addresses is what does.
type gate struct {
	provider    provider
	allowed     []string
	metadataURL string
	logger      *slog.Logger
	now         func() time.Time

	mu    sync.Mutex
	known map[[sha256.Size]byte]identity
}

// identity is a cached answer from the provider.
type identity struct {
	info    auth.UserInfo
	expires time.Time
}

func newGate(identities provider, allowed []string, metadataURL string, logger *slog.Logger) *gate {
	normalized := make([]string, 0, len(allowed))
	for _, email := range allowed {
		if trimmed := normalizeEmail(email); trimmed != "" {
			normalized = append(normalized, trimmed)
		}
	}
	return &gate{
		provider:    identities,
		allowed:     normalized,
		metadataURL: metadataURL,
		logger:      logger,
		now:         time.Now,
		known:       map[[sha256.Size]byte]identity{},
	}
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// verify checks the token itself. The SDK's middleware calls it, checks the scopes
// it reports, and answers the client.
//
// The SDK writes the error's text into the response, so the reason a token was
// refused is logged here and never returned.
func (g *gate) verify(ctx context.Context, rawToken string, _ *http.Request) (*sdkauth.TokenInfo, error) {
	grant, err := g.provider.VerifyGrant(ctx, rawToken)
	if err != nil {
		g.logger.Info("an MCP token was refused", slog.Any("error", err))
		return nil, sdkauth.ErrInvalidToken
	}
	if grant.Subject.ID == "" {
		// A token for an application rather than a person. There is nobody to look
		// up, so there is nobody to allow.
		g.logger.Info("an MCP token names no person", slog.String("client", grant.Subject.ClientID))
		return nil, sdkauth.ErrInvalidToken
	}

	subject := grant.Subject
	subject.Via = via
	return &sdkauth.TokenInfo{
		UserID:     subject.ID,
		Scopes:     grant.Scopes,
		Expiration: grant.Expiry,
		Extra:      map[string]any{subjectKey: subject},
	}, nil
}

// admit lets a verified caller through when they are on the list.
func (g *gate) admit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := sdkauth.TokenInfoFromContext(r.Context())
		subject, ok := subjectOf(token)
		if !ok {
			httpx.Error(w, http.StatusInternalServerError, "internal_error", "the caller could not be identified")
			return
		}

		info, err := g.identify(r.Context(), rawToken(r), token.Expiration)
		switch {
		case errors.Is(err, auth.ErrTokenRefused), err == nil && info.ID != subject.ID:
			g.logger.Warn("the identity provider does not stand by an MCP token",
				slog.String("subject", subject.ID), slog.Any("error", err))
			w.Header().Set("WWW-Authenticate",
				fmt.Sprintf(`Bearer error="invalid_token", resource_metadata=%q`, g.metadataURL))
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "the bearer token is not valid")
			return
		case err != nil:
			// Not a 401: that sends the client to sign in again, at the very server
			// that is not answering.
			g.logger.Error("an MCP caller could not be identified", slog.Any("error", err))
			httpx.Error(w, http.StatusServiceUnavailable, "identity_unavailable",
				"the identity provider could not say who this is; try again shortly")
			return
		}

		if !g.permits(info) {
			g.logger.Warn("an MCP caller is not on the allowlist",
				slog.String("subject", subject.ID), slog.String("client", subject.ClientID),
				slog.Bool("emailVerified", info.EmailVerified))
			// No challenge header. Signing in again, or asking for more scopes, would
			// come back here with the same person.
			httpx.Error(w, http.StatusForbidden, "forbidden", "this account may not manage the lab: "+
				"its verified email must be listed in admin.web.writeEmails")
			return
		}

		subject.Email = info.Email
		token.Extra[subjectKey] = subject
		next.ServeHTTP(w, r)
	})
}

// permits applies the allowlist.
//
// An empty one permits nobody, the console's rule and not the panel's. Operating
// the lab is something to have been granted in writing, not what an unset variable
// quietly allows everyone in a shared environment.
func (g *gate) permits(info auth.UserInfo) bool {
	return info.EmailVerified && info.Email != "" && slices.Contains(g.allowed, normalizeEmail(info.Email))
}

// identify asks who a token belongs to, or remembers.
//
// Keyed by the token's hash, so a memory dump of this map is not a list of
// credentials. Failures are not remembered.
func (g *gate) identify(ctx context.Context, rawToken string, expiry time.Time) (auth.UserInfo, error) {
	key := sha256.Sum256([]byte(rawToken))
	now := g.now()

	g.mu.Lock()
	cached, ok := g.known[key]
	g.mu.Unlock()
	if ok && now.Before(cached.expires) {
		return cached.info, nil
	}

	ctx, cancel := context.WithTimeout(ctx, identityTimeout)
	defer cancel()
	info, err := g.provider.UserInfo(ctx, rawToken)
	if err != nil {
		return auth.UserInfo{}, err
	}

	expires := now.Add(identityTTL)
	if expiry.Before(expires) {
		expires = expiry
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	for known, entry := range g.known {
		if !now.Before(entry.expires) {
			delete(g.known, known)
		}
	}
	if len(g.known) >= maxIdentities {
		clear(g.known)
	}
	g.known[key] = identity{info: info, expires: expires}
	return info, nil
}

// rawToken reads the credential the SDK's middleware has already accepted, split
// the way it does, so that both see the same one.
func rawToken(r *http.Request) string {
	fields := strings.Fields(r.Header.Get("Authorization"))
	if len(fields) != 2 {
		return ""
	}
	return fields[1]
}

// subjectOf reads the caller off the token the middleware verified.
func subjectOf(token *sdkauth.TokenInfo) (auth.Subject, bool) {
	if token == nil {
		return auth.Subject{}, false
	}
	subject, ok := token.Extra[subjectKey].(auth.Subject)
	return subject, ok
}

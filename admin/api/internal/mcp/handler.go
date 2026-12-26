// Package mcp serves the admin API to agents over the Model Context Protocol.
//
// It adds no capability. Every tool sends an ordinary request to the routes the
// panel already uses, inside this process, carrying the person the agent signed in
// as. The rules about protected namespaces, reserved Secrets, identifiers and
// chart versions therefore apply here because they apply there, and there is one
// copy of each.
//
// What it does add is the front door: this is the only part of the API reachable
// from outside the cluster, so it is also the only part that decides who may use
// it. See gate.
package mcp

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

const (
	// Path is where the protocol is served. The chart routes exactly this path and
	// the metadata below it, and nothing else, to the API.
	Path = "/mcp"
	// metadataPath is where RFC 9728 has a client look for this resource's
	// metadata: the well-known prefix with the resource's own path after it.
	metadataPath = rootMetadataPath + Path
	// rootMetadataPath is where clients that ignore the resource's path look.
	rootMetadataPath = "/.well-known/oauth-protected-resource"

	// maxRequestBytes bounds one message. A values document may be 256 KiB, and
	// escaping it into JSON can grow it.
	maxRequestBytes = 1 << 20
	// responseTimeout replaces the server's thirty seconds for this route, because
	// one tool may make several requests that are each allowed fifteen.
	responseTimeout = 90 * time.Second
)

const (
	scopeOpenID  = "openid"
	scopeProfile = "profile"
	scopeEmail   = "email"
)

// serverVersion describes the set of tools, not the release this binary is part of.
const serverVersion = "1.0.0"

const instructions = `Manages a home lab: PostgreSQL and MongoDB databases, Kubernetes
namespaces and Secrets, and Helm deployments.

Changes are live as soon as a tool returns, with one exception: Helm operations
return a job. Call helm_get_job until it finishes, then helm_get_deployment, and
report success only when the release status is "deployed" AND its chart version is
the one you asked for. A failed upgrade can be rolled back to a "deployed" older one.

Secret values and passwords cannot be read back. Prefer letting the server generate
them, so that they never appear in this conversation.`

// Config is what the MCP endpoint needs to know about where it runs.
type Config struct {
	// ResourceURL is the public URL of Path, exactly as a client reaches it. It is
	// the audience every token must name.
	ResourceURL string
	// Issuer is the authorization server clients are sent to.
	Issuer string
	// AllowedEmails may use the endpoint. Empty means nobody may.
	AllowedEmails []string
	// OwnNamespace is where the panel runs. Agents may not make Helm changes to it.
	OwnNamespace string
}

// Handler serves the protocol and the metadata that lets a client sign in to it.
type Handler struct {
	endpoint http.Handler
	metadata http.Handler
}

// NewHandler builds the endpoint over the API's own routes.
//
// api is the mux behind the bearer-token middleware, not the root: tools arrive
// with a caller this package has already verified.
func NewHandler(config Config, identities provider, api http.Handler, logger *slog.Logger) (*Handler, error) {
	metadataURL, err := metadataURLFor(config.ResourceURL)
	if err != nil {
		return nil, err
	}

	server := sdk.NewServer(
		&sdk.Implementation{Name: "home-lab-admin", Title: "Home Lab Admin", Version: serverVersion},
		// Stated so the default logging capability is not advertised: nothing here
		// sends log notifications.
		&sdk.ServerOptions{Instructions: instructions, Capabilities: &sdk.ServerCapabilities{}},
	)
	registerTools(&toolset{
		server: server, api: &backend{routes: api}, logger: logger, ownNamespace: config.OwnNamespace,
	})

	// Stateless, because two replicas serve this and nothing pins a client to one.
	stream := sdk.NewStreamableHTTPHandler(
		func(*http.Request) *sdk.Server { return server },
		&sdk.StreamableHTTPOptions{
			Stateless:           true,
			JSONResponse:        true,
			MaxRequestBodyBytes: maxRequestBytes,
		},
	)

	gate := newGate(identities, config.AllowedEmails, metadataURL, logger)
	verified := sdkauth.RequireBearerToken(gate.verify, &sdkauth.RequireBearerTokenOptions{
		ResourceMetadataURL: metadataURL,
		Scopes:              []string{scopeOpenID, scopeEmail},
	})

	return &Handler{
		endpoint: http.NewCrossOriginProtection().Handler(
			withResponseTime(verified(gate.admit(stream)))),
		metadata: sdkauth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
			Resource:             config.ResourceURL,
			AuthorizationServers: []string{config.Issuer},
			// Not optional in practice. A client that is told of no scopes asks for
			// none, signs in, and gets a token that cannot be matched to an email.
			ScopesSupported:        []string{scopeOpenID, scopeProfile, scopeEmail},
			BearerMethodsSupported: []string{"header"},
			ResourceName:           "Home Lab Admin",
		}),
	}, nil
}

// Register adds the endpoint to the root mux.
//
// The root and not the /api one: these routes answer an anonymous caller with
// where to sign in, and verify tokens issued for a different audience.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle(Path, h.endpoint)
	mux.Handle(metadataPath, h.metadata)
	mux.Handle(rootMetadataPath, h.metadata)
}

// metadataURLFor checks the resource URL and says where its metadata is.
//
// Checked at startup because the mistake is otherwise found by a client: a wrong
// audience signs in perfectly and is then refused on every call.
func metadataURLFor(resourceURL string) (string, error) {
	parsed, err := url.Parse(resourceURL)
	if err != nil {
		return "", fmt.Errorf("parse the MCP resource URL: %w", err)
	}
	if (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", errors.New("the MCP resource URL must be an absolute http or https URL")
	}
	if parsed.Path != Path || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
		return "", fmt.Errorf("the MCP resource URL must be an origin followed by %s", Path)
	}
	return parsed.Scheme + "://" + parsed.Host + metadataPath, nil
}

// withResponseTime gives this route longer to answer than the server's default.
func withResponseTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Ignored on purpose: a writer that cannot do this keeps the default, which
		// is enough for all but the slowest tools.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(responseTimeout))
		next.ServeHTTP(w, r)
	})
}

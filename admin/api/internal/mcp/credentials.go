package mcp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/util/validation"
)

const (
	// generatedShape is letters and digits only, because a database password ends
	// up in a connection string, where a symbol has to be escaped.
	generatedShape  = "alphanumeric"
	generatedLength = "32"

	// saveTimeout is what the last step gets, whatever is left of the tool's own
	// time. Giving up there would lose a password that is already in force.
	saveTimeout = 15 * time.Second

	defaultUsernameKey = "username"
	defaultPasswordKey = "password"
)

// The fields several of the API's request bodies share.
const (
	fieldName     = "name"
	fieldPassword = "password"
	fieldRoles    = "roles"
)

// secretRoute is one Secret, which is where every credential here ends up.
const secretRoute = "/api/kubernetes/namespaces/{namespace}/secrets/{name}" //nolint:gosec // a path, not a credential

// credentialSecret says where a database login's credential is written.
//
// There is no way to have it returned instead. A password in a tool's result is in
// the model's context, and in whatever keeps a copy of the conversation.
type credentialSecret struct {
	Namespace   string `json:"namespace" jsonschema:"the namespace to write the Secret in; it must be enrolled for Helm"`
	Name        string `json:"name,omitempty" jsonschema:"the Secret's name, <user>-credentials by default"`
	UsernameKey string `json:"usernameKey,omitempty" jsonschema:"the key holding the user name, username by default"`
	PasswordKey string `json:"passwordKey,omitempty" jsonschema:"the key holding the password, password by default"`
	DatabaseKey string `json:"databaseKey,omitempty" jsonschema:"a key to hold the database name; omit for none"`
}

// login is who a credential is for.
type login struct {
	user     string
	database string
}

// secretSummary is what the API says about a Secret, as far as it matters here.
type secretSummary struct {
	Name      string   `json:"name"`
	Keys      []string `json:"keys"`
	Immutable bool     `json:"immutable"`
	Removable bool     `json:"removable"`
	Reason    string   `json:"reason"`
}

// plan is a credential write that has been checked and not yet made.
type plan struct {
	secret credentialSecret
	login  login
	// existing is the Secret already there, or nil.
	existing *secretSummary
}

// credentialResult reports what was done, and where the credential is.
type credentialResult struct {
	Login  json.RawMessage `json:"login"`
	Secret json.RawMessage `json:"secret"`
}

// issue gives a login a new password and saves it to a Secret.
//
// The order is what makes this safe to fail. Everything about the Secret that can
// be known in advance is checked first, while there is nothing to undo; then the
// password takes effect; then it is saved. A failure at the last step leaves a
// login whose password nobody has, and the error says so and how to repair it.
//
// Two calls for one login at the same moment can finish these steps in a
// different order, and leave the Secret with the password that lost. Ordering
// them would take a lock the replicas share; rotating once more repairs it.
func issue(ctx context.Context, api *backend, p plan,
	apply func(ctx context.Context, password string) (json.RawMessage, error),
) (credentialResult, error) {
	password, err := generate(ctx, api, generatedShape, generatedLength)
	if err != nil {
		return credentialResult{}, err
	}
	applied, err := apply(ctx, password)
	if err != nil {
		return credentialResult{}, p.unapplied(err)
	}

	saving, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	saved, err := p.save(saving, api, password)
	if err != nil {
		return credentialResult{}, fmt.Errorf("%s now has a new password, but it could not be saved to the "+
			"Secret %s/%s and nobody has it. Fix the cause, then call the rotate password tool with the same "+
			"Secret to issue another: %w", p.login.user, p.secret.Namespace, p.secret.Name, err)
	}
	return credentialResult{Login: applied, Secret: saved}, nil
}

// unapplied explains a password change that failed.
//
// A refusal changed nothing. Anything else may have been cut off after the
// database had acted, and then the password in force is one nobody has.
func (p plan) unapplied(err error) error {
	if status := statusOf(err); status >= http.StatusBadRequest && status < http.StatusInternalServerError {
		return err
	}
	return fmt.Errorf("%s may now have a new password that nobody has, and the Secret %s/%s was not written. "+
		"Check whether it exists, then call the rotate password tool with the same Secret to issue "+
		"another: %w", p.login.user, p.secret.Namespace, p.secret.Name, err)
}

// planNew checks a Secret that is to be created. One that exists already is
// refused, because something may be using what is in it.
func planNew(ctx context.Context, api *backend, secret credentialSecret, who login) (plan, error) {
	p, err := planCredential(ctx, api, secret, who)
	if err != nil {
		return plan{}, err
	}
	if p.existing != nil {
		return plan{}, fmt.Errorf("the Secret %s/%s already exists; name another", p.secret.Namespace, p.secret.Name)
	}
	return p, nil
}

// planCredential fills in the defaults and checks everything about the write that
// can be known without making it.
//
// The names are checked here as well as in the API, by the same library, because
// the API only gets to refuse them after the login exists.
func planCredential(ctx context.Context, api *backend, secret credentialSecret, who login) (plan, error) {
	secret = secret.withDefaults(who.user)
	if err := secret.check(); err != nil {
		return plan{}, err
	}
	if err := checkWritable(ctx, api, secret.Namespace); err != nil {
		return plan{}, err
	}

	raw, err := api.get(ctx, "/api/kubernetes/namespaces/{namespace}/secrets", secret.Namespace)
	if err != nil {
		return plan{}, err
	}
	var secrets []secretSummary
	if err := json.Unmarshal(raw, &secrets); err != nil {
		return plan{}, fmt.Errorf("read the namespace's Secrets: %w", err)
	}

	p := plan{secret: secret, login: who}
	if i := slices.IndexFunc(secrets, func(s secretSummary) bool { return s.Name == secret.Name }); i >= 0 {
		p.existing = &secrets[i]
		if p.existing.Immutable || !p.existing.Removable {
			return plan{}, fmt.Errorf("the Secret %s/%s cannot be edited: %s", secret.Namespace, secret.Name,
				cmp.Or(p.existing.Reason, "it is immutable"))
		}
	}
	return p, nil
}

// checkWritable asks whether the panel may put a Secret in a namespace.
func checkWritable(ctx context.Context, api *backend, name string) error {
	raw, err := api.get(ctx, "/api/kubernetes/namespaces/{namespace}", name)
	if err != nil {
		return err
	}
	var namespace struct {
		Protected       bool   `json:"protected"`
		ProtectedReason string `json:"protectedReason"`
		HelmManaged     bool   `json:"helmManaged"`
	}
	if err := json.Unmarshal(raw, &namespace); err != nil {
		return fmt.Errorf("read the namespace: %w", err)
	}
	if namespace.Protected {
		return fmt.Errorf("no Secret may be written to %s: it is %s", name, namespace.ProtectedReason)
	}
	if !namespace.HelmManaged {
		return fmt.Errorf("no Secret may be written to %s until it is enrolled; call namespaces_enrol_helm first", name)
	}
	return nil
}

// save writes the credential, touching only the keys it is about when the Secret
// is already there.
func (p plan) save(ctx context.Context, api *backend, password string) (json.RawMessage, error) {
	data := p.data(password)
	args := []string{p.secret.Namespace, p.secret.Name}
	if p.existing == nil {
		return api.send(ctx, request{
			method: http.MethodPut, route: secretRoute, args: args,
			body: map[string]any{"data": data, "overwrite": false},
		})
	}

	replace, create := map[string]string{}, map[string]string{}
	for key, value := range data {
		if slices.Contains(p.existing.Keys, key) {
			replace[key] = value
		} else {
			create[key] = value
		}
	}
	return api.send(ctx, request{
		method: http.MethodPatch, route: secretRoute, args: args,
		body: map[string]any{"replace": replace, "add": create},
	})
}

func (p plan) data(password string) map[string]string {
	data := map[string]string{p.secret.UsernameKey: p.login.user, p.secret.PasswordKey: password}
	if p.secret.DatabaseKey != "" {
		data[p.secret.DatabaseKey] = p.login.database
	}
	return data
}

// notInNames is what a user name may contain and a Secret's name may not.
var notInNames = regexp.MustCompile(`[^a-z0-9]+`)

func (s credentialSecret) withDefaults(user string) credentialSecret {
	if s.Name == "" {
		if stem := strings.Trim(notInNames.ReplaceAllString(strings.ToLower(user), "-"), "-"); stem != "" {
			s.Name = stem + "-credentials"
		}
	}
	s.UsernameKey = cmp.Or(s.UsernameKey, defaultUsernameKey)
	s.PasswordKey = cmp.Or(s.PasswordKey, defaultPasswordKey)
	return s
}

func (s credentialSecret) check() error {
	if len(validation.IsDNS1123Label(s.Name)) > 0 {
		return fmt.Errorf("%q is not a valid Secret name: use lowercase letters, digits and hyphens", s.Name)
	}
	keys := []string{s.UsernameKey, s.PasswordKey}
	if s.DatabaseKey != "" {
		keys = append(keys, s.DatabaseKey)
	}
	for i, key := range keys {
		if len(validation.IsConfigMapKey(key)) > 0 {
			return fmt.Errorf("%q is not a valid Secret key", key)
		}
		// Two fields under one key would leave whichever was written last, and that
		// could be the user name where the password belongs.
		if slices.Contains(keys[:i], key) {
			return fmt.Errorf("two fields are both to be saved as %q", key)
		}
	}
	return nil
}

// generate has the API mint a value, so there is one implementation of that.
func generate(ctx context.Context, api *backend, shape, length string) (string, error) {
	query := url.Values{"shape": {shape}}
	if length != "" {
		query.Set("length", length)
	}
	raw, err := api.send(ctx, request{method: http.MethodGet, route: "/api/secret-values", query: query})
	if err != nil {
		return "", err
	}
	var generated struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(raw, &generated); err != nil || generated.Value == "" {
		// Not wrapped: a parse error can quote what it was reading.
		return "", errors.New("a value could not be generated")
	}
	return generated.Value, nil
}

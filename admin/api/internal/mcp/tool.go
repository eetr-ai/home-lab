package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/eetr-ai/home-lab/admin/api/internal/auth"
)

const (
	// toolTimeout bounds one tool call, under the time the response has.
	toolTimeout = 60 * time.Second
	// maxResultBytes bounds what a tool hands to the model. Past this an answer
	// crowds out the conversation it was meant to help.
	maxResultBytes = 256 << 10
)

// effect is what calling a tool does, which clients use to decide whether to ask.
type effect int

const (
	// reads changes nothing.
	reads effect = iota
	// adds brings something into existence, or changes it in a way that is as easy
	// to change back.
	adds
	// destroys removes or replaces something, or could.
	destroys
)

// toolset is what tools are registered on and run with.
type toolset struct {
	server *sdk.Server
	api    *backend
	logger *slog.Logger
	// ownNamespace is where the panel runs, which Helm tools may not change.
	ownNamespace string
}

// tool describes one operation.
type tool[In any] struct {
	name        string
	title       string
	description string
	effect      effect
	// target names what a call is about, for the audit line. Names only: a tool's
	// arguments can hold credentials, so they are never logged as they came.
	target func(In) string
	// confirm returns what the caller typed and what it has to match, for a tool
	// that removes something. It is checked before anything is sent. This stops a
	// slip and not an intent: the model fills in both.
	confirm func(In) (typed, name string)
	run     func(ctx context.Context, in In) (any, error)
}

// registerTools adds every tool to the server.
func registerTools(t *toolset) {
	registerIdentityTools(t)
	registerPostgresTools(t)
	registerMongoTools(t)
	registerNamespaceTools(t)
	registerSecretTools(t)
	registerHelmTools(t)
}

// add registers a tool, wrapped in what every one of them needs: a verified
// caller on the context, a time limit, and a line in the log.
func add[In any](t *toolset, definition tool[In]) {
	destructive := definition.effect == destroys
	closedWorld := false

	sdk.AddTool(t.server, &sdk.Tool{
		Name:        definition.name,
		Title:       definition.title,
		Description: definition.description,
		Annotations: &sdk.ToolAnnotations{
			Title:           definition.title,
			ReadOnlyHint:    definition.effect == reads,
			DestructiveHint: &destructive,
			OpenWorldHint:   &closedWorld,
		},
	}, func(ctx context.Context, req *sdk.CallToolRequest, in In) (*sdk.CallToolResult, any, error) {
		if req.Extra == nil {
			return nil, nil, errNoCaller
		}
		subject, ok := subjectOf(req.Extra.TokenInfo)
		if !ok {
			return nil, nil, errNoCaller
		}
		ctx, cancel := context.WithTimeout(auth.WithSubject(ctx, subject), toolTimeout)
		defer cancel()

		target := ""
		if definition.target != nil {
			target = definition.target(in)
		}
		started := time.Now()
		result, err := definition.confirmed(ctx, in)
		t.audit(definition.name, target, subject, time.Since(started), err)
		if err != nil {
			return nil, nil, err
		}

		text, err := render(result)
		if err != nil {
			return nil, nil, err
		}
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: text}}}, nil, nil
	})
}

// confirmed runs the tool once the name it was given twice matches itself.
func (d tool[In]) confirmed(ctx context.Context, in In) (any, error) {
	if d.confirm != nil {
		if err := checkConfirmation(d.confirm(in)); err != nil {
			return nil, err
		}
	}
	return d.run(ctx, in)
}

// checkConfirmation compares exactly: a database called App and one called app are
// two databases.
func checkConfirmation(typed, name string) error {
	if typed != name || name == "" {
		return fmt.Errorf("nothing was removed: confirm must repeat the name exactly, and %q is not %q", typed, name)
	}
	return nil
}

var errNoCaller = errors.New("the call carries no verified caller")

// audit records who did what. The status rather than the error's text, which is
// the API's to word and might one day quote what it was sent.
func (t *toolset) audit(name, target string, subject auth.Subject, took time.Duration, err error) {
	attributes := []any{
		slog.String("tool", name),
		slog.String("target", target),
		slog.String("actor", subject.Actor()),
		slog.String("client", subject.ClientID),
		slog.Duration("took", took),
	}
	if err != nil {
		t.logger.Warn("an MCP tool failed", append(attributes, slog.Int("status", statusOf(err)))...)
		return
	}
	t.logger.Info("an MCP tool ran", attributes...)
}

// render turns a tool's result into the text the model reads.
func render(result any) (string, error) {
	if result == nil {
		return `{"ok":true}`, nil
	}
	if raw, ok := result.(json.RawMessage); ok && len(raw) == 0 {
		return `{"ok":true}`, nil
	}

	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	// Left alone, a query result full of angle brackets reads as \u003c.
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(result); err != nil {
		return "", fmt.Errorf("encode the result: %w", err)
	}
	if out.Len() > maxResultBytes {
		return "", fmt.Errorf("the operation succeeded, but its result is %d bytes and the limit is %d; "+
			"ask for something narrower", out.Len(), maxResultBytes)
	}
	return string(bytes.TrimSpace(out.Bytes())), nil
}

// named joins the parts of a target for the audit line.
func named(parts ...string) string {
	var out bytes.Buffer
	for _, part := range parts {
		if part == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteByte('/')
		}
		out.WriteString(part)
	}
	return out.String()
}

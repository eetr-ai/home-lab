package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	httpx "github.com/eetr-ai/home-lab/admin/api/internal/http"
)

// maxReplyBytes bounds what one route may answer with before it is given up on. It
// protects this process's memory; what reaches the model is bounded separately, in
// render.
const maxReplyBytes = 8 << 20

// placeholder is a path parameter in a route, spelled as the mux spells it.
var placeholder = regexp.MustCompile(`\{[a-z]+\}`)

// backend sends requests to the API's own routes without leaving the process.
type backend struct {
	routes http.Handler
}

// request is one call to a route.
type request struct {
	method string
	// route is the path with its parameters in braces, as it is registered, and
	// args are what goes in them, in order.
	route string
	args  []string
	query url.Values
	body  any
}

// apiError is a route's refusal, in its own words.
type apiError struct {
	status  int
	code    string
	message string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("%s (%s)", e.message, e.code)
}

// statusOf is the status a failure carried, or 0 when it never got that far.
func statusOf(err error) int {
	var refused *apiError
	if errors.As(err, &refused) {
		return refused.status
	}
	return 0
}

// get reads a route.
func (b *backend) get(ctx context.Context, route string, args ...string) (json.RawMessage, error) {
	return b.send(ctx, request{method: http.MethodGet, route: route, args: args})
}

// send makes a request and returns the JSON it answered with, or nil for none.
func (b *backend) send(ctx context.Context, req request) (json.RawMessage, error) {
	body, err := b.do(ctx, req)
	if err != nil || len(bytes.TrimSpace(body)) == 0 {
		return nil, err
	}
	return body, nil
}

// do makes a request and returns the body of a successful answer.
//
// The caller has to be on the context already: these routes sit behind the
// middleware that would have put them there, and this goes around it.
func (b *backend) do(ctx context.Context, req request) ([]byte, error) {
	target, err := req.target()
	if err != nil {
		return nil, err
	}

	var body io.Reader = http.NoBody
	if req.body != nil {
		encoded, err := json.Marshal(req.body)
		if err != nil {
			return nil, fmt.Errorf("encode the request body: %w", err)
		}
		body = bytes.NewReader(encoded)
	}
	httpRequest, err := http.NewRequestWithContext(ctx, req.method, target, body)
	if err != nil {
		return nil, fmt.Errorf("build the request: %w", err)
	}

	recorded := &recorder{header: http.Header{}, status: http.StatusOK}
	if err := serve(b.routes, recorded, httpRequest); err != nil {
		return nil, err
	}
	if recorded.status < http.StatusOK || recorded.status >= http.StatusMultipleChoices {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("the operation did not finish in time, and may still have taken effect: %w", ctx.Err())
		}
		return nil, recorded.refusal()
	}
	if recorded.overflowed {
		return nil, errors.New("the answer is too large to return; ask for something narrower")
	}
	return recorded.body.Bytes(), nil
}

// target puts the arguments into the route.
//
// Each has to stay one segment. An empty one, or a dot segment, would make the
// path mean a different route from the one the tool names, which for a delete is a
// different thing deleted. The rest is escaped, so a slash is only a slash.
func (r request) target() (string, error) {
	if len(placeholder.FindAllString(r.route, -1)) != len(r.args) {
		return "", fmt.Errorf("the route %s was given %d arguments", r.route, len(r.args))
	}

	next := 0
	var invalid error
	path := placeholder.ReplaceAllStringFunc(r.route, func(parameter string) string {
		value := r.args[next]
		next++
		if strings.TrimSpace(value) == "" || value == "." || value == ".." {
			invalid = fmt.Errorf("%q is not a valid %s", value, strings.Trim(parameter, "{}"))
			return ""
		}
		return url.PathEscape(value)
	})
	if invalid != nil {
		return "", invalid
	}
	if len(r.query) > 0 {
		path += "?" + r.query.Encode()
	}
	return path, nil
}

// serve runs the handler and turns a panic into an error.
//
// net/http recovers a panicking handler on its own goroutines. A tool runs on one
// of the SDK's, where the same panic would end the process for everybody.
func serve(handler http.Handler, w http.ResponseWriter, r *http.Request) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("a route panicked while serving a tool", slog.Any("panic", recovered),
				slog.String("stack", string(debug.Stack())))
			err = errors.New("the operation failed unexpectedly; the API's log has the details")
		}
	}()
	handler.ServeHTTP(w, r)
	return nil
}

// recorder is the ResponseWriter a route writes a tool's answer into.
type recorder struct {
	header     http.Header
	status     int
	body       bytes.Buffer
	wrote      bool
	overflowed bool
}

func (r *recorder) Header() http.Header { return r.header }

func (r *recorder) WriteHeader(status int) {
	if !r.wrote {
		r.status, r.wrote = status, true
	}
}

// Write keeps up to the limit and discards the rest, reporting it all as written:
// an error here would be logged by the route as a client that hung up.
func (r *recorder) Write(chunk []byte) (int, error) {
	r.wrote = true
	if r.body.Len()+len(chunk) > maxReplyBytes {
		r.overflowed = true
		return len(chunk), nil
	}
	r.body.Write(chunk)
	return len(chunk), nil
}

// SetWriteDeadline exists because a route that streams refuses a writer without
// it. There is no connection here to put a deadline on; the context has one.
func (r *recorder) SetWriteDeadline(time.Time) error { return nil }

// refusal reads the error a route answered with.
func (r *recorder) refusal() error {
	var body httpx.ErrorBody
	if err := json.Unmarshal(r.body.Bytes(), &body); err == nil && body.Message != "" {
		return &apiError{status: r.status, code: body.Error, message: body.Message}
	}
	// The mux's own answer, which is not JSON. A route the API describes and does
	// not serve belongs to something this installation has not configured.
	if r.status == http.StatusNotFound || r.status == http.StatusMethodNotAllowed {
		return &apiError{status: r.status, code: "not_configured",
			message: "this panel is not configured to manage that"}
	}
	return &apiError{status: r.status, code: "unexpected_response",
		message: fmt.Sprintf("the API answered %d", r.status)}
}

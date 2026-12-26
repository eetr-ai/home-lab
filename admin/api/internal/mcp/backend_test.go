package mcp

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	httpx "github.com/eetr-ai/home-lab/admin/api/internal/http"
)

// An argument has to stay the one segment it was meant to be. A name that could
// change which route is reached would turn one delete into another.
func TestArgumentsCannotReachAnotherRoute(t *testing.T) {
	reached := ""
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE /api/things/{name}", func(_ http.ResponseWriter, r *http.Request) {
		reached = "thing " + r.PathValue("name")
	})
	mux.HandleFunc("DELETE /api/things/{name}/parts/{part}", func(_ http.ResponseWriter, r *http.Request) {
		reached = "part " + r.PathValue("name") + " " + r.PathValue("part")
	})
	mux.HandleFunc("DELETE /api/things/{$}", func(http.ResponseWriter, *http.Request) { reached = "everything" })
	api := &backend{routes: mux}

	tests := []struct {
		name string
		arg  string
		want string
	}{
		{name: "a plain name", arg: "a", want: "thing a"},
		{name: "a slash", arg: "a/parts/b", want: "thing a/parts/b"},
		{name: "an escaped slash", arg: "a%2Fparts%2Fb", want: "thing a%2Fparts%2Fb"},
		{name: "a query", arg: "a?force=true", want: "thing a?force=true"},
		{name: "a fragment", arg: "a#b", want: "thing a#b"},
		{name: "dots inside a name", arg: "a..b", want: "thing a..b"},
		{name: "climbing with a slash", arg: "../things", want: "thing ../things"},
		{name: "nothing", arg: ""},
		{name: "a space", arg: " "},
		{name: "a dot", arg: "."},
		{name: "two dots", arg: ".."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reached = ""
			_, err := api.send(t.Context(), request{
				method: http.MethodDelete, route: "/api/things/{name}", args: []string{test.arg},
			})
			if reached != test.want {
				t.Errorf("reached %q, want %q (err %v)", reached, test.want, err)
			}
			if (err == nil) != (test.want != "") {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestSendReportsWhatTheRouteSaid(t *testing.T) {
	tests := []struct {
		name    string
		handler http.Handler
		want    string
		status  int
	}{
		{name: "the API's own refusal", status: http.StatusForbidden, want: "kube-system is protected (protected)",
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				httpx.Error(w, http.StatusForbidden, "protected", "kube-system is protected")
			})},
		{name: "a route nothing serves", handler: http.NewServeMux(), status: http.StatusNotFound,
			want: "not configured"},
		{name: "a redirect is not success", handler: answering(http.StatusMovedPermanently, ""),
			status: http.StatusMovedPermanently, want: "answered 301"},
		{name: "a panic is a failure and not a crash", want: "failed unexpectedly",
			handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })},
		{name: "an answer past the limit", want: "too large",
			handler: answering(http.StatusOK, strings.Repeat("x", maxReplyBytes+1))},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := (&backend{routes: test.handler}).get(t.Context(), "/api/x")
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("err = %v, want %q", err, test.want)
			}
			if got := statusOf(err); got != test.status {
				t.Errorf("status = %d, want %d", got, test.status)
			}
		})
	}
}

// A timeout is ambiguous for a change, and saying so stops an agent from assuming
// it can simply repeat one.
func TestATimeoutSaysTheChangeMayHaveHappened(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	_, err := (&backend{routes: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		httpx.Error(w, http.StatusInternalServerError, "internal_error", "x")
	})}).get(ctx, "/api/x")
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "may still have taken effect") {
		t.Errorf("err = %v", err)
	}
}

// The routes that stream refuse a writer they cannot take the deadline off.
func TestAStreamedLogCanBeRead(t *testing.T) {
	body, err := (&backend{routes: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if httpx.ClearWriteDeadline(w, "test") {
			httpx.StreamText(w, r, strings.NewReader("one\ntwo\n"), "test")
		}
	})}).do(t.Context(), request{method: http.MethodGet, route: "/api/x"})
	if err != nil || string(body) != "one\ntwo\n" {
		t.Errorf("body = %q, err = %v", body, err)
	}
}

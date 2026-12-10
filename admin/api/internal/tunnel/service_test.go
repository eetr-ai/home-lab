package tunnel

import (
	"context"
	"errors"
	"testing"
)

// fakeRepo answers with fixed pods and per-pod, per-path responses.
type fakeRepo struct {
	pods    []Pod
	listErr error
	// answers maps "pod/path" to a body; a key that is missing fails the fetch.
	answers map[string]string
}

func (f *fakeRepo) Where() (string, string) { return "platform-system", "app=cloudflared" }

func (f *fakeRepo) ListPods(context.Context) ([]Pod, error) { return f.pods, f.listErr }

func (f *fakeRepo) Fetch(_ context.Context, p Pod, path string) ([]byte, error) {
	body, ok := f.answers[p.Name+"/"+path]
	if !ok {
		return nil, errors.New("no answer")
	}
	return []byte(body), nil
}

func TestReadStatus(t *testing.T) {
	repo := &fakeRepo{
		pods: []Pod{
			{Name: "healthy", Node: "worker-1", Running: true, Phase: "Running"},
			{Name: "not-ready", Node: "worker-2", Running: true, Phase: "Running"},
			{Name: "silent", Node: "worker-2", Running: true, Phase: "Running"},
			{Name: "pending", Node: "", Running: false, Phase: "Pending"},
		},
		answers: map[string]string{
			"healthy/ready":     `{"status":200,"readyConnections":4}`,
			"healthy/metrics":   cloudflaredSample,
			"not-ready/metrics": "cloudflared_tunnel_ha_connections 0",
			// silent answers nothing at all.
		},
	}

	status, err := NewService(repo).ReadStatus(context.Background())
	if err != nil {
		t.Fatalf("ReadStatus() error = %v", err)
	}
	if status.Namespace != "platform-system" || status.Selector != "app=cloudflared" {
		t.Errorf("where = %q %q", status.Namespace, status.Selector)
	}
	if len(status.Connectors) != 4 {
		t.Fatalf("got %d connectors, want every pod listed", len(status.Connectors))
	}

	healthy, notReady, silent, pending := status.Connectors[0], status.Connectors[1], status.Connectors[2], status.Connectors[3]

	if !healthy.Ready || healthy.Connections != 4 || healthy.Requests != 4 ||
		healthy.Version != "2026.11.0" || len(healthy.Locations) != 4 || healthy.Problem != "" {
		t.Errorf("healthy = %+v", healthy)
	}
	// /ready failing is what not ready looks like; the metrics are still shown.
	if notReady.Ready || notReady.Problem != "" {
		t.Errorf("not-ready = %+v, want not ready with no problem", notReady)
	}
	if silent.Ready || silent.Problem != "metrics did not answer" {
		t.Errorf("silent = %+v, want a problem naming the missing metrics", silent)
	}
	if pending.Ready || pending.Problem != "pod is Pending" {
		t.Errorf("pending = %+v, want a problem naming the phase", pending)
	}
	for _, c := range status.Connectors {
		if c.Locations == nil {
			t.Errorf("%s: locations is nil; the response must carry [] rather than null", c.Pod)
		}
	}
}

func TestReadStatusFailsOnlyWhenListingFails(t *testing.T) {
	repo := &fakeRepo{listErr: ErrUnavailable}
	if _, err := NewService(repo).ReadStatus(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Errorf("ReadStatus() error = %v, want ErrUnavailable", err)
	}
}

func TestReadStatusWithNoConnectorsIsAnEmptyList(t *testing.T) {
	status, err := NewService(&fakeRepo{}).ReadStatus(context.Background())
	if err != nil || status.Connectors == nil || len(status.Connectors) != 0 {
		t.Errorf("ReadStatus() = %+v, %v; want an empty, non-nil list", status, err)
	}
}

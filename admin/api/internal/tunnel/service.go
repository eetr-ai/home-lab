package tunnel

import (
	"context"
	"time"
)

// fetchTimeout bounds each read from a connector. The dashboard waits on this,
// and a connector that does not answer in three seconds is worth reporting as
// such rather than waiting longer for.
const fetchTimeout = 3 * time.Second

// repository is what the service needs from the cluster.
type repository interface {
	Where() (namespace, selector string)
	ListPods(ctx context.Context) ([]Pod, error)
	Fetch(ctx context.Context, p Pod, path string) ([]byte, error)
}

// Service assembles the tunnel's status.
type Service struct {
	repo repository
}

// NewService builds the service.
func NewService(repo repository) *Service {
	return &Service{repo: repo}
}

// ReadStatus reports every connector.
//
// Only listing the pods can fail the request. A connector that is not running,
// or does not answer, is reported on its own row: the card is most useful when
// one replica is down, and that is exactly when failing the whole read would
// hide the replica that is still up.
func (s *Service) ReadStatus(ctx context.Context) (Status, error) {
	namespace, selector := s.repo.Where()
	pods, err := s.repo.ListPods(ctx)
	if err != nil {
		return Status{}, err
	}

	connectors := make([]Connector, 0, len(pods))
	for _, p := range pods {
		connectors = append(connectors, s.readConnector(ctx, p))
	}
	return Status{Namespace: namespace, Selector: selector, Connectors: connectors}, nil
}

// readConnector reads one connector's readiness and metrics.
//
// Readiness comes from /ready, which answers 200 only while an edge connection
// is registered; any other answer, including no answer, is not ready.
func (s *Service) readConnector(ctx context.Context, p Pod) Connector {
	connector := Connector{Pod: p.Name, Node: p.Node, Locations: []string{}}
	if !p.Running {
		connector.Problem = "pod is " + phaseOrUnknown(p.Phase)
		return connector
	}

	readyCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
	_, err := s.repo.Fetch(readyCtx, p, "ready")
	cancel()
	connector.Ready = err == nil

	metricsCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
	body, err := s.repo.Fetch(metricsCtx, p, "metrics")
	cancel()
	if err != nil {
		connector.Problem = "metrics did not answer"
		return connector
	}

	m := parseMetrics(string(body))
	connector.Connections = m.connections
	connector.Locations = m.locations
	connector.Requests = m.requests
	connector.Errors = m.errors
	connector.Version = m.version
	return connector
}

func phaseOrUnknown(phase string) string {
	if phase == "" {
		return "in an unknown state"
	}
	return phase
}

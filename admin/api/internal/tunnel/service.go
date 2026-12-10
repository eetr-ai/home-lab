package tunnel

import (
	"context"
	"sync"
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

	// Concurrently, so the whole read takes as long as the slowest connector
	// rather than the sum of them: with the panel's request budget at twenty
	// seconds, a handful of silent connectors read one after another would time
	// the card out and take the healthy rows with it.
	connectors := make([]Connector, len(pods))
	var wg sync.WaitGroup
	for i, p := range pods {
		wg.Add(1)
		go func() {
			defer wg.Done()
			connectors[i] = s.readConnector(ctx, p)
		}()
	}
	wg.Wait()
	return Status{Namespace: namespace, Selector: selector, Connectors: connectors}, nil
}

// readConnector reads one connector's readiness and metrics.
//
// Readiness comes from /ready, which answers 200 only while an edge connection
// is registered; any other answer, including no answer, is not ready.
func (s *Service) readConnector(ctx context.Context, p Pod) Connector {
	connector := Connector{Pod: p.Name, Node: p.Node, Locations: []string{}}
	switch {
	case p.Terminating:
		connector.Problem = "pod is terminating"
		return connector
	case !p.Running:
		connector.Problem = "pod is " + phaseOrUnknown(p.Phase)
		return connector
	}

	// Both reads at once, each with its own deadline, so a silent connector costs
	// one timeout rather than two.
	var readyErr, metricsErr error
	var body []byte
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		readyCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
		defer cancel()
		_, readyErr = s.repo.Fetch(readyCtx, p, "ready")
	}()
	go func() {
		defer wg.Done()
		metricsCtx, cancel := context.WithTimeout(ctx, fetchTimeout)
		defer cancel()
		body, metricsErr = s.repo.Fetch(metricsCtx, p, "metrics")
	}()
	wg.Wait()

	connector.Ready = readyErr == nil
	if metricsErr != nil {
		connector.Problem = "metrics did not answer"
		return connector
	}

	connector.MetricsAvailable = true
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

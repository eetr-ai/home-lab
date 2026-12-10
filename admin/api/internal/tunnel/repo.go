package tunnel

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// maxBody caps what is read from a connector. cloudflared's metrics are a few
// tens of kilobytes; anything far past that is not cloudflared.
const maxBody = 1 << 20

// Repository finds the connector pods through the Kubernetes API and reads each
// one's metrics listener directly over the pod network.
//
// Directly rather than through the API server's pod proxy, because the proxy
// needs get on pods/proxy, and in the tunnel's namespace that would let the panel
// send requests to every pod there, not only to cloudflared. Listing pods is a
// grant the panel already holds, and the pod address it returns is all a direct
// request needs. The cost is a network path: a NetworkPolicy that stopped the
// panel reaching the connectors would show here as "metrics did not answer".
type Repository struct {
	client    kubernetes.Interface
	http      *http.Client
	namespace string
	selector  string
	port      string
}

// NewRepository reads connectors matching selector in namespace, whose metrics
// listen on port.
func NewRepository(client kubernetes.Interface, namespace, selector, port string) *Repository {
	return &Repository{
		client:    client,
		http:      &http.Client{},
		namespace: namespace,
		selector:  selector,
		port:      port,
	}
}

// Where reports the namespace and selector, for the response.
func (r *Repository) Where() (namespace, selector string) {
	return r.namespace, r.selector
}

// ListPods returns the connector pods, sorted by name.
func (r *Repository) ListPods(ctx context.Context) ([]Pod, error) {
	list, err := r.client.CoreV1().Pods(r.namespace).List(ctx,
		metav1.ListOptions{LabelSelector: r.selector})
	if err != nil {
		return nil, fmt.Errorf("%w: list connector pods: %w", ErrUnavailable, err)
	}
	pods := make([]Pod, 0, len(list.Items))
	for i := range list.Items {
		item := &list.Items[i]
		pods = append(pods, Pod{
			Name:        item.Name,
			Node:        item.Spec.NodeName,
			IP:          item.Status.PodIP,
			Running:     item.Status.Phase == corev1.PodRunning && item.DeletionTimestamp == nil,
			Terminating: item.DeletionTimestamp != nil,
			Phase:       string(item.Status.Phase),
		})
	}
	sort.Slice(pods, func(a, b int) bool { return pods[a].Name < pods[b].Name })
	return pods, nil
}

// Fetch reads one path from a connector's metrics listener. Anything but a 200
// is an error, which is how /ready says a connector is not ready.
func (r *Repository) Fetch(ctx context.Context, p Pod, path string) ([]byte, error) {
	if p.IP == "" {
		return nil, fmt.Errorf("pod %s has no address", p.Name)
	}
	url := "http://" + net.JoinHostPort(p.IP, r.port) + "/" + path
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build request for %s: %w", path, err)
	}
	response, err := r.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", path, err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if response.StatusCode != http.StatusOK {
		return body, fmt.Errorf("%s answered %d", path, response.StatusCode)
	}
	return body, nil
}

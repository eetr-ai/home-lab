package tunnel

// Status is what the Cloudflare tunnel's connectors report about themselves.
type Status struct {
	// Namespace and Selector say where the connectors were looked for, so an
	// empty list reads as "none found there" rather than as a mystery.
	Namespace  string      `json:"namespace"`
	Selector   string      `json:"selector"`
	Connectors []Connector `json:"connectors"`
}

// Connector is one cloudflared replica.
type Connector struct {
	Pod  string `json:"pod"`
	Node string `json:"node"`
	// Ready is cloudflared's own answer: at least one connection to Cloudflare's
	// edge is registered.
	Ready bool `json:"ready"`
	// Connections is how many edge connections it holds; cloudflared opens four.
	Connections int `json:"connections"`
	// Locations are the Cloudflare data centres those connections reach, one per
	// connection, in connection order.
	Locations []string `json:"locations"`
	// Requests and Errors count proxied requests since the connector started.
	Requests int64  `json:"requests"`
	Errors   int64  `json:"errors"`
	Version  string `json:"version"`
	// MetricsAvailable says whether the counts above were read at all. False
	// means the metrics endpoint did not answer, so a zero is unknown rather than
	// a measurement — a connector can be ready and still have no metrics read.
	MetricsAvailable bool `json:"metricsAvailable"`
	// Problem says why the rest is empty when the connector could not be read:
	// a pod that is not running, or one that did not answer.
	Problem string `json:"problem,omitempty"`
}

// Pod is a connector pod as the repository found it.
type Pod struct {
	Name string
	Node string
	IP   string
	// Running is a Running pod that is not being deleted; only those are probed.
	Running bool
	// Terminating is a pod being deleted, which can still report Running.
	Terminating bool
	Phase       string
}

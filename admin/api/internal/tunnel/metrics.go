package tunnel

import (
	"bufio"
	"sort"
	"strconv"
	"strings"
)

// metrics is the part of cloudflared's Prometheus output the panel shows.
type metrics struct {
	connections int
	locations   []string
	requests    int64
	errors      int64
	version     string
}

// parseMetrics reads cloudflared's Prometheus text exposition.
//
// A hand parser rather than the Prometheus client's: five series are needed,
// and the expfmt package would bring a dependency tree for that. Anything it
// does not recognise is skipped, so a cloudflared that adds series, or drops one,
// yields zeros for what is missing rather than an error.
func parseMetrics(text string) metrics {
	var result metrics
	byConnection := map[int]string{}

	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if name, labels, value, ok := splitSample(line); ok {
			result.apply(name, labels, value, byConnection)
		}
	}

	ids := make([]int, 0, len(byConnection))
	for id := range byConnection {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	result.locations = make([]string, 0, len(ids))
	for _, id := range ids {
		result.locations = append(result.locations, byConnection[id])
	}
	return result
}

// apply records one sample, if it is one of the series the panel reads.
func (m *metrics) apply(name string, labels map[string]string, value float64, byConnection map[int]string) {
	switch name {
	case "cloudflared_tunnel_ha_connections":
		m.connections = int(value)
	case "cloudflared_tunnel_total_requests":
		m.requests = int64(value)
	case "cloudflared_tunnel_request_errors":
		m.errors = int64(value)
	case "build_info":
		m.version = labels["version"]
	case "cloudflared_tunnel_server_locations":
		// One series per connection and location it has used; the current one is
		// 1, a location it has moved away from is 0.
		id, err := strconv.Atoi(labels["connection_id"])
		if err == nil && value == 1 && labels["edge_location"] != "" {
			byConnection[id] = labels["edge_location"]
		}
	}
}

// splitSample splits `name{label="value",...} 12` into its parts. A sample may
// carry a trailing timestamp, which is ignored.
func splitSample(line string) (name string, labels map[string]string, value float64, ok bool) {
	labels = map[string]string{}
	var rest string
	if brace := strings.IndexByte(line, '{'); brace >= 0 {
		end := strings.LastIndexByte(line, '}')
		if end < brace {
			return "", nil, 0, false
		}
		name = line[:brace]
		labels = parseLabels(line[brace+1 : end])
		rest = strings.TrimSpace(line[end+1:])
	} else {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return "", nil, 0, false
		}
		name, rest = fields[0], strings.Join(fields[1:], " ")
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "", nil, 0, false
	}
	parsed, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return "", nil, 0, false
	}
	return name, labels, parsed, true
}

// parseLabels reads `a="1",b="x\"y"` into a map, honouring escaped quotes.
func parseLabels(text string) map[string]string {
	labels := map[string]string{}
	for len(text) > 0 {
		eq := strings.IndexByte(text, '=')
		if eq < 0 || eq+1 >= len(text) || text[eq+1] != '"' {
			return labels
		}
		key := strings.TrimSpace(strings.TrimPrefix(text[:eq], ","))
		var value strings.Builder
		i := eq + 2
		for ; i < len(text); i++ {
			if text[i] == '\\' && i+1 < len(text) {
				i++
				value.WriteByte(text[i])
				continue
			}
			if text[i] == '"' {
				break
			}
			value.WriteByte(text[i])
		}
		labels[key] = value.String()
		if i+1 >= len(text) {
			break
		}
		text = text[i+1:]
	}
	return labels
}

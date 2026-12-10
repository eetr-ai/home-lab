package tunnel

import (
	"reflect"
	"testing"
)

// cloudflaredSample is real cloudflared 2026.11.0 output, cut to the series the
// panel reads plus the comments around them.
const cloudflaredSample = `# HELP build_info Build and version information
# TYPE build_info gauge
build_info{goversion="go1.27.4",revision="2026-11-12-12:29 UTC",type="",version="2026.11.0"} 1
# HELP cloudflared_tunnel_ha_connections Number of active ha connections
# TYPE cloudflared_tunnel_ha_connections gauge
cloudflared_tunnel_ha_connections 4
# HELP cloudflared_tunnel_request_errors Count of error proxying to origin
# TYPE cloudflared_tunnel_request_errors counter
cloudflared_tunnel_request_errors 0
# TYPE cloudflared_tunnel_server_locations gauge
cloudflared_tunnel_server_locations{connection_id="0",edge_location="sjc01"} 1
cloudflared_tunnel_server_locations{connection_id="1",edge_location="sjc11"} 1
cloudflared_tunnel_server_locations{connection_id="2",edge_location="sjc01"} 1
cloudflared_tunnel_server_locations{connection_id="3",edge_location="sjc10"} 1
# TYPE cloudflared_tunnel_total_requests counter
cloudflared_tunnel_total_requests 4
`

func TestParseMetricsReadsRealOutput(t *testing.T) {
	got := parseMetrics(cloudflaredSample)
	want := metrics{
		connections: 4,
		locations:   []string{"sjc01", "sjc11", "sjc01", "sjc10"},
		requests:    4,
		errors:      0,
		version:     "2026.11.0",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseMetrics() = %+v, want %+v", got, want)
	}
}

func TestParseMetrics(t *testing.T) {
	tests := []struct {
		name string
		text string
		want metrics
	}{
		{
			name: "a location a connection moved away from is not current",
			text: `cloudflared_tunnel_server_locations{connection_id="0",edge_location="lax01"} 0
cloudflared_tunnel_server_locations{connection_id="0",edge_location="sjc01"} 1`,
			want: metrics{locations: []string{"sjc01"}},
		},
		{
			name: "locations come out in connection order, not line order",
			text: `cloudflared_tunnel_server_locations{connection_id="10",edge_location="c"} 1
cloudflared_tunnel_server_locations{connection_id="2",edge_location="b"} 1
cloudflared_tunnel_server_locations{connection_id="1",edge_location="a"} 1`,
			want: metrics{locations: []string{"a", "b", "c"}},
		},
		{
			name: "large counters in exponent form",
			text: "cloudflared_tunnel_total_requests 1.234567e+06\ncloudflared_tunnel_request_errors 3",
			want: metrics{locations: []string{}, requests: 1234567, errors: 3},
		},
		{
			name: "an escaped quote inside a label does not end it",
			text: `build_info{revision="a \"quoted\" note",version="2026.11.0"} 1`,
			want: metrics{locations: []string{}, version: "2026.11.0"},
		},
		{
			name: "a trailing timestamp is ignored",
			text: "cloudflared_tunnel_ha_connections 2 1765324800000",
			want: metrics{locations: []string{}, connections: 2},
		},
		{
			name: "missing series and junk lines read as zero rather than failing",
			text: "not a sample\ncloudflared_tunnel_ha_connections notanumber\n{broken",
			want: metrics{locations: []string{}},
		},
		{
			name: "a location with no connection id is skipped",
			text: `cloudflared_tunnel_server_locations{edge_location="sjc01"} 1`,
			want: metrics{locations: []string{}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseMetrics(tt.text)
			if got.locations == nil {
				t.Fatalf("locations is nil; the response must carry [] rather than null")
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseMetrics() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

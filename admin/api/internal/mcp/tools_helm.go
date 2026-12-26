package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

const (
	defaultJobLogLines = 200
	maxJobLogLines     = 1000
)

type helmListInput struct {
	Namespace string `json:"namespace,omitempty" jsonschema:"only this namespace; omit for all"`
}

type helmDeploymentInput struct {
	Deployment string `json:"deployment" jsonschema:"the deployment's id, from helm_list_deployments"`
}

type helmReleaseInput struct {
	Namespace string `json:"namespace" jsonschema:"the release's namespace"`
	Release   string `json:"release" jsonschema:"the release's name"`
}

type helmChartInput struct {
	ChartRef string `json:"chartRef" jsonschema:"a chart reference, such as oci://registry.example/charts/app"`
}

type helmJobInput struct {
	Job      string `json:"job" jsonschema:"the job's name, as a rollout, rollback or uninstall returned it"`
	LogLines int    `json:"logLines,omitempty" jsonschema:"how much of the end of the log, 200 lines by default"`
}

// helmJobStatus is a job and what it has said.
type helmJobStatus struct {
	Job json.RawMessage `json:"job"`
	Log string          `json:"log"`
	// LogNote says why there is no log, which early on is only that no pod exists.
	LogNote string `json:"logNote,omitempty"`
}

func registerHelmTools(t *toolset) {
	registerHelmDeploymentReads(t)
	registerHelmReleaseReads(t)
	registerHelmDeclarations(t)
	registerHelmRollouts(t)
	registerHelmRemovals(t)
}

func registerHelmDeploymentReads(t *toolset) {
	add(t, tool[helmListInput]{
		name:  "helm_list_deployments",
		title: "List Helm deployments",
		description: "Lists the charts declared in the panel, with the current version and values of each " +
			"and how it compares with the cluster: in-sync, pending, drifted, not-installed or unknown.",
		effect: reads,
		target: func(in helmListInput) string { return in.Namespace },
		run: func(ctx context.Context, in helmListInput) (any, error) {
			req := request{method: http.MethodGet, route: "/api/helm/deployments"}
			if in.Namespace != "" {
				req.query = url.Values{"namespace": {in.Namespace}}
			}
			return t.api.send(ctx, req)
		},
	})
	add(t, tool[helmDeploymentInput]{
		name:  "helm_get_deployment",
		title: "Read a Helm deployment",
		description: "Reads one deployment: its current values, its live release, and its declared versions " +
			"newest first. A version with no rolledOutAt was never applied.",
		effect: reads,
		target: func(in helmDeploymentInput) string { return in.Deployment },
		run: func(ctx context.Context, in helmDeploymentInput) (any, error) {
			return readDeployment(ctx, t.api, in.Deployment)
		},
	})
	add(t, tool[helmJobInput]{
		name:  "helm_get_job",
		title: "Read a Helm job",
		description: "Reports a Helm operation's phase (pending, running, succeeded or failed) and the end " +
			"of its log. Call again every few seconds until it finishes. A job that succeeded is not by " +
			"itself a successful deploy: confirm with helm_get_deployment that the release status is " +
			"deployed and its chart version is the one asked for.",
		effect: reads,
		target: func(in helmJobInput) string { return in.Job },
		run: func(ctx context.Context, in helmJobInput) (any, error) {
			return readJob(ctx, t.api, in)
		},
	})
}

func registerHelmReleaseReads(t *toolset) {
	add(t, tool[noInput]{
		name:  "helm_list_releases",
		title: "List Helm releases",
		description: "Lists what Helm has installed in every enrolled namespace, including releases that " +
			"were never declared in the panel.",
		effect: reads,
		run: func(ctx context.Context, _ noInput) (any, error) {
			return t.api.get(ctx, "/api/helm/releases")
		},
	})
	add(t, tool[helmReleaseInput]{
		name:        "helm_get_release_history",
		title:       "Read a Helm release's history",
		description: "Lists a release's revisions, newest first. A rollback names one of these.",
		effect:      reads,
		target:      func(in helmReleaseInput) string { return named(in.Namespace, in.Release) },
		run: func(ctx context.Context, in helmReleaseInput) (any, error) {
			return t.api.get(ctx, "/api/helm/namespaces/{namespace}/releases/{release}/history",
				in.Namespace, in.Release)
		},
	})
	// No target: a mistyped reference can have a credential in it, and the refusal
	// comes after the audit line would have been written.
	add(t, tool[helmChartInput]{
		name:        "helm_list_chart_versions",
		title:       "List a chart's versions",
		description: "Lists the versions a chart reference offers. Deployments need one exact version.",
		effect:      reads,
		run: func(ctx context.Context, in helmChartInput) (any, error) {
			return t.api.send(ctx, request{
				method: http.MethodGet, route: "/api/helm/chart-versions",
				query: url.Values{"ref": {in.ChartRef}},
			})
		},
	})
}

// fetchDeployment asks for a deployment without the values of its older versions.
//
// Left out by the API and not only afterwards, or a long enough history would be
// refused for its size before there was anything to leave out.
func fetchDeployment(ctx context.Context, api *backend, id string) (json.RawMessage, error) {
	return api.send(ctx, request{
		method: http.MethodGet, route: helmDeploymentRoute, args: []string{id},
		query: url.Values{"currentValuesOnly": {"true"}},
	})
}

// readDeployment reads a deployment without the values of its older versions.
//
// Each version carries a whole document, so a deployment that has been edited for
// a year would answer with a year of them. The current one is kept: it is what an
// edit starts from.
func readDeployment(ctx context.Context, api *backend, id string) (any, error) {
	raw, err := fetchDeployment(ctx, api, id)
	if err != nil {
		return nil, err
	}

	var deployment map[string]any
	if err := json.Unmarshal(raw, &deployment); err != nil {
		return nil, fmt.Errorf("read the deployment: %w", err)
	}
	// The API blanks them, and blank would read as "the chart's own defaults".
	versions, _ := deployment["versions"].([]any)
	for _, entry := range versions {
		if version, ok := entry.(map[string]any); ok {
			delete(version, "valuesYaml")
		}
	}
	return deployment, nil
}

// readJob reads a job's phase and the end of its log.
//
// A log that cannot be read does not fail the call. The phase is the answer, and
// for the first few seconds of a job there is no pod to have logged anything.
func readJob(ctx context.Context, api *backend, in helmJobInput) (any, error) {
	job, err := api.get(ctx, "/api/helm/jobs/{job}", in.Job)
	if err != nil {
		return nil, err
	}

	lines := in.LogLines
	if lines <= 0 {
		lines = defaultJobLogLines
	}
	log, err := api.do(ctx, request{
		method: http.MethodGet, route: "/api/helm/jobs/{job}/logs", args: []string{in.Job},
		query: url.Values{"tail": {strconv.Itoa(min(lines, maxJobLogLines))}},
	})
	status := helmJobStatus{Job: job, Log: string(log)}
	if err != nil {
		status.LogNote = err.Error()
	}
	return status, nil
}

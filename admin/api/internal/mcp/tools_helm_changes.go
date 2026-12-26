package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

const (
	helmDeploymentRoute = "/api/helm/deployments/{id}"
	helmReleaseRoute    = "/api/helm/namespaces/{namespace}/releases/{release}"

	fieldVersion           = "version"
	fieldValuesYAML        = "valuesYaml"
	fieldRollbackOnFailure = "rollbackOnFailure"

	// watchIt ends the description of everything that answers before it is done.
	watchIt = " Returns a job at once; follow it with helm_get_job."
)

type helmDeclareInput struct {
	Namespace    string `json:"namespace" jsonschema:"the namespace to install into; it must be enrolled for Helm"`
	Name         string `json:"name" jsonschema:"the release's name"`
	ChartRef     string `json:"chartRef" jsonschema:"the chart, such as oci://registry.example/charts/app"`
	ChartVersion string `json:"chartVersion" jsonschema:"one exact version, from helm_list_chart_versions"`
	ValuesYAML   string `json:"valuesYaml,omitempty" jsonschema:"the values document; empty for the chart's defaults"`
}

type helmSaveInput struct {
	Deployment   string `json:"deployment" jsonschema:"the deployment's id, from helm_list_deployments"`
	ChartVersion string `json:"chartVersion" jsonschema:"one exact version; repeat the current one to change only values"`
	ValuesYAML   string `json:"valuesYaml" jsonschema:"the whole values document; it replaces the current one"`
}

type helmRolloutInput struct {
	Deployment        string `json:"deployment" jsonschema:"the deployment's id"`
	Version           int    `json:"version,omitempty" jsonschema:"the declared version to apply, the newest by default"`
	RollbackOnFailure bool   `json:"rollbackOnFailure,omitempty" jsonschema:"undo the rollout if it fails"`
}

type helmPatchInput struct {
	Deployment        string         `json:"deployment" jsonschema:"the deployment's id"`
	ChartVersion      string         `json:"chartVersion" jsonschema:"an exact version; repeat the current one to keep it"`
	Values            map[string]any `json:"values,omitempty" jsonschema:"only what changes, nested as in the document"`
	RollbackOnFailure bool           `json:"rollbackOnFailure,omitempty" jsonschema:"undo the rollout if it fails"`
}

type helmRollbackInput struct {
	Namespace string `json:"namespace" jsonschema:"the release's namespace"`
	Release   string `json:"release" jsonschema:"the release's name"`
	Revision  int    `json:"revision" jsonschema:"the revision to return to, from helm_get_release_history"`
}

type helmUninstallInput struct {
	Namespace string `json:"namespace" jsonschema:"the release's namespace"`
	Release   string `json:"release" jsonschema:"the release to uninstall"`
	Confirm   string `json:"confirm" jsonschema:"the release's name again, exactly"`
}

type helmForgetInput struct {
	Deployment string `json:"deployment" jsonschema:"the deployment's id"`
	Confirm    string `json:"confirm" jsonschema:"the deployment's release name, exactly"`
}

func registerHelmDeclarations(t *toolset) {
	add(t, tool[helmDeclareInput]{
		name:  "helm_declare_deployment",
		title: "Declare a Helm deployment",
		description: "Records a chart, version and values for a namespace. Nothing is installed until " +
			"helm_roll_out. Put credentials in a Secret and refer to it, never in the values.",
		effect: adds,
		target: func(in helmDeclareInput) string { return named(in.Namespace, in.Name) },
		run: func(ctx context.Context, in helmDeclareInput) (any, error) {
			if err := t.checkNotOwn(in.Namespace); err != nil {
				return nil, err
			}
			return t.api.send(ctx, request{
				method: http.MethodPost, route: "/api/helm/deployments",
				body: map[string]any{
					"namespace": in.Namespace, fieldName: in.Name, "chartRef": in.ChartRef,
					fieldVersion: in.ChartVersion, fieldValuesYAML: in.ValuesYAML,
				},
			})
		},
	})
	add(t, tool[helmSaveInput]{
		name:  "helm_save_version",
		title: "Save new values for a Helm deployment",
		description: "Records a new version of a deployment, with a chart version and a complete values " +
			"document. Start from the document helm_get_deployment returns. Nothing changes in the " +
			"cluster until helm_roll_out.",
		effect: adds,
		target: func(in helmSaveInput) string { return in.Deployment },
		run: func(ctx context.Context, in helmSaveInput) (any, error) {
			if _, err := t.changeable(ctx, in.Deployment); err != nil {
				return nil, err
			}
			return t.api.send(ctx, request{
				method: http.MethodPost, route: helmDeploymentRoute + "/versions", args: []string{in.Deployment},
				body: map[string]any{fieldVersion: in.ChartVersion, fieldValuesYAML: in.ValuesYAML},
			})
		},
	})
}

func registerHelmRollouts(t *toolset) {
	add(t, tool[helmRolloutInput]{
		name:        "helm_roll_out",
		title:       "Roll out a Helm deployment",
		description: "Installs or upgrades the release to a declared version." + watchIt,
		effect:      destroys,
		target:      func(in helmRolloutInput) string { return in.Deployment },
		run: func(ctx context.Context, in helmRolloutInput) (any, error) {
			if _, err := t.changeable(ctx, in.Deployment); err != nil {
				return nil, err
			}
			return t.api.send(ctx, request{
				method: http.MethodPost, route: helmDeploymentRoute + "/rollout", args: []string{in.Deployment},
				body: map[string]any{fieldVersion: in.Version, fieldRollbackOnFailure: in.RollbackOnFailure},
			})
		},
	})
	add(t, tool[helmPatchInput]{
		name:  "helm_patch_and_roll_out",
		title: "Change some values and roll them out",
		description: "Merges a few values over the newest declared ones, saves the result as a new version " +
			"and rolls it out. A list is replaced whole. For a larger edit, or to look before applying, use " +
			"helm_save_version and helm_roll_out." + watchIt,
		effect: destroys,
		target: func(in helmPatchInput) string { return in.Deployment },
		run: func(ctx context.Context, in helmPatchInput) (any, error) {
			if _, err := t.changeable(ctx, in.Deployment); err != nil {
				return nil, err
			}
			return t.api.send(ctx, request{
				method: http.MethodPut, route: helmDeploymentRoute, args: []string{in.Deployment},
				body: map[string]any{
					fieldVersion: in.ChartVersion, "values": in.Values,
					fieldRollbackOnFailure: in.RollbackOnFailure,
				},
			})
		},
	})
	add(t, tool[helmRollbackInput]{
		name:  "helm_roll_back",
		title: "Roll back a Helm release",
		description: "Returns a release to an earlier revision. The declared version does not change, so the " +
			"deployment may then show as drifted." + watchIt,
		effect: destroys,
		target: func(in helmRollbackInput) string { return named(in.Namespace, in.Release) },
		run: func(ctx context.Context, in helmRollbackInput) (any, error) {
			if err := t.checkNotOwn(in.Namespace); err != nil {
				return nil, err
			}
			return t.api.send(ctx, request{
				method: http.MethodPost, route: helmReleaseRoute + "/rollback",
				args: []string{in.Namespace, in.Release}, body: map[string]any{"revision": in.Revision},
			})
		},
	})
}

func registerHelmRemovals(t *toolset) {
	add(t, tool[helmUninstallInput]{
		name:  "helm_uninstall",
		title: "Uninstall a Helm release",
		description: "Removes a release and what it created from the cluster. The deployment stays declared " +
			"and can be rolled out again." + watchIt,
		effect:  destroys,
		target:  func(in helmUninstallInput) string { return named(in.Namespace, in.Release) },
		confirm: func(in helmUninstallInput) (typed, name string) { return in.Confirm, in.Release },
		run: func(ctx context.Context, in helmUninstallInput) (any, error) {
			if err := t.checkNotOwn(in.Namespace); err != nil {
				return nil, err
			}
			return t.api.send(ctx, request{
				method: http.MethodDelete, route: helmReleaseRoute, args: []string{in.Namespace, in.Release},
			})
		},
	})
	add(t, tool[helmForgetInput]{
		name:  "helm_forget_deployment",
		title: "Forget a Helm deployment",
		description: "Permanently deletes a deployment's record and every version of its values. An " +
			"installed release keeps running; uninstall it first if it should go too.",
		effect: destroys,
		target: func(in helmForgetInput) string { return in.Deployment },
		run: func(ctx context.Context, in helmForgetInput) (any, error) {
			// Checked here and not through confirm, because the id is all the caller
			// has to give and the name has to be read first.
			release, err := t.changeable(ctx, in.Deployment)
			if err != nil {
				return nil, err
			}
			if err := checkConfirmation(in.Confirm, release); err != nil {
				return nil, err
			}
			return t.api.send(ctx, request{
				method: http.MethodDelete, route: helmDeploymentRoute, args: []string{in.Deployment},
			})
		},
	})
}

// changeable returns the release a deployment is for, once it is known not to be
// the panel itself.
//
// A deployment is named by an id that says nothing about where it goes, so this
// has to ask. A deployment never moves, so the answer holds until it is used.
func (t *toolset) changeable(ctx context.Context, id string) (string, error) {
	raw, err := t.api.get(ctx, helmDeploymentRoute, id)
	if err != nil {
		return "", err
	}
	var deployment struct {
		Namespace   string `json:"namespace"`
		ReleaseName string `json:"releaseName"`
	}
	if err := json.Unmarshal(raw, &deployment); err != nil {
		return "", fmt.Errorf("read the deployment: %w", err)
	}
	if deployment.Namespace == "" {
		return "", fmt.Errorf("the deployment %q does not say which namespace it is for", id)
	}
	return deployment.ReleaseName, t.checkNotOwn(deployment.Namespace)
}

// checkNotOwn refuses a Helm change to the namespace the panel runs in.
//
// The panel's own values hold the list of who may use this endpoint, so an agent
// that could change them could admit anyone. A failed upgrade would also take
// away the tool being used to repair it. The panel and a pipeline can still do it.
func (t *toolset) checkNotOwn(namespace string) error {
	if namespace == t.ownNamespace {
		return fmt.Errorf("%s is the namespace this panel runs in, and Helm changes to it are not available "+
			"to agents; make them in the panel", namespace)
	}
	return nil
}

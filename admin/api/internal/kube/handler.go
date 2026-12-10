package kube

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	httpx "github.com/eetr-ai/home-lab/admin/api/internal/http"
	"github.com/eetr-ai/home-lab/admin/api/internal/nsenrol"
)

// Handler exposes the Kubernetes slice over HTTP.
type Handler struct {
	service *Service
}

// NewHandler builds the handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// Register adds the Kubernetes routes to a mux that already requires a verified
// caller.
//
// Almost all of it is GETs. Restart and scale change how many pods a workload
// runs and when they last started, and nothing else. The Secret route is the one
// that brings something into existence; see the note on Service for why it is
// here at all.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/kubernetes/namespaces", h.listNamespaces)
	mux.HandleFunc("GET /api/kubernetes/namespaces/{namespace}", h.readNamespace)
	mux.HandleFunc("POST /api/kubernetes/namespaces",
		h.createNamespace)
	mux.HandleFunc("DELETE /api/kubernetes/namespaces/{namespace}",
		h.deleteNamespace)
	mux.HandleFunc("GET /api/kubernetes/namespaces/{namespace}/workloads", h.listWorkloads)
	mux.HandleFunc("GET /api/kubernetes/namespaces/{namespace}/pods", h.listPods)
	mux.HandleFunc("GET /api/kubernetes/namespaces/{namespace}/jobs", h.listJobs)
	mux.HandleFunc("GET /api/kubernetes/namespaces/{namespace}/events", h.listEvents)
	// The same three across the whole cluster. Their own routes rather than the
	// namespaced ones with the segment left off: an absent path segment is a
	// mistake far more often than it is a request for everything, and a route
	// that answers both cannot tell them apart. There is deliberately no
	// cluster-wide Secrets route — see the note on Service.ListAllWorkloads.
	mux.HandleFunc("GET /api/kubernetes/workloads", h.listAllWorkloads)
	mux.HandleFunc("GET /api/kubernetes/pods", h.listAllPods)
	mux.HandleFunc("GET /api/kubernetes/jobs", h.listAllJobs)
	mux.HandleFunc("GET /api/kubernetes/events", h.listAllEvents)
	mux.HandleFunc("GET /api/kubernetes/nodes", h.listNodes)
	mux.HandleFunc("GET /api/kubernetes/storage", h.readStorage)
	mux.HandleFunc("GET /api/kubernetes/summary", h.readSummary)
	mux.HandleFunc("GET /api/kubernetes/versions", h.readVersions)
	mux.HandleFunc("GET /api/kubernetes/namespaces/{namespace}/pods/{pod}/logs", h.podLogs)
	mux.HandleFunc("GET /api/kubernetes/namespaces/{namespace}/workloads/{kind}/{name}",
		h.readWorkload)
	mux.HandleFunc("POST /api/kubernetes/namespaces/{namespace}/workloads/{kind}/{name}/restart",
		h.restartWorkload)
	mux.HandleFunc("PUT /api/kubernetes/namespaces/{namespace}/workloads/{kind}/{name}/scale",
		h.scaleWorkload)
	mux.HandleFunc("GET /api/kubernetes/namespaces/{namespace}/secrets",
		h.listSecrets)
	mux.HandleFunc("PUT /api/kubernetes/namespaces/{namespace}/secrets/{name}",
		h.putSecret)
	mux.HandleFunc("DELETE /api/kubernetes/namespaces/{namespace}/secrets/{name}",
		h.deleteSecret)
	mux.HandleFunc("PATCH /api/kubernetes/namespaces/{namespace}/secrets/{name}",
		h.editSecret)
	mux.HandleFunc("POST /api/kubernetes/namespaces/{namespace}/helm-enrolment",
		h.enrolNamespace)
	mux.HandleFunc("DELETE /api/kubernetes/namespaces/{namespace}/helm-enrolment",
		h.revokeNamespace)
	mux.HandleFunc("PUT /api/kubernetes/namespaces/{namespace}/redis-access",
		h.grantRedisAccess)
	mux.HandleFunc("DELETE /api/kubernetes/namespaces/{namespace}/redis-access",
		h.revokeRedisAccess)
}

// listNamespaces returns every namespace in the cluster.
//
//	@Summary		List namespaces
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{array}		kube.Namespace
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces [get]
func (h *Handler) listNamespaces(w http.ResponseWriter, r *http.Request) {
	namespaces, err := h.service.ListNamespaces(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, namespaces)
}

// readNamespace returns one namespace and whether the panel may delete it.
//
//	@Summary		Read a namespace
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path		string	true	"Namespace name"
//	@Success		200			{object}	kube.Namespace
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Failure		404			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace} [get]
func (h *Handler) readNamespace(w http.ResponseWriter, r *http.Request) {
	namespace, err := h.service.ReadNamespace(r.Context(), r.PathValue("namespace"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, namespace)
}

// createNamespace creates a namespace.
//
//	@Summary		Create a namespace
//	@Description	The panel applies its own labels over any the request supplies: the
//	@Description	Pod Security enforcement level, who manages it, and the marker that
//	@Description	makes it a candidate for Helm. A request may not set a label under
//	@Description	kubernetes.io or k8s.io, since one of those decides whether a pod may
//	@Description	run privileged.
//	@Tags			kubernetes
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		kube.NamespaceSpec	true	"The namespace to create"
//	@Success		201		{object}	kube.Namespace
//	@Failure		400		{object}	http.ErrorBody
//	@Failure		401		{object}	http.ErrorBody
//	@Failure		403		{object}	http.ErrorBody
//	@Failure		409		{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces [post]
func (h *Handler) createNamespace(w http.ResponseWriter, r *http.Request) {
	var spec NamespaceSpec
	if !httpx.DecodeJSON(w, r, &spec) {
		return
	}

	namespace, err := h.service.CreateNamespace(r.Context(), spec)
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, namespace)
}

// deleteNamespace deletes a namespace and everything in it.
//
//	@Summary		Delete a namespace
//	@Description	Refused for a protected namespace, and for one that still runs
//	@Description	workloads unless force=true. Deletion cascades to everything in the
//	@Description	namespace and is asynchronous: a 204 means the deletion was accepted,
//	@Description	and the namespace stays in the listing as Terminating until it finishes.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path	string	true	"Namespace name"
//	@Param			force		query	boolean	false	"Delete even though it still runs workloads"
//	@Success		204
//	@Failure		400	{object}	http.ErrorBody
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Failure		404	{object}	http.ErrorBody
//	@Failure		409	{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace} [delete]
func (h *Handler) deleteNamespace(w http.ResponseWriter, r *http.Request) {
	// Only an explicit "true" forces. Anything else — absent, empty, "1", a typo —
	// is not the deliberate act this guard exists to require.
	force := r.URL.Query().Get("force") == "true"

	err := h.service.DeleteNamespace(r.Context(), r.PathValue("namespace"), force)
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusNoContent, nil)
}

// listWorkloads returns the controllers running pods in one namespace.
//
//	@Summary		List workloads
//	@Description	Deployments, StatefulSets, and DaemonSets as one list. The question is
//	@Description	what is running, not which kind of controller runs it.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path		string	true	"Namespace"
//	@Success		200			{array}		kube.Workload
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/workloads [get]
func (h *Handler) listWorkloads(w http.ResponseWriter, r *http.Request) {
	workloads, err := h.service.ListWorkloads(r.Context(), r.PathValue("namespace"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, workloads)
}

// listPods returns the pods in one namespace.
//
//	@Summary		List pods
//	@Description	Reports a summary alongside the phase. The phase alone does not say that a
//	@Description	Running pod is serving nothing, or that one is being deleted.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path		string	true	"Namespace"
//	@Success		200			{array}		kube.Pod
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/pods [get]
func (h *Handler) listPods(w http.ResponseWriter, r *http.Request) {
	pods, err := h.service.ListPods(r.Context(), r.PathValue("namespace"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, pods)
}

// listJobs returns the CronJobs and Jobs in one namespace.
//
//	@Summary		List cron jobs and jobs
//	@Description	The schedules and their runs together, runs newest first. A job made by
//	@Description	a schedule names it in `cronJob`.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path		string	true	"Namespace"
//	@Success		200			{object}	kube.JobListing
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/jobs [get]
func (h *Handler) listJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := h.service.ListJobs(r.Context(), r.PathValue("namespace"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, jobs)
}

// listAllJobs returns every CronJob and Job on the cluster.
//
//	@Summary		List cron jobs and jobs in every namespace
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	kube.JobListing
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Router			/api/kubernetes/jobs [get]
func (h *Handler) listAllJobs(w http.ResponseWriter, r *http.Request) {
	jobs, err := h.service.ListAllJobs(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, jobs)
}

// listEvents returns the recent events in one namespace, most recent first.
//
//	@Summary		List events
//	@Description	Most recent first, capped at 100. Events carry the reason a pod is stuck
//	@Description	when the pod itself only reports the symptom.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path		string	true	"Namespace"
//	@Success		200			{array}		kube.Event
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/events [get]
func (h *Handler) listEvents(w http.ResponseWriter, r *http.Request) {
	events, err := h.service.ListEvents(r.Context(), r.PathValue("namespace"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, events)
}

// listAllWorkloads returns the workloads in every namespace.
//
//	@Summary		List workloads across every namespace
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{array}		kube.Workload
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Router			/api/kubernetes/workloads [get]
func (h *Handler) listAllWorkloads(w http.ResponseWriter, r *http.Request) {
	workloads, err := h.service.ListAllWorkloads(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, workloads)
}

// listAllPods returns the pods in every namespace.
//
//	@Summary		List pods across every namespace
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{array}		kube.Pod
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Router			/api/kubernetes/pods [get]
func (h *Handler) listAllPods(w http.ResponseWriter, r *http.Request) {
	pods, err := h.service.ListAllPods(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, pods)
}

// listAllEvents returns the recent events in every namespace, most recent first.
//
//	@Summary		List events across every namespace
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{array}		kube.Event
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Router			/api/kubernetes/events [get]
func (h *Handler) listAllEvents(w http.ResponseWriter, r *http.Request) {
	events, err := h.service.ListAllEvents(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, events)
}

// listNodes returns every machine in the cluster.
//
//	@Summary		List nodes
//	@Description	Capacity, what pods have reserved against it, and — when metrics-server
//	@Description	is installed — what is actually being used. A node whose usage is absent
//	@Description	reports no reading rather than zero.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{array}		kube.Node
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Router			/api/kubernetes/nodes [get]
func (h *Handler) listNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := h.service.ListNodes(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, nodes)
}

// readStorage returns the cluster's persistent storage.
//
//	@Summary		Read storage
//	@Description	Persistent volume claims and the volumes behind them. Both, because a
//	@Description	released volume still holding data appears in neither list alone.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	kube.Storage
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Router			/api/kubernetes/storage [get]
func (h *Handler) readStorage(w http.ResponseWriter, r *http.Request) {
	storage, err := h.service.ReadStorage(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, storage)
}

// readSummary returns the overview dashboard's rollup.
//
//	@Summary		Read cluster summary
//	@Description	Counts and totals across nodes, pods, workloads, and storage, in one call
//	@Description	so the dashboard neither renders nor fails in pieces.
//	@Description
//	@Description	nodes.usage is a sum over the nodes that reported a reading, so it is zero
//	@Description	both for an idle cluster and for one nothing measured. metricsAvailable is
//	@Description	what tells those apart: when it is false, treat nodes.usage as absent
//	@Description	rather than as a measurement of zero.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	kube.Summary
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Router			/api/kubernetes/summary [get]
func (h *Handler) readSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := h.service.ReadSummary(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, summary)
}

// readVersions returns what the cluster runs.
//
//	@Summary		Read cluster versions
//	@Description	The Kubernetes version the API server reports, the kubelet, container
//	@Description	runtime, kernel, and operating system on each node, and the version of
//	@Description	every image the workloads run, including kubeadm's static control-plane
//	@Description	pods. Read from the cluster, so it shows what is deployed rather than
//	@Description	what the repository pins.
//	@Description
//	@Description	components has one entry per distinct image per workload, sorted by
//	@Description	namespace then workload. version is the image tag, a short digest for an
//	@Description	image pinned only by digest, or "latest" when the image has neither.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	kube.Versions
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Router			/api/kubernetes/versions [get]
func (h *Handler) readVersions(w http.ResponseWriter, r *http.Request) {
	versions, err := h.service.ReadVersions(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, versions)
}

// readWorkload returns one workload and everything around it.
//
//	@Summary		Read a workload
//	@Description	The workload with its pods, the services that reach them, the volume
//	@Description	claims they mount, and the events about any of it — in one call, because
//	@Description	the pieces are found by following the workload's own selector and a
//	@Description	client doing that would need to know how Kubernetes labels relate.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path		string	true	"Namespace"
//	@Param			kind		path		string	true	"Deployment, StatefulSet, or DaemonSet"
//	@Param			name		path		string	true	"Workload name"
//	@Success		200			{object}	kube.WorkloadDetail
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Failure		404			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/workloads/{kind}/{name} [get]
func (h *Handler) readWorkload(w http.ResponseWriter, r *http.Request) {
	detail, err := h.service.ReadWorkload(r.Context(),
		r.PathValue("kind"), r.PathValue("namespace"), r.PathValue("name"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, detail)
}

// restartWorkload rolls a workload's pods.
//
//	@Summary		Restart a workload
//	@Description	Stamps the pod template's restartedAt annotation, the same mechanism
//	@Description	`kubectl rollout restart` uses, so the controller replaces its pods under
//	@Description	its own rollout strategy. Nothing is deleted. Deployments and
//	@Description	StatefulSets only.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path	string	true	"Namespace"
//	@Param			kind		path	string	true	"Deployment or StatefulSet"
//	@Param			name		path	string	true	"Workload name"
//	@Success		204
//	@Failure		400	{object}	http.ErrorBody
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Failure		404	{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/workloads/{kind}/{name}/restart [post]
func (h *Handler) restartWorkload(w http.ResponseWriter, r *http.Request) {
	err := h.service.RestartWorkload(r.Context(),
		r.PathValue("kind"), r.PathValue("namespace"), r.PathValue("name"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusNoContent, nil)
}

// scaleWorkload sets a workload's replica count.
//
//	@Summary		Scale a workload
//	@Description	Sets the desired replica count through the scale subresource. Deployments
//	@Description	and StatefulSets only: a DaemonSet's count comes from how many nodes it
//	@Description	matches, so there is nothing to set.
//	@Tags			kubernetes
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path	string				true	"Namespace"
//	@Param			kind		path	string				true	"Deployment or StatefulSet"
//	@Param			name		path	string				true	"Workload name"
//	@Param			request		body	kube.ScaleRequest	true	"Desired replicas"
//	@Success		204
//	@Failure		400	{object}	http.ErrorBody
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Failure		404	{object}	http.ErrorBody
//	@Failure		409	{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/workloads/{kind}/{name}/scale [put]
func (h *Handler) scaleWorkload(w http.ResponseWriter, r *http.Request) {
	var request ScaleRequest
	if !httpx.DecodeJSON(w, r, &request) {
		return
	}
	if request.Replicas == nil {
		// Refused rather than defaulted. Zero is a real replica count, so treating
		// a missing one as zero would let `{}` take a workload down.
		httpx.Error(w, http.StatusBadRequest, "invalid_request",
			"replicas is required; it is the count to scale to")
		return
	}

	err := h.service.ScaleWorkload(r.Context(),
		r.PathValue("kind"), r.PathValue("namespace"), r.PathValue("name"), *request.Replicas)
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusNoContent, nil)
}

// podLogs streams one pod's log.
//
//	@Summary		Stream a pod's log
//	@Description	Plain text, chunked, flushed per line. With follow=true the response stays
//	@Description	open and new lines arrive as they are written; closing the connection ends
//	@Description	it at the API server too. previous=true reads the last terminated
//	@Description	instance, which is where the reason for a CrashLoopBackOff lives.
//	@Tags			kubernetes
//	@Produce		plain
//	@Security		BearerAuth
//	@Param			namespace	path		string	true	"Namespace"
//	@Param			pod			path		string	true	"Pod name"
//	@Param			container	query		string	false	"Container; required when the pod has more than one"
//	@Param			follow		query		boolean	false	"Keep the stream open"
//	@Param			tail		query		integer	false	"Lines of history first (default 200, max 5000)"
//	@Param			previous	query		boolean	false	"Read the last terminated instance"
//	@Success		200			{string}	string	"the log"
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Failure		404			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/pods/{pod}/logs [get]
func (h *Handler) podLogs(w http.ResponseWriter, r *http.Request) {
	if !httpx.ClearWriteDeadline(w, "pod log stream") {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), httpx.MaxStreamDuration)
	defer cancel()

	stream, err := h.service.PodLogs(ctx, r.PathValue("namespace"), r.PathValue("pod"), LogOptions{
		Container: r.URL.Query().Get("container"),
		Follow:    r.URL.Query().Has("follow") && r.URL.Query().Get("follow") != "false",
		Tail:      tailLines(r.URL.Query().Get("tail")),
		Previous:  r.URL.Query().Has("previous") && r.URL.Query().Get("previous") != "false",
	})
	if err != nil {
		// Nothing has been written yet, so this can still be a status code. It is
		// the last point at which that is true.
		respondError(w, err)
		return
	}
	defer func() { _ = stream.Close() }()

	httpx.StreamText(w, r.WithContext(ctx), stream, "pod log stream")
}

// tailLines reads the tail parameter, leaving the service to apply the default.
//
// A malformed value becomes zero rather than an error: the parameter is an
// optimization, and refusing the whole request over it would be a worse answer
// than sending the default amount of history.
func tailLines(raw string) int64 {
	lines, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0
	}
	return lines
}

// respondError maps this slice's errors to status codes.
func respondError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidName):
		httpx.Error(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrUnsupportedKind):
		httpx.Error(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, ErrConflict):
		// Somebody else changed the workload between this request reading it and
		// writing it back. Saying so is more useful than retrying silently, which
		// would let the second operator overwrite the first without either knowing.
		httpx.Error(w, http.StatusConflict, "conflict",
			"the workload changed while this request was in flight — try again")
	// The three refusals that are statements about an object rather than
	// temporary conditions: this namespace is protected, this Secret is Helm's,
	// this namespace is not one the panel manages. 403 rather than 409 for all of
	// them, because there is nothing to retry — what has to change is the
	// namespace policy or the request, and each error already says which.
	//
	// Their messages travel through untouched. The panel shows them where it would
	// otherwise have drawn a button, so a refusal with no reason leaves a blank.
	//
	// nsenrol's protection sentinel is here too, and it is a separate one: the
	// enrolment routes pass Reconcile's error straight through, and without this
	// it walked past every case and came out as a 500 on a route whose OpenAPI
	// documents a 403.
	case errors.Is(err, ErrProtected), errors.Is(err, nsenrol.ErrProtected),
		errors.Is(err, ErrReserved), errors.Is(err, ErrNotManaged):
		httpx.Error(w, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrAlreadyExists), errors.Is(err, ErrNotEmpty):
		httpx.Error(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, ErrNotConfigured):
		// 501, the same answer the Helm routes give when nothing is enrolled: the
		// capability is built and this lab has not switched it on, which is
		// neither the caller's mistake nor a failure.
		httpx.Error(w, http.StatusNotImplemented, "not_configured",
			"this panel is not configured to deploy with Helm")
	case errors.Is(err, ErrForbidden):
		// Almost always the panel's own ClusterRole rather than anything the caller
		// did, so it says so rather than reading as a 500 — and it names the act,
		// because "not permitted to create namespace journal" sends an operator to
		// the chart value that withheld the grant, where "not permitted to read
		// this" sent them looking for a refused read that never happened.
		httpx.Error(w, http.StatusForbidden, "forbidden",
			"the panel's service account is not permitted to "+refusedAct(err))
	default:
		slog.Error("kubernetes request failed", slog.Any("error", err))
		httpx.Error(w, http.StatusInternalServerError, "internal_error", "the request could not be completed")
	}
}

// putSecret writes an Opaque Secret into a namespace.
//
//	@Summary		Write a Secret
//	@Description	Creates an Opaque Secret so a credential the panel just issued can
//	@Description	reach the chart that will use it. Refused for a protected namespace,
//	@Description	and refused with 409 when a Secret of that name is already there
//	@Description	unless overwrite is set — replacing one is how a running release
//	@Description	loses the credential it started with. The values are never readable
//	@Description	back through this API: the response carries the keys and nothing else.
//	@Tags			kubernetes
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path		string			true	"Namespace name"
//	@Param			name		path		string			true	"Secret name"
//	@Param			request		body		kube.SecretSpec	true	"The Secret contents"
//	@Success		201			{object}	kube.SecretRef
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Failure		404			{object}	http.ErrorBody
//	@Failure		409			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/secrets/{name} [put]
func (h *Handler) putSecret(w http.ResponseWriter, r *http.Request) {
	var spec SecretSpec
	if !httpx.DecodeJSON(w, r, &spec) {
		return
	}
	// The name is the path segment, not a body field. One place for it means a
	// request cannot name two different Secrets and leave the reader guessing
	// which one it wrote.
	spec.Name = r.PathValue("name")

	ref, err := h.service.PutSecret(r.Context(), r.PathValue("namespace"), spec)
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, ref)
}

// listSecrets returns the Secrets in a namespace, and none of their contents.
//
//	@Summary		List a namespace's Secrets
//	@Description	Names, types, keys and ages. No value is ever returned by this API,
//	@Description	and there is no endpoint that reveals one — a credential written
//	@Description	through the panel is visible once, in the browser, when it is made.
//	@Description	Each row reports whether the panel will delete or edit it, and why
//	@Description	not: Helm's release storage and ServiceAccount tokens are refused
//	@Description	whatever the namespace policy says.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path		string	true	"Namespace name"
//	@Success		200			{array}		kube.SecretSummary
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Failure		404			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/secrets [get]
func (h *Handler) listSecrets(w http.ResponseWriter, r *http.Request) {
	secrets, err := h.service.ListSecrets(r.Context(), r.PathValue("namespace"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, secrets)
}

// deleteSecret removes a Secret from a namespace.
//
//	@Summary		Delete a Secret
//	@Description	Refused for a protected namespace, for one the panel does not manage,
//	@Description	and for a Secret whose type belongs to something else — Helm's release
//	@Description	storage, which is the only copy of a release's history, and a
//	@Description	ServiceAccount token. Nothing checks whether a workload is using it:
//	@Description	deleting a Secret a running release reads will break it at the next
//	@Description	restart, and that is the operator's call to make.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path	string	true	"Namespace name"
//	@Param			name		path	string	true	"Secret name"
//	@Success		204			"Deleted"
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Failure		404			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/secrets/{name} [delete]
func (h *Handler) deleteSecret(w http.ResponseWriter, r *http.Request) {
	err := h.service.DeleteSecret(r.Context(), r.PathValue("namespace"), r.PathValue("name"))
	if err != nil {
		respondError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// editSecret replaces, adds and removes keys on a Secret that already exists.
//
//	@Summary		Edit a Secret's keys
//	@Description	Names only the keys to change; every other key keeps its value, which
//	@Description	is why this is not a PUT — the caller cannot read a value back, so it
//	@Description	cannot resend a key it is not changing. Each key says what is
//	@Description	happening to it: replace a key the Secret has (rotating a credential),
//	@Description	add one it does not have, or remove one it has. A key in the wrong
//	@Description	list is refused rather than reinterpreted, so a mistyped rotation
//	@Description	cannot quietly add a new key — 400 for replacing or removing a key
//	@Description	that is not there, 409 for adding one that is. An edit is refused only
//	@Description	when the Secret it would leave has no keys at all — removing every key
//	@Description	while adding another in the same edit is accepted; to empty a Secret,
//	@Description	delete it. A key named twice anywhere in the request is refused.
//	@Description	Refused for the same namespaces and Secret types as a delete, for an
//	@Description	immutable Secret, and with 400 when Kubernetes rejects the result (a
//	@Description	TLS Secret without tls.key, say). The response carries the keys the
//	@Description	Secret now has and nothing else. NOTE that this writes the Secret and
//	@Description	restarts nothing. A Secret mounted as an ordinary volume is updated in
//	@Description	running pods after a short delay, removed keys included; one read
//	@Description	through environment variables or a subPath mount keeps its old values
//	@Description	until the pod restarts.
//	@Tags			kubernetes
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path		string			true	"Namespace name"
//	@Param			name		path		string			true	"Secret name"
//	@Param			request		body		kube.SecretEdit	true	"The keys to replace, add and remove"
//	@Success		200			{object}	kube.SecretRef
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Failure		404			{object}	http.ErrorBody
//	@Failure		409			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/secrets/{name} [patch]
func (h *Handler) editSecret(w http.ResponseWriter, r *http.Request) {
	edit, ok := decodeSecretEdit(w, r)
	if !ok {
		return
	}

	ref, err := h.service.EditSecret(r.Context(), r.PathValue("namespace"), r.PathValue("name"), edit)
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, ref)
}

// enrolNamespace creates or repairs the role bindings a Helm target needs.
//
//	@Summary		Enrol a namespace as a Helm target
//	@Description	Creates the role bindings that let the panel read and deploy releases
//	@Description	in this namespace, and replaces any that are there and wrong — a
//	@Description	binding left by an older chart points at a role that no longer exists,
//	@Description	and roleRef is immutable, so nothing else will ever fix it. Idempotent:
//	@Description	setting up and repairing are the same request. Refused for a protected
//	@Description	namespace.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path		string	true	"Namespace name"
//	@Success		200			{object}	kube.Namespace
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Failure		404			{object}	http.ErrorBody
//	@Failure		501			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/helm-enrolment [post]
func (h *Handler) enrolNamespace(w http.ResponseWriter, r *http.Request) {
	namespace, err := h.service.EnrolNamespace(r.Context(), r.PathValue("namespace"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, namespace)
}

// revokeNamespace removes the panel's role bindings from a namespace.
//
//	@Summary		Revoke a namespace's Helm enrolment
//	@Description	Removes the role bindings, after which the panel can neither deploy
//	@Description	into the namespace nor read its releases. The namespace's labels are
//	@Description	left alone: this owns role bindings, and nothing works without them.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path	string	true	"Namespace name"
//	@Success		204
//	@Failure		400	{object}	http.ErrorBody
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		403	{object}	http.ErrorBody
//	@Failure		404	{object}	http.ErrorBody
//	@Failure		501	{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/helm-enrolment [delete]
func (h *Handler) revokeNamespace(w http.ResponseWriter, r *http.Request) {
	if err := h.service.RevokeNamespace(r.Context(), r.PathValue("namespace")); err != nil {
		respondError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// grantRedisAccess labels a namespace so the platform's Redis admits it.
//
//	@Summary		Grant a namespace Redis access
//	@Description	Sets home-lab.example/redis-access=true, the label the platform Redis's
//	@Description	NetworkPolicy admits namespaces by. That label and nothing else is
//	@Description	written. A pod there still needs a Redis user to authenticate as.
//	@Description	Protected namespaces are refused, the panel's own among them.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path		string	true	"Namespace name"
//	@Success		200			{object}	kube.Namespace
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Failure		404			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/redis-access [put]
func (h *Handler) grantRedisAccess(w http.ResponseWriter, r *http.Request) {
	namespace, err := h.service.GrantRedisAccess(r.Context(), r.PathValue("namespace"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, namespace)
}

// revokeRedisAccess removes that label again.
//
//	@Summary		Revoke a namespace's Redis access
//	@Description	Removes home-lab.example/redis-access. Connections already open are not
//	@Description	cut; the namespace's pods are refused the next time they connect.
//	@Description	Protected namespaces are refused, the panel's own among them.
//	@Tags			kubernetes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			namespace	path		string	true	"Namespace name"
//	@Success		200			{object}	kube.Namespace
//	@Failure		400			{object}	http.ErrorBody
//	@Failure		401			{object}	http.ErrorBody
//	@Failure		403			{object}	http.ErrorBody
//	@Failure		404			{object}	http.ErrorBody
//	@Router			/api/kubernetes/namespaces/{namespace}/redis-access [delete]
func (h *Handler) revokeRedisAccess(w http.ResponseWriter, r *http.Request) {
	namespace, err := h.service.RevokeRedisAccess(r.Context(), r.PathValue("namespace"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, namespace)
}

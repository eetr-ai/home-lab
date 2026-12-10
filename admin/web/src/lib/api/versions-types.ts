// Wire types for GET /api/kubernetes/versions. Their own module, like jobs-types.ts,
// so the cluster types stay within the line limit; re-exported from types.ts.

/** What the cluster runs, read off the cluster rather than the repository's pins. */
export interface ClusterVersions {
	/** The API server's version, which is the cluster's version to anything talking to it. */
	kubernetes: string;
	nodes: NodeVersions[];
	/** One entry per distinct image per workload, sorted by namespace then workload. */
	components: ComponentVersion[];
}

/** What one node reports about the software it runs. */
export interface NodeVersions {
	name: string;
	kubelet: string;
	/** As the kubelet reports it, e.g. "containerd://2.2.2". */
	containerRuntime: string;
	kernel: string;
	os: string;
}

/** One image a workload runs, and the version it is at. */
export interface ComponentVersion {
	namespace: string;
	/** The controller, or "StaticPod" for a kubeadm control-plane component. */
	kind: string;
	workload: string;
	/** The image without its registry. */
	name: string;
	/** The tag; a short digest for an image pinned only by digest; "latest" for neither. */
	version: string;
	image: string;
}

/**
 * A database server's own description: GET /api/postgres/server and
 * GET /api/mongo/server. The version is what the server reports, not a pin.
 */
export interface DatabaseServer {
	version: string;
}

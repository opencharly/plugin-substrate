// schema/kindcluster.cue — the `kind: kindcluster` ENTITY body, owned by the plugin that SERVES the kind.
//
// THE KIND BODY LIVES HERE. This plugin's `kind: kindcluster` capability declares the gate def
// (`plugin.go`: `InputDef: "#KindclusterValue"`). opencharly/spec#304 unit 5 moved it here.
//
// THE MODULE'S SINGLE IMPORT LIVES IN `firecracker.cue`, which sorts FIRST in this schema
// directory (opencharly/spec#304 unit 7 moved it there when the firecracker body landed).
// spec/schemaconcat.ConcatSchema concatenates a module's files in sorted order with only the
// package clause stripped, so the one `import` must precede every declaration of the module.
//
// WHAT STAYED IN THE CONTRACT: `schema.#Step`, `schema.#Deploy`, `schema.#DeployValue`, `schema.#EngineName`,
// `schema.#KubernetesDeploy` are cited as `schema.#…`. The `#Kubernetes*` policy sub-defs are this
// module's own now (they arrived with `kubernetes.cue`).

// CUE schema for the `kindcluster` kind. #Kindcluster validates ONE value of the
// `kindcluster:` map — a local Kubernetes-in-Docker cluster provisioned by the
// upstream `kind` tool (kubernetes-sigs/kind), the local-cluster sibling of the
// `kubernetes:` cluster template. CLOSED — every Kindcluster field is modeled, so
// an unknown key is a typo. The shared defs it cites are `schema.#…`; the cluster policy
// (default/admission_policy/storage/ingress/label/annotation) is the SAME #ClusterPolicy the
// `kubernetes:` template embeds (R3 — one policy surface for both). The kind-specific
// topology (engine/node_image/nodes), `box:` and `plan:` belong to the substrate's template
// model; DESIGN's created-cluster node writes `node:` under a cluster driver and carries its
// workloads as inner nodes.
//
// The word is `kindcluster`, NOT `kind`: the bare word collides with this schema's
// own `source: {kind: …}` discriminator and with kind's own `kind: Cluster` config
// field.
//
// Template vs deploy: like every substrate kind, the value is the disjunction
// `#Kindcluster | schema.#DeployValue` (see #KindclusterValue below), routed by SHAPE in
// the loader — a TEMPLATE carries the cluster config (engine/node_image/nodes); a
// DEPLOY carries `from:`/`image:` + the deploy config (`engine:`, `deploy:`). The
// workload the cluster runs reuses schema.#KubernetesDeploy (schema.#Deploy.deploy:) unchanged —
// the same Kustomize tree the `kubernetes:` substrate generates.

#Kindcluster: {
	// May be empty (a cluster-policy-only template runs no workload itself).
	box: string @go(Box)

	// engine selects the container engine kind provisions its node containers with.
	// The authored field is the charly schema.#EngineName vocabulary (podman/docker/
	// containerd); the plugin maps `containerd` to kind's own provider word
	// (KIND_EXPERIMENTAL_PROVIDER=nerdctl) at the edge. Absent → the resolved
	// runtime engine (engine.run).
	engine?: schema.#EngineName @go(Engine)

	// node_image is the digest-pinned kind node image (kindest/node:vX@sha256:…).
	// Empty → the plugin's pinned default (the kind release's default node image).
	// A digest pin is required for reproducibility (kind's own guidance).
	node_image?: string @go(NodeImage)

	// nodes is the cluster topology. Absent → a single control-plane node.
	nodes?: [...#KindclusterNode] @go(Nodes)

	// kubeconfig_context is the kubeconfig context this cluster deploys to. kind
	// writes the context named after the cluster; a deploy may override it.
	kubeconfig_context?: string @go(KubeconfigContext)

	// Cluster policy — the SAME #ClusterPolicy the `kubernetes:` template embeds (R3).
	#ClusterPolicy

	plan?: [...schema.#Step] @go(Plan)
}

// #KindclusterNode — one node in the cluster topology. role discriminates the
// control plane from workers; kind names control-plane nodes `<cluster>-control-plane`
// and workers `<cluster>-worker`, `<cluster>-worker2`, …
#KindclusterNode: {
	role: *"worker" | "control-plane" @go(Role)
	// image overrides the cluster-level node_image for this node.
	image?: string @go(Image)
	// extra_port_mappings maps node ports to host ports (kind extraPortMappings) —
	// the ingress/NodePort reach path. Bind a high host port to avoid needing
	// net.ipv4.ip_unprivileged_port_start lowered for 80/443.
	extra_port_mappings?: [...#KindclusterPortMapping] @go(ExtraPortMappings)
}

#KindclusterPortMapping: {
	container_port: int & >0 & <=65535 @go(ContainerPort,type=int)
	host_port:      int & >0 & <=65535 @go(HostPort,type=int)
	listen_address: *"0.0.0.0" | string   @go(ListenAddress)
	protocol:       *"TCP" | "UDP"        @go(Protocol)
}

// #KindclusterValue — the HOST-SIDE value gate def for the `kindcluster` kind; the same shape
// as its siblings (see kubernetes.cue's note beside #KubernetesValue).
#KindclusterValue: (#Kindcluster | schema.#DeployValue) @go(-)

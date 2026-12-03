// schema/kubernetes.cue — the `kind: kubernetes` ENTITY body, owned by the plugin that SERVES the kind.
//
// THE KIND BODY LIVES HERE, not in the contract module: a `kind` body belongs with the plugin
// that serves the kind. This plugin's `kind: kubernetes` capability declares the gate def
// (`plugin.go`: `InputDef: "#KubernetesValue"`), so the host resolves `#KubernetesValue` from
// that DECLARATION and reads it out of the schema composed from the base and every served
// plugin unit. opencharly/spec#304 unit 5 moved it here.
//
// WHAT LIVES HERE, and why: the cluster policy (#ClusterPolicy, #ClusterStorage,
// #ClusterIngress, #ClusterKubeVirt) and its admission vocabulary are cited ONLY by the two
// cluster bodies, so they are this module's own. What the contract owns — `schema.#NodeDefault`,
// `schema.#Name`, `schema.#Text`, `schema.#Step`, `#DeployValue`, `#EngineName` — is cited as
// `schema.#…`.
//
// THE IMPORT LIVES IN `firecracker.cue`: that file sorts FIRST in this directory, and
// spec/schemaconcat.ConcatSchema concatenates a module's files in sorted order with only the
// package clause stripped, so a CUE `import` must precede every declaration of the module.

// CUE schema for the `kubernetes` kind. #Kubernetes validates ONE value of the
// `kubernetes:` map. CLOSED — an unknown key is a typo. The cluster POLICY is DESIGN.cue's
// #KubernetesFields, field for field: `default:` (the contract's own #NodeDefault, whose
// `placement` its workloads take where they name none), `admission_policy`, `kubeconfig_context`,
// `kubeconfig`, `storage`, `ingress`, `kubevirt`, `label` and `annotation`. The template-side
// `box:` belongs to the substrate's template model; DESIGN's created-cluster node has no such
// field and carries its workloads as inner nodes.

#Kubernetes: {
	// May be empty (a cluster-policy-only template runs no workload itself).
	box: string

	kubeconfig_context?: string @go(KubeconfigContext)
	// kubeconfig — the kubeconfig FILE this cluster is reached through. An
	// externally-managed cluster (OVH / GKE / EKS / on-prem) is usually addressed
	// by a per-cluster file rather than by the ambient `$KUBECONFIG` /
	// `~/.kube/config`; without this field the only handle a deploy has is a
	// context NAME, which cannot be resolved against a file charly was never
	// told about. Empty keeps the ambient file that plain `kubectl` reads — what
	// a charly-created k3s/kind cluster relies on.
	kubeconfig?: string @go(Kubeconfig)
	#ClusterPolicy
	// kubevirt — the KubeVirt platform this cluster offers a guest (DESIGN.cue #ClusterKubeVirt).
	kubevirt?: #ClusterKubeVirt @go(KubeVirt)
}

// #ClusterPolicy — the policy fields BOTH cluster kinds write (kubernetes, kindcluster): one
// definition, embedded by each, so the two cannot drift. Each field is DESIGN.cue's
// #KubernetesFields field of the same name.
#ClusterPolicy: {
	// The cluster's own policy, and the defaults it supplies to its workloads (D-DEF-2):
	// `placement` carries the namespace, image pull policy and secrets, priority, tolerations,
	// node selector, the storage provisioner a claim uses and a KubeVirt guest's instancetype
	// and preference, each applying where the workload names none.
	default?: schema.#NodeDefault
	// the policy names the cluster enforces on admission
	admission_policy?: [...or(_kubernetesAdmissionPolicyWord)] @go(AdmissionPolicy)
	// the default storage the cluster provisions from
	storage?: #ClusterStorage
	// the reach path a workload's service takes
	ingress?: #ClusterIngress
	// a label the cluster adds to every object it applies
	label?: {[schema.#Name]: schema.#Text}
	// an annotation the cluster adds to every object it applies
	annotation?: {[schema.#Name]: schema.#Text}
}

// the storage provisioner a claim gets when it names none
#ClusterStorage: {name?: schema.#Name}

// the ingress provisioner, and the cert issuer that signs for it. A cluster generates an Ingress
// for a workload's exposed host exactly when it names its ingress provisioner.
#ClusterIngress: {name?: schema.#Name, issuer?: schema.#Name}

// the platform a KubeVirt guest -- a `vm` written inside a `kubernetes` body -- resolves its
// cluster side from
#ClusterKubeVirt: {
	enabled?:         bool         // whether KubeVirt is available here; the operator does the install
	cdi?:             bool         // whether CDI is installed -- a data-volume boot needs it
	cdi_namespace?:   schema.#Name @go(CDINamespace)
	emulation?:       bool         // run software emulation on a node without /dev/kvm
	volume_snapshot?: schema.#Name @go(VolumeSnapshot) // the policy a VirtualMachineSnapshot resolves through
	virtctl?:         schema.#Text // the virtctl release the operator installs
}

// --- vocabulary tables (S3) --------------------------------------------------
// Every closed set of words is a table keyed by word, `<x>Word` is derived from it,
// and the enum an author meets is `or(<x>Word)` — so the table and the enum cannot
// disagree and a new word is ONE row here. `@vocab` names the owner (§3.1): these
// sets are compiled into THIS plugin's module since opencharly/spec#304 unit 5 moved them
// with the body, so the owner is `plugin-substrate`.

// #ClusterPolicy.admission_policy — the Pod Security levels a cluster can enforce.
_kubernetesAdmissionPolicy: {restricted: {}, baseline: {}, privileged: {}} @vocab(plugin-substrate)
_kubernetesAdmissionPolicyWord: [for w, _ in _kubernetesAdmissionPolicy {w}]

// #KubernetesValue — the HOST-SIDE value gate def for the `kubernetes` kind (the
// #Candy / #<Kind>Value analogue). @go(-): the plugin keeps no typed Go body for it — the
// OpResolve arm decodes the authored template straight into the contract's
// #ResolvedKubernetes envelope. Its NAME is the contract the `kind` capability declares.
#KubernetesValue: (#Kubernetes | schema.#DeployValue) @go(-)

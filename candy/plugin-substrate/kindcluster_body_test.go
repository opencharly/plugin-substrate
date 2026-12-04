package substratekind

// kindcluster_body_test.go — the kindcluster BODY's own validation tests.
//
// The #Kindcluster / #KindclusterValue defs live in this plugin's CUE module, so the harness
// composes exactly what the host's gate composes — the spec base and this plugin's served
// unit — and asserts against that value.

import (
	"context"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	pb "github.com/opencharly/spec/proto"
	sdkschema "github.com/opencharly/spec/schema"
	"github.com/opencharly/spec/schemacompose"
)

// composedBodySchema returns base & served-unit — the value the host's kind-value gate reads
// a plugin-owned body def out of.
func composedBodySchema(t *testing.T) cue.Value {
	t.Helper()
	caps, err := NewMeta().Describe(context.Background(), &pb.Empty{})
	if err != nil {
		t.Fatalf("Describe: %v", err)
	}
	ctx := cuecontext.New()
	unit, err := schemacompose.ServedText(ctx, caps.GetSchemaCue())
	if err != nil {
		t.Fatalf("served schema does not compose: %v", err)
	}
	base, err := schemacompose.ServedSchema(ctx, sdkschema.FS, ".")
	if err != nil {
		t.Fatalf("spec base schema: %v", err)
	}
	merged := base.Unify(unit)
	if merged.Err() != nil {
		t.Fatalf("base & plugin does not unify: %v", merged.Err())
	}
	return merged
}

// bodyUnifies unifies the named definition of the composed unit with the given literal
// (nil = accepted).
func bodyUnifies(t *testing.T, def, literal string) error {
	t.Helper()
	v := composedBodySchema(t)
	d := v.LookupPath(cue.ParsePath(def))
	if !d.Exists() {
		t.Fatalf("%s is not in the composed unit", def)
	}
	return d.Unify(v.Context().CompileString(literal)).Validate(cue.Concrete(false))
}

// A cluster-policy-only template (box empty) with every kind-specific knob set is accepted —
// the shape a `kindcluster:` TEMPLATE node authors.
func TestKindclusterAcceptsPolicyTemplate(t *testing.T) {
	literal := `{
		box: ""
		engine: "podman"
		node_image: "kindest/node:v1.37.0@sha256:a1ed56cfb0e7b93589bdf97c8cd566405a265939e3620fc4f5de89adff580ae5"
		nodes: [
			{role: "control-plane", extra_port_mappings: [{container_port: 30080, host_port: 30080}]},
			{role: "worker"},
		]
		kubeconfig_context: "kind-kind"
		default: placement: namespace: "apps"
		admission_policy: ["restricted"]
	}`
	if err := bodyUnifies(t, "#Kindcluster", literal); err != nil {
		t.Fatalf("valid kindcluster template rejected: %v", err)
	}
}

// #KindclusterValue accepts the DEPLOY shape too (a `from:` cross-ref), routed by shape in
// the loader.
func TestKindclusterValueAcceptsDeployShape(t *testing.T) {
	if err := bodyUnifies(t, "#KindclusterValue", `{from: "kindcluster-base", engine: "docker"}`); err != nil {
		t.Fatalf("kindcluster deploy shape rejected: %v", err)
	}
}

// An unknown key is rejected (the def is CLOSED).
func TestKindclusterRejectsUnknownKey(t *testing.T) {
	if err := bodyUnifies(t, "#Kindcluster", `{box: "", bogus_key: true}`); err == nil {
		t.Fatal("kindcluster with an unknown key must be rejected")
	}
}

// The engine vocabulary is closed and does not contain `nerdctl`: charly's word is
// containerd, which the plugin maps to kind's own nerdctl provider at the edge.
func TestKindclusterEngineVocabulary(t *testing.T) {
	if err := bodyUnifies(t, "#Kindcluster", `{box: "", engine: "nerdctl"}`); err == nil {
		t.Fatal("kindcluster accepts engine: nerdctl, a word outside the engine vocabulary")
	}
	if err := bodyUnifies(t, "#Kindcluster", `{box: "", engine: "containerd"}`); err != nil {
		t.Fatalf("kindcluster rejects engine: containerd: %v", err)
	}
}

// The cluster policy is the SAME #ClusterPolicy the kubernetes body embeds, so a
// kubernetes-style policy block is accepted verbatim.
func TestKindclusterAcceptsKubernetesPolicyBlocks(t *testing.T) {
	literal := `{
		box: ""
		storage: {name: "standard"}
		ingress: {name: "nginx"}
		default: placement: {pull_policy: "IfNotPresent", node_selector: {disk: "ssd"}}
		label: {"managed-by": "opencharly"}
	}`
	if err := bodyUnifies(t, "#Kindcluster", literal); err != nil {
		t.Fatalf("kindcluster with kubernetes policy blocks rejected: %v", err)
	}
}

// TestKindclusterRejectsKubernetesOnlyFields: #Kindcluster embeds #ClusterPolicy and writes
// `kubeconfig_context`, but carries neither `kubeconfig` nor `kubevirt` — those are fields of
// the `kubernetes:` body alone — so the closed def rejects both.
func TestKindclusterRejectsKubernetesOnlyFields(t *testing.T) {
	for key, literal := range map[string]string{
		"kubeconfig": `{box: "", kubeconfig: "/tmp/kind.kubeconfig"}`,
		"kubevirt":   `{box: "", kubevirt: {enabled: true}}`,
	} {
		if err := bodyUnifies(t, "#Kindcluster", literal); err == nil {
			t.Errorf("#Kindcluster ACCEPTED %s, a field of the kubernetes body alone", key)
		}
		if err := bodyUnifies(t, "#Kubernetes", literal); err != nil {
			t.Errorf("#Kubernetes rejected %s, one of its own fields: %v", key, err)
		}
	}
}

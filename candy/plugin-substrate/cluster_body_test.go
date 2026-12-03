package substratekind

import (
	"testing"

	"cuelang.org/go/cue"
)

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

// TestKubernetesAcceptsClusterFields: the kubernetes body takes DESIGN.cue's #KubernetesFields
// policy — the cluster's `default:` (the contract's #NodeDefault, its workloads' placement),
// admission_policy as a list, storage/ingress by provisioner name, the KubeVirt platform, and
// the labels and annotations it applies (the DESIGN.md deploy-kubernetes example's policy).
func TestKubernetesAcceptsClusterFields(t *testing.T) {
	literal := `{
		box: ""
		kubeconfig_context: "kind-demo"
		kubeconfig: "/tmp/demo.kubeconfig"
		admission_policy: ["restricted"]
		storage: {name: "local-path"}
		ingress: {name: "traefik", issuer: "letsencrypt"}
		kubevirt: {enabled: true, cdi: true, cdi_namespace: "cdi", emulation: false, volume_snapshot: "csi-snap", virtctl: "v1.4.0"}
		default: placement: {
			namespace: "demo", pull_policy: "IfNotPresent", pull_secret: ["lab-registry"], priority: "batch"
			node_selector: {os: "linux"}, toleration: [{key: "dedicated", operator: "Equal", value: "lab", effect: "NoSchedule"}]
			storage: "fast-ssd", instancetype: "lab-medium", preference: "lab-pref"
		}
		label: {team: "lab"}
		annotation: {owner: "charly"}
	}`
	if err := bodyUnifies(t, "#Kubernetes", literal); err != nil {
		t.Fatalf("a #KubernetesFields-shaped body was rejected: %v", err)
	}
}

// TestClusterBodiesRejectNonDesignKeys: every key outside #KubernetesFields is rejected by BOTH
// cluster bodies (each is closed), so an authored template carrying one fails at load
// with the field named — the `<word>_default` / `default_<word>` / `defaults` spellings (D-DEF-1),
// the storage tiers, the ingress switch and the old KubeVirt knob names, and a scalar
// admission_policy.
func TestClusterBodiesRejectNonDesignKeys(t *testing.T) {
	nonDesign := map[string]string{
		"default_namespace":         `default_namespace: "apps"`,
		"image_default":             `image_default: {pull_policy: "IfNotPresent"}`,
		"pod_default":               `pod_default: {priority_class: "batch"}`,
		"defaults":                  `defaults: {labels: {team: "lab"}}`,
		"storage.class_default":     `storage: {class_default: "standard"}`,
		"storage.class_fast":        `storage: {class_fast: "ssd"}`,
		"storage.class_cheap":       `storage: {class_cheap: "hdd"}`,
		"storage.class_encrypted":   `storage: {class_encrypted: "enc"}`,
		"storage.access_mode":       `storage: {access_mode_default: "ReadWriteOnce"}`,
		"ingress.enabled":           `ingress: {enabled: true}`,
		"ingress.class":             `ingress: {class: "nginx"}`,
		"ingress.cert_issuer":       `ingress: {cert_issuer: "letsencrypt"}`,
		"ingress.path_type":         `ingress: {path_type_default: "Prefix"}`,
		"admission_policy (scalar)": `admission_policy: "restricted"`,
	}
	kubevirtOnly := map[string]string{
		"kubevirt.cdi_enabled":           `kubevirt: {cdi_enabled: true}`,
		"kubevirt.use_emulation":         `kubevirt: {use_emulation: true}`,
		"kubevirt.snapshot_class":        `kubevirt: {snapshot_class: "csi-snap"}`,
		"kubevirt.virtctl_version":       `kubevirt: {virtctl_version: "v1.4.0"}`,
		"kubevirt.feature_gates":         `kubevirt: {feature_gates: ["Snapshot"]}`,
		"kubevirt.default_storage_class": `kubevirt: {default_storage_class: "standard"}`,
		"kubevirt.default_instancetype":  `kubevirt: {default_instancetype: "u1.small"}`,
		"kubevirt.default_preference":    `kubevirt: {default_preference: "fedora"}`,
	}
	for _, def := range []string{"#Kubernetes", "#Kindcluster"} {
		for name, field := range nonDesign {
			if err := bodyUnifies(t, def, `{box: "", `+field+`}`); err == nil {
				t.Errorf("%s accepts %s, which is no field of the body", def, name)
			}
		}
	}
	for name, field := range kubevirtOnly {
		if err := bodyUnifies(t, "#Kubernetes", `{box: "", `+field+`}`); err == nil {
			t.Errorf("#Kubernetes accepts %s, which is no field of the body", name)
		}
	}
}

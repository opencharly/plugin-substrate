package substratekind

// traits_host_test.go — the D-NEST-7 host row is DECLARED on each substrate kind's trait row
// (spec#602's #DeployTraits.host), exactly as DESIGN.cue's rows say: an engine kind adds device
// fuse+tun and isolation userns; a hypervisor kind adds device kvm+vhost_net; local adds none.
// A consumer reads the stamped descent's trait, never a substrate word (D-LAW-8, D-GEN-5).

import (
	"testing"
)

func TestSubstrateTraitsCarryTheNestedHostRow(t *testing.T) {
	for _, kind := range []string{"pod", "kubernetes", "kindcluster"} {
		row := substrateTraits[kind]
		if row == nil || row.Host == nil {
			t.Fatalf("%s: no host row declared: %+v", kind, row)
		}
		for _, device := range []string{"fuse", "tun"} {
			if _, ok := row.Host.Device[device]; !ok {
				t.Errorf("%s: host row lacks device %q: %+v", kind, device, row.Host.Device)
			}
		}
		if _, ok := row.Host.Isolation["userns"]; !ok {
			t.Errorf("%s: host row lacks isolation userns: %+v", kind, row.Host.Isolation)
		}
		if _, ok := row.Host.Device["kvm"]; ok {
			t.Errorf("%s: an ENGINE kind declares a hypervisor device: %+v", kind, row.Host.Device)
		}
	}
	for _, kind := range []string{"vm", "kubevirt", "firecracker"} {
		row := substrateTraits[kind]
		if row == nil || row.Host == nil {
			t.Fatalf("%s: no host row declared: %+v", kind, row)
		}
		for _, device := range []string{"kvm", "vhost_net"} {
			if _, ok := row.Host.Device[device]; !ok {
				t.Errorf("%s: host row lacks device %q: %+v", kind, device, row.Host.Device)
			}
		}
		if _, ok := row.Host.Device["fuse"]; ok {
			t.Errorf("%s: a HYPERVISOR kind declares an engine device: %+v", kind, row.Host.Device)
		}
	}
	if row := substrateTraits["local"]; row != nil && row.Host != nil {
		t.Errorf("local declares a host row, want none: %+v", row.Host)
	}

}

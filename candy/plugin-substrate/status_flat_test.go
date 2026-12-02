package substratekind

// status_flat_test.go — ported from charly/status_test.go + charly/status_collector_test.go (K6):
// the whole status_collector.go move brought its test coverage with it.

import (
	"reflect"
	"testing"

	"github.com/opencharly/sdk/deploykit"
	"github.com/opencharly/spec/spec"
)

// --- formatTunnelSummary ---

func TestFormatTunnelSummary(t *testing.T) {
	tests := []struct {
		name string
		in   *spec.TunnelYAML
		want string
	}{
		{"nil", nil, ""},
		{"tailscale all", &spec.TunnelYAML{Provider: "tailscale", Private: spec.PortScope{All: true}}, "tailscale (all ports)"},
		{"cloudflare all", &spec.TunnelYAML{Provider: "cloudflare", Public: spec.PortScope{All: true}}, "cloudflare (all ports)"},
		{"provider only", &spec.TunnelYAML{Provider: "tailscale"}, "tailscale"},
		{"explicit ports", &spec.TunnelYAML{Provider: "tailscale", Private: spec.PortScope{Ports: []int{8080, 9000}}}, "tailscale (ports 8080,9000)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatTunnelSummary(tt.in); got != tt.want {
				t.Errorf("formatTunnelSummary() = %q, want %q", got, tt.want)
			}
		})
	}
}

// --- flatCollector.lookupDeploy ---

func TestFlatCollector_LookupDeploy_KeyShapes(t *testing.T) {
	c := &flatCollector{
		deploy: &deploykit.DeployConfig{
			Deploy: map[string]spec.DeployNode{
				"selkies-desktop":      {Publication: map[string]spec.PublicationRecord{"web": {Address: "127.0.0.1", Port: 3000, Mode: "pinned"}}},
				"selkies-desktop/work": {Publication: map[string]spec.PublicationRecord{"web": {Address: "127.0.0.1", Port: 3001, Mode: "pinned"}}, Tunnel: &spec.TunnelYAML{Provider: "tailscale", Private: spec.PortScope{All: true}}},
				"weird-joined-name":    {Publication: map[string]spec.PublicationRecord{"web": {Address: "127.0.0.1", Port: 7777, Mode: "pinned"}}},
			},
		},
	}
	// Base image, no instance — direct hit.
	dn, ok := c.lookupDeploy("selkies-desktop", "", "charly-selkies-desktop")
	if !ok || len(dn.Publication) == 0 {
		t.Errorf("base lookup failed: ok=%v publication=%v", ok, dn.Publication)
	}
	// Image + instance — deployKey form.
	dn, ok = c.lookupDeploy("selkies-desktop", "work", "charly-selkies-desktop-work")
	if !ok || dn.Tunnel == nil || dn.Tunnel.Provider != "tailscale" {
		t.Errorf("instance lookup failed: ok=%v tunnel=%+v", ok, dn.Tunnel)
	}
	// Joined-name fallback.
	dn, ok = c.lookupDeploy("", "", "charly-weird-joined-name")
	if !ok || len(dn.Publication) == 0 {
		t.Errorf("joined-name lookup failed: ok=%v", ok)
	}
}

// --- flatCollector.enrichVmRow ---

// vmDescent is the loader-STAMPED host-libvirt vm descent — the substrate plugin's declared
// #DeployTraits (ssh venue + exclusive host-resource lease) projected by spec.DescentFromTraits.
// Every node a LoadUnified'd project or a per-host overlay read produces carries this shape
// (loaderkit.StampDeployDescents), so it is the realistic fixture for a persisted vm deploy node —
// and deploykit.FindVmDeployNode now identifies a vm by this stamped trait, never by the
// (unpersisted) `target:` word. Mirrors deploykit's own deploy_state_test.go vmDescent helper.
func vmDescent() *spec.DescentDescriptor {
	return spec.DescentFromTraits(&spec.DeployTraits{Venue: "ssh", MachineVenue: true, ExclusiveVenue: true})
}

// TestEnrichVmRow covers the deploy-tree enrichment (SSH-port/network from a matching vm
// entry's vm_state).
func TestEnrichVmRow(t *testing.T) {
	cases := []struct {
		name      string
		row       spec.DeploymentStatus
		deploy    *deploykit.DeployConfig
		wantNet   string
		wantPorts []spec.PortMapping
	}{
		{
			name: "no deploy entry — row unchanged",
			row:  spec.DeploymentStatus{Kind: spec.SubstrateVM, Image: "cachyos-gpu"},
		},
		{
			name: "enriched from a descent-stamped vm deploy vm_state",
			row:  spec.DeploymentStatus{Kind: spec.SubstrateVM, Image: "cachyos-gpu"},
			deploy: &deploykit.DeployConfig{
				Deploy: map[string]spec.DeployNode{
					"cachyos-gpu": {
						Descent:     vmDescent(),
						From:        "cachyos-gpu",
						VmState:     &spec.VmDeployState{SSHUser: "cachy", Backend: "libvirt"},
						Publication: map[string]spec.PublicationRecord{"ssh": {Address: "127.0.0.1", Port: 12228, Mode: "derived"}},
					},
				},
			},
			wantPorts: []spec.PortMapping{{HostIP: "127.0.0.1", HostPort: 12228, CtrPort: 22, Proto: "tcp"}},
		},
		{
			name: "bed whose deploy key differs from vm entity is matched",
			row:  spec.DeploymentStatus{Kind: spec.SubstrateVM, Image: "k3s-vm"},
			deploy: &deploykit.DeployConfig{
				Deploy: map[string]spec.DeployNode{
					// deploy KEY (check-k3s-vm) != vm entity (k3s-vm).
					"check-k3s-vm": {
						Descent:     vmDescent(),
						From:        "k3s-vm",
						VmState:     &spec.VmDeployState{SSHUser: "arch"},
						Publication: map[string]spec.PublicationRecord{"ssh": {Address: "127.0.0.1", Port: 2225, Mode: "derived"}},
					},
				},
			},
			wantPorts: []spec.PortMapping{{HostIP: "127.0.0.1", HostPort: 2225, CtrPort: 22, Proto: "tcp"}},
		},
		{
			name: "network filled from deploy entry with no vm_state",
			row:  spec.DeploymentStatus{Kind: spec.SubstrateVM, Image: "arch"},
			deploy: &deploykit.DeployConfig{
				Deploy: map[string]spec.DeployNode{
					"arch": {Descent: vmDescent(), From: "arch", Network: "bridge0"},
				},
			},
			wantNet: "bridge0",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &flatCollector{}
			row := tc.row
			c.enrichVmRow(&row, flatCollectOpts{Deploy: tc.deploy})
			if row.Network != tc.wantNet {
				t.Errorf("Network = %q, want %q", row.Network, tc.wantNet)
			}
			if len(row.Ports) != len(tc.wantPorts) {
				t.Fatalf("Ports = %+v, want %+v", row.Ports, tc.wantPorts)
			}
			for i := range tc.wantPorts {
				if row.Ports[i] != tc.wantPorts[i] {
					t.Errorf("Ports[%d] = %+v, want %+v", i, row.Ports[i], tc.wantPorts[i])
				}
			}
		})
	}
}

// publicationRows renders the realized publications (D-PUB-3): endpoints sharing a guest port share
// one row (D-VAL-13), the protocol is the endpoint's transport (tcp by default), an endpoint the
// deployment does not publish has no row, and rows sort by host port.
func TestPublicationRows(t *testing.T) {
	eps := map[string]spec.Endpoint{
		"ui": {Port: 8080}, "api": {Port: 8080}, "rtp": {Port: 47998, Transport: "udp"}, "metrics": {Port: 9100},
	}
	recs := map[string]spec.PublicationRecord{
		"ui":  {Address: "127.0.0.1", Port: 41235, Mode: "derived"},
		"api": {Address: "127.0.0.1", Port: 41235, Mode: "derived"},
		"rtp": {Address: "0.0.0.0", Port: 40001, Mode: "pinned"},
	}
	got := publicationRows(eps, recs)
	want := []spec.PortMapping{
		{HostIP: "0.0.0.0", HostPort: 40001, CtrPort: 47998, Proto: "udp"},
		{HostIP: "127.0.0.1", HostPort: 41235, CtrPort: 8080, Proto: "tcp"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("publicationRows = %+v, want %+v", got, want)
	}
}

// TestEndpointPortRows pins the status fallback for a row with no live binding and no recorded
// publication: one GUEST-port row per provided endpoint (udp kept, HostPort 0 because nothing is
// published), sorted by guest port. An endpoint without a port is skipped.
func TestEndpointPortRows(t *testing.T) {
	rows := endpointPortRows(map[string]spec.Endpoint{
		"web":  {Port: 8080, Protocol: "http"},
		"dns":  {Port: 53, Transport: "udp"},
		"none": {},
	})
	want := []spec.PortMapping{{CtrPort: 53, Proto: "udp"}, {CtrPort: 8080, Proto: "tcp"}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("endpointPortRows = %+v, want %+v (guest ports only: nothing is published)", rows, want)
	}
	if rows := endpointPortRows(nil); rows != nil {
		t.Fatalf("no endpoints: endpointPortRows = %+v, want nil", rows)
	}
}

// TestVmSshRows pins the vm / kubevirt ssh row: the recorded `ssh` publication on guest 22; no
// row without one, and a publication of another endpoint is not an ssh row.
func TestVmSshRows(t *testing.T) {
	rows := vmSshRows(map[string]spec.PublicationRecord{
		"ssh": {Address: "127.0.0.1", Port: 46835, Mode: "derived"},
		"web": {Address: "127.0.0.1", Port: 41080, Mode: "derived"},
	})
	if len(rows) != 1 || rows[0].HostPort != 46835 || rows[0].CtrPort != 22 || rows[0].HostIP != "127.0.0.1" || rows[0].Proto != "tcp" {
		t.Fatalf("vmSshRows = %+v, want one 127.0.0.1:46835 -> 22/tcp row", rows)
	}
	if rows := vmSshRows(nil); len(rows) != 0 {
		t.Fatalf("no publication: vmSshRows = %+v, want none", rows)
	}
}

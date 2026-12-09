package substratekind

// traits_host_wire_test.go — the WIRE half of each substrate's DECLARED host row: the plugin's
// own serve path (NewMeta().Describe → the sdk capability projection) must carry the D-NEST-7
// host row, so the host's trait snapshot receives it. The control drives the same Describe the
// host calls; it fails on a release whose projection drops the row.

import (
	"context"
	"encoding/json"
	"testing"

	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

func TestDescribeCarriesTheDeployTraitsHostRow(t *testing.T) {
	caps, err := NewMeta().Describe(context.Background(), &pb.Empty{})
	if err != nil {
		t.Fatalf("Describe: %v", err)
	}

	seen := map[string]bool{}
	for _, c := range caps.GetProvided() {
		if c.GetClass() != "kind" {
			continue
		}
		switch c.GetWord() {
		case "vm", "kubevirt", "firecracker":
			seen[c.GetWord()] = true
			dt := c.GetDeployTraits()
			if dt == nil || len(dt.GetHostJson()) == 0 {
				t.Fatalf("kind:%s serves no host row on the wire: deploy_traits.host_json is empty", c.GetWord())
			}
			var row spec.Need
			if err := json.Unmarshal(dt.GetHostJson(), &row); err != nil {
				t.Fatalf("kind:%s host row does not decode: %v", c.GetWord(), err)
			}
			if _, ok := row.Device["kvm"]; !ok {
				t.Fatalf("kind:%s host row lacks kvm: %+v", c.GetWord(), row.Device)
			}
		case "pod", "kubernetes", "kindcluster":
			seen[c.GetWord()] = true
			dt := c.GetDeployTraits()
			if dt == nil || len(dt.GetHostJson()) == 0 {
				t.Fatalf("kind:%s serves no host row on the wire: deploy_traits.host_json is empty", c.GetWord())
			}
			var row spec.Need
			if err := json.Unmarshal(dt.GetHostJson(), &row); err != nil {
				t.Fatalf("kind:%s host row does not decode: %v", c.GetWord(), err)
			}
			if _, ok := row.Device["fuse"]; !ok {
				t.Fatalf("kind:%s host row lacks fuse: %+v", c.GetWord(), row.Device)
			}
		case "local":
			seen[c.GetWord()] = true
			if dt := c.GetDeployTraits(); dt == nil || len(dt.GetHostJson()) != 0 {
				t.Fatalf("kind:local carries a host row it does not declare: %+v", dt)
			}
		}
	}
	for _, want := range []string{"vm", "kubevirt", "firecracker", "pod", "kubernetes", "kindcluster", "local"} {
		if !seen[want] {
			t.Errorf("Describe served no class:kind capability for %q", want)
		}
	}
}

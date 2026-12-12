package substratekind

import (
	"context"
	"testing"

	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
)

// TestVolumeKind: the provider serves `kind: volume` with its gate def and no deploy traits (it is
// not a deployment), ships that def, and OpLoad returns the node's body unchanged.
func TestVolumeKind(t *testing.T) {
	meta, err := NewMeta().Describe(context.Background(), &pb.Empty{})
	if err != nil {
		t.Fatalf("Describe: %v", err)
	}
	var served bool
	for _, c := range meta.GetProvided() {
		if c.GetClass() != "kind" || c.GetWord() != "volume" {
			continue
		}
		served = true
		if c.GetInputDef() != "#VolumeValue" {
			t.Errorf("input def = %q, want #VolumeValue", c.GetInputDef())
		}
		if c.GetDeployTraits() != nil {
			t.Error("a volume is not a deployment: it must declare no deploy traits")
		}
	}
	if !served {
		t.Fatal("kind:volume is not served")
	}

	body := []byte(`{"type":"bind","host":"/data/models"}`)
	reply, err := provider{}.Invoke(context.Background(), &pb.InvokeRequest{Op: sdk.OpLoad, Reserved: "volume", ParamsJson: body})
	if err != nil {
		t.Fatalf("OpLoad: %v", err)
	}
	if string(reply.GetResultJson()) != string(body) {
		t.Errorf("OpLoad = %s, want %s", reply.GetResultJson(), body)
	}
}

package substratekind

// volume.go — the `volume` node: a named store of bytes with its own lifecycle. It deploys
// nothing, so it declares no deploy traits; the host files its body under PluginKinds["volume"],
// where the deployment that mounts it by name reads it.

import (
	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
)

const (
	volumeWord     = "volume"
	volumeInputDef = "#VolumeValue"
)

func volumeCapability() sdk.ProvidedCapability {
	return sdk.ProvidedCapability{Class: "kind", Word: volumeWord, InputDef: volumeInputDef}
}

// volumeLoad returns the node's body, which the host has validated against #VolumeValue.
func volumeLoad(req *pb.InvokeRequest) (*pb.InvokeReply, error) {
	return &pb.InvokeReply{ResultJson: req.GetParamsJson()}, nil
}

// Package substratekind is the importable form of charly's SUBSTRATE structural KINDs —
// pod / vm / kubernetes / local / kubevirt / kindcluster / firecracker — relocated out of charly's module (C2-substrate; formerly
// the shared built-in standaloneKind in charly/plugin_substrate.go). ONE provider serves all
// these words; Describe advertises each with Structural:true.
//
// PURE-ECHO seam. Unlike group (candy/plugin-group), a substrate value is RICH +
// core-referencing (#Vm/#Deploy/#LibvirtDomain/… with host-canonicalized shorthand like
// tunnel:/port:), so it cannot be re-decoded from op.Params by a plugin nor validated by a
// self-contained plugin schema. So the HOST pre-decodes the CANONICAL node via the core loader
// (buildDeployNode for the deploy shape, decodeNodeValue for the template shape — the SINGLE
// decode source of truth, R3), validates its value host-side against the KEPT #<Kind>Value def,
// and threads the result in op.Env (spec.StructuralKindLoadEnv.Standalone). This OpLoad simply
// RETURNS it: a deploy echo (spec.Deploy) the host folds into uf.Deploy, or a template echo
// (the per-substrate typed value's JSON) the host folds into uf.Pod/uf.VM/… — the C2-substrate
// TEMPLATE fold arm that extends F5's deploy-only fold. RDD proved a canonical spec.Deploy /
// spec.Vm / … round-trips through JSON byte-faithfully, so this thread-echo-fold is
// BYTE-EQUIVALENT to the former in-proc standaloneKind decode (buildDeployNodeInto /
// buildStandaloneResource).
//
// PLACEMENT — COMPILED-IN (listed in the embedded charly/charly.yml compiled_plugins:), NOT
// external. The substrate kinds are CORE deploy primitives that must ALWAYS resolve: every
// box/submodule authoring a pod:/vm:/kubernetes:/local: node (the root check/vm/local/kubernetes
// entities, box/fedora, box/cachyos, box/arch, box/debian, box/ubuntu) relies on them without
// discovering this candy, exactly like the tier-1 kinds and group. (cmd/serve serves it
// out-of-process too — one provider, two placements, zero authoring change.)
//
// This package ALSO serves command:reap-orphans (K5: relocated from charly/status_reap.go,
// command_reap_orphans.go) — a substrate-liveness-probing command that fits naturally alongside
// the OTHER substrate-liveness code here (status_pod.go/status_vm.go/status_kubernetes.go/…). Unlike the
// kind capabilities, reap-orphans is COMPILED-IN ONLY (its os.Executable()-based re-entry to
// `charly deploy del` assumes it runs inside the charly binary); out-of-process it degrades with a
// clear error.
package substratekind

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"os"

	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

//go:embed schema/*.cue
var schemaFS embed.FS

// substrateWords is the ONE list of words this provider serves —
// pod/vm/kubernetes/local/kubevirt/kindcluster/firecracker.
var substrateWords = []string{"pod", "vm", "kubernetes", "local", "kubevirt", "kindcluster", "firecracker"}

// substrateTraits is the per-word DECLARED #DeployTraits (P9) — the SINGLE source the kernel
// consults for each substrate's deploy behaviour. kit.StampDescent stamps these onto every
// node's spec.DescentDescriptor (resolved by the host's registry-backed deployTraitsFor), so
// every consult site reads the behaviour off node.Descent BY TRAIT — never by switching on the
// kind word. Canonical table (Appendix B): pod=container+image_backed+image_context
// +selectors[engine,rootful]; vm=ssh+machine_venue+exclusive_venue+selectors[backend];
// kubevirt=ssh+image_backed (a cluster-scheduled VM: the
// ssh venue WITHOUT exclusive_venue, since it holds no host-resource lease — the host arbiter is
// skipped); local=shell+machine_venue; kubernetes=shell+image_context+
// leaf_only; kindcluster=external-in-place (venue none);
// firecracker=ssh+image_backed (no exclusive_venue — see its row's note below);
// a zero-value word = external-in-place. pod additionally declares
// bracketed_lifecycle (deploy-cone cutover 1, item 1): its Start/Stop accept direct-mode CLI
// opts AND need the Q1 resource-arbiter claim bracketed — vm manages its own venue lifecycle +
// resource claim via `charly vm start`/`stop`, so it leaves this false.
// The D-NEST-7 host rows, DESIGN.cue's `_#EngineHost`/`_#HypervisorHost`: a node written inside
// a pod or vm adds its kind's row to the parent's need. A container-engine kind gives the parent
// /dev/fuse and /dev/net/tun plus user-namespace sandboxes; a hypervisor kind gives it /dev/kvm
// and /dev/vhost-net. The row rides the kind's DECLARED trait (#DeployTraits.host), so a
// consumer reads node.Descent and never a substrate word (D-LAW-8, D-GEN-5).
var (
	engineHost = &spec.Need{
		Device: map[string]struct {
			Exclusive bool `yaml:"exclusive,omitempty" json:"exclusive"`
		}{"fuse": {}, "tun": {}},
		Isolation: map[string]struct{}{"userns": {}},
	}
	hypervisorHost = &spec.Need{
		Device: map[string]struct {
			Exclusive bool `yaml:"exclusive,omitempty" json:"exclusive"`
		}{"kvm": {}, "vhost_net": {}},
	}
)

var substrateTraits = map[string]*spec.DeployTraits{
	"pod":        {Venue: "container", ImageBacked: true, ImageContext: true, BracketedLifecycle: true, BedTarget: true, Selectors: []string{selectorEngine, selectorRootful}, Host: engineHost},
	"vm":         {Venue: "ssh", MachineVenue: true, ExclusiveVenue: true, BedTarget: true, SupportsEphemeral: true, SupportsFromSnapshot: true, Selectors: []string{selectorBackend}, Host: hypervisorHost},
	"kubevirt":   {Venue: "kubevirt", ImageBacked: true, BedTarget: true, SupportsEphemeral: true, SupportsFromSnapshot: true, Host: hypervisorHost},
	"local":      {Venue: "shell", MachineVenue: true, BedTarget: true},
	"kubernetes": {Venue: "shell", ImageContext: true, LeafOnly: true, Host: engineHost},
	// kindcluster provisions node containers on the OPERATOR HOST engine at DEPLOY-ADD
	// (the deploy:kindcluster provider runs `kind create cluster` + applies the workload
	// itself) and manages NO charly-side container/VM lifecycle — so it is
	// EXTERNAL-IN-PLACE (venue "none", like exampledeploy), NOT a "shell"
	// service bed: the check runner must apply it in place during deploy add, never run
	// the pod-style `charly config`/`charly start` (measured: a shell venue made the
	// runner try `config` and fail with "image not found in local storage").
	// BedTarget: a disposable kindcluster bed runs a live cluster (the R10 beds).
	// SupportsEphemeral: the cluster is create/delete-able per run, and the ephemeral
	// TTL seam's reap-orphans liveness probe has a kindcluster arm.
	"kindcluster": {Venue: "none", ImageContext: true, LeafOnly: true, BedTarget: true, SupportsEphemeral: true, Host: engineHost},
	// firecracker boots a microVM directly under KVM from a rootfs artefact + a kernel
	// (opencharly/spec#227). It is reached over SSH, so it reuses the "ssh" venue — the
	// venue enum has no firecracker member, and no second contract change is needed to say
	// what "ssh" already says.
	//
	// NO ExclusiveVenue, and that is the load-bearing part: IsVmVenue is ssh AND
	// exclusive_venue, so declaring an exclusive venue would make the kernel MISROUTE this
	// deploy into `charly vm build`/`charly vm create` — the bug fe624e5 fixed for kubevirt,
	// which is why kubevirt's row carries the ssh venue without it. A microVM holds no
	// host-global libvirt domain and no arbiter lease, so it must not claim one.
	//
	// ImageBacked: the box IS an OCI image carrying the rootfs + kernel artefacts (WI-2/WI-3).
	// BedTarget: a disposable bed boots a real microVM (WI-13). SupportsEphemeral: a microVM is
	// create/destroy-able per run, which is what the ephemeral TTL seam expects.
	"firecracker": {Venue: "ssh", ImageBacked: true, BedTarget: true, SupportsEphemeral: true, Host: hypervisorHost},
}

// substrateKindInputDefs is the per-word DECLARED `#<Word>Value` gate def — the contract
// opencharly/charly#1122 established and opencharly/spec#304 carries as its chain rule: a
// kind whose authored body lives in its OWN plugin's CUE module declares
// `InputDef: "#<Word>Value"` on its `kind` capability, so the host resolves the gate def
// from the DECLARATION (kindValueDefPath) and reads it out of the COMPOSED unit instead of
// the base's spec.KindValueDefs compatibility fallback. That declaration is part of the
// MOVE, never an optional extra: without it the host keeps answering from the base, so the
// def could not be deleted there.
//
// Every served word has a row here, because every body has moved into this plugin's CUE module:
// "pod" first (opencharly/spec#304 unit 3, body in schema/pod.cue), "local" second (unit 4),
// "kubernetes" + "kindcluster" third (unit 5), then kubevirt (unit 6), firecracker (unit 7)
// and vm (unit 8). A word whose body moved adds exactly its own row here. The table is keyed by
// the SAME word list as substrateTraits, so a word cannot declare a def without also declaring
// its traits — and TestEveryServedWordDeclaresItsGateDef pins that every served word has one.
var substrateKindInputDefs = map[string]string{
	"pod":         "#PodValue",
	"local":       "#LocalValue",
	"kubernetes":  "#KubernetesValue",
	"kindcluster": "#KindclusterValue",
	"kubevirt":    "#KubevirtValue",
	"firecracker": "#FirecrackerValue",
	"vm":          "#VmValue",
}

// NewProvider returns the substrate kind provider for in-proc registration or out-of-proc serving.
func NewProvider() pb.ProviderServer { return &provider{} }

// CliMain is the out-of-process CLI entrypoint for command:reap-orphans (only reached when this
// candy is NOT compiled in). reap-orphans needs the reverse-channel executor (the libvirt liveness
// probe), which is unavailable out-of-process, so runReapOrphansCLI (with a nil executor) errors
// clearly — the canonical placement is compiled-in (Invoke → provider.go's OpRun case), where the
// reverse channel is threaded. Mirrors candy/plugin-status's CliMain.
func CliMain(args []string) int {
	if err := runReapOrphansCLI(context.Background(), nil, args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// NewMeta advertises `kind: volume` (volume.go) and one STRUCTURAL substrate kind capability per substrate word (Class "kind",
// Structural:true) + this plugin's OWN CUE schema (schema/*.cue, served via sdk.NewMeta →
// BuildCapabilities): there is NO schema-less plugin. EVERY served kind declares
// InputDef:"#<Word>Value" — the host resolves the gate def from that DECLARATION and reads it
// from the COMPOSED unit (schema/<word>.cue) instead of the base's spec.KindValueDefs
// compatibility fallback. "pod" and "local" were the first two bodies to move here
// (opencharly/spec#304 units 3 and 4) and units 5-8 followed with kubernetes + kindcluster,
// kubevirt, firecracker and vm. That declaration is what lets the base drop the defs; the
// ROUTING is unchanged either way, because each word still declares DeployTraits and therefore
// still folds through foldSubstrateKind. The rich substrate VALUE is validated HOST-SIDE
// against the #<Kind>Value def (runPluginKind → foldSubstrateKind → validateKindValueCUE), NOT
// by this served schema. #SubstrateProvider documents the provider's
// declaration surface and satisfies the uniform non-empty-schema contract. "vm" and "kubevirt"
// declare Validates:true (F7/C8) — "vm"'s deep OpValidate check (validate_vm.go) closes the one
// proven gap the host's closedness-only value gate cannot express (PCI-hostdev field
// concreteness), and "kubevirt"'s (validate_kubevirt.go) enforces the cross-rules CUE cannot;
// pod/kubernetes/local/kindcluster/firecracker declare no deep check and pay no extra
// OpValidate round-trip. Also
// advertises command:reap-orphans and verb:status-fanout (K6) — an INTERNAL-ONLY verb (never
// authored in a check plan, never a CLI subcommand; reached solely by command:status
// InvokeProvider'ing it directly over the in-proc reverse channel), mirroring the existing
// verb:libvirt/verb:credential/verb:arbiter internal-dispatch precedent.
func NewMeta() pb.PluginMetaServer {
	caps := make([]sdk.ProvidedCapability, 0, len(substrateWords)+3)
	for _, w := range substrateWords {
		caps = append(caps, sdk.ProvidedCapability{Class: "kind", Word: w, InputDef: substrateKindInputDefs[w], Structural: true, Validates: w == "vm" || w == "kubevirt", DeployTraits: substrateTraits[w]})
	}
	caps = append(caps, volumeCapability())
	caps = append(caps, sdk.ProvidedCapability{Class: "command", Word: "reap-orphans"})
	caps = append(caps, sdk.ProvidedCapability{Class: "verb", Word: "status-fanout"})
	return sdk.NewMeta(caps,
		schemaFS)
}

type provider struct{ pb.UnimplementedProviderServer }

// Invoke handles OpLoad for a substrate structural kind. The host has already pre-decoded the
// CANONICAL node and threaded it in op.Env (spec.StructuralKindLoadEnv.Standalone). This ECHOES
// it: for the deploy shape, marshal the pre-decoded spec.Deploy back (→ host folds uf.Deploy);
// for the template shape, return the pre-decoded typed template JSON verbatim (→ host folds the
// typed map). The op.Params body is deliberately IGNORED — a substrate value cannot be soundly
// re-decoded from the raw op.Params (host-canonicalized shorthand), which is why the host
// pre-decodes and threads via op.Env.
func (provider) Invoke(ctx context.Context, req *pb.InvokeRequest) (*pb.InvokeReply, error) {
	switch req.GetOp() {
	case sdk.OpRun:
		if req.GetReserved() != "reap-orphans" {
			return nil, fmt.Errorf("substrate provider: OpRun unsupported for word %q (want reap-orphans)", req.GetReserved())
		}
		exec, err := sdk.ExecutorForInvoke(ctx, req.GetExecutorBrokerId())
		if err != nil {
			return nil, fmt.Errorf("plugin-substrate: reverse-channel executor: %w", err)
		}
		var in struct {
			Args []string `json:"args"`
		}
		if len(req.GetParamsJson()) > 0 {
			if uerr := json.Unmarshal(req.GetParamsJson(), &in); uerr != nil {
				return nil, fmt.Errorf("plugin-substrate: decode args: %w", uerr)
			}
		}
		if rerr := runReapOrphansCLI(ctx, exec, in.Args); rerr != nil {
			return nil, rerr
		}
		return &pb.InvokeReply{}, nil
	case sdk.OpLoad:
		if req.GetReserved() == volumeWord {
			return volumeLoad(req)
		}
		return substrateLoad(req)
	case sdk.OpValidate:
		// F7/C8: the deep check ONLY the "vm" + "kubevirt" capabilities declare
		// (Validates:true, NewMeta) — the host dispatches this kind-blindly, so a
		// defensive check here (never a host-side branch) confirms the word matches
		// what this file actually implements.
		switch req.GetReserved() {
		case "vm":
			diags, verr := validateVmDeep(req.GetParamsJson())
			if verr != nil {
				return nil, verr
			}
			out, merr := json.Marshal(diags)
			if merr != nil {
				return nil, fmt.Errorf("plugin-substrate: marshal diagnostics: %w", merr)
			}
			return &pb.InvokeReply{ResultJson: out}, nil
		case "kubevirt":
			diags, verr := validateKubevirtDeep(req.GetParamsJson())
			if verr != nil {
				return nil, verr
			}
			out, merr := json.Marshal(diags)
			if merr != nil {
				return nil, fmt.Errorf("plugin-substrate: marshal diagnostics: %w", merr)
			}
			return &pb.InvokeReply{ResultJson: out}, nil
		default:
			return nil, fmt.Errorf("plugin-substrate: OpValidate unsupported for word %q (only %q + %q declare Validates)", req.GetReserved(), "vm", "kubevirt")
		}
	case sdk.OpResolve:
		// The substrate-template de-type (Cutover I): project an opaque local: TEMPLATE body
		// into a Resolved* envelope the kernel consumes.
		var in spec.SubstrateTemplateResolveRequest
		if len(req.GetParamsJson()) > 0 {
			if err := json.Unmarshal(req.GetParamsJson(), &in); err != nil {
				return nil, fmt.Errorf("substrate template resolve: decode input: %w", err)
			}
		}
		out, err := resolveSubstrateTemplate(in)
		if err != nil {
			return nil, err
		}
		return &pb.InvokeReply{ResultJson: out}, nil
	case sdk.OpStatusCollect:
		// P14a + K5 + later waves: the substrate COLLECTOR OpStatus. The host's status fan-out reaches
		// the collectors (pod live + local + vm + kubernetes + kubevirt + kindcluster +
		// firecracker) here, by word (pod/vm/kubernetes/local/kubevirt/kindcluster/firecracker).
		res, err := statusCollect(ctx, req.GetReserved(), req.GetParamsJson())
		if err != nil {
			return nil, err
		}
		return &pb.InvokeReply{ResultJson: res.json}, nil
	case sdk.OpStatusCollectAll:
		// K6: the WHOLE status subsystem fan-out + deploy-cone enrichment (relocated from
		// charly/status_collector.go). Needs the reverse-channel executor threaded onto ctx
		// so the vm/kubernetes per-word collectors it calls (via statusCollect, in-package) can reach
		// InvokeProvider("build","project") / InvokeProvider("verb","libvirt",...) for themselves —
		// exactly the executor context the host's OLD in-core dispatch used to thread.
		if req.GetReserved() != "status-fanout" {
			return nil, fmt.Errorf("substrate provider: OpStatusCollectAll unsupported for word %q (want status-fanout)", req.GetReserved())
		}
		fanExec, err := sdk.ExecutorForInvoke(ctx, req.GetExecutorBrokerId())
		if err != nil {
			return nil, fmt.Errorf("plugin-substrate: reverse-channel executor: %w", err)
		}
		fanCtx := sdk.ContextWithExecutor(ctx, fanExec)
		var fanReq spec.StatusSubstrateRequest
		if len(req.GetParamsJson()) > 0 {
			if uerr := json.Unmarshal(req.GetParamsJson(), &fanReq); uerr != nil {
				return nil, fmt.Errorf("substrate status-fanout: decode request: %w", uerr)
			}
		}
		reply, ferr := runStatusFanout(fanCtx, fanReq)
		if ferr != nil {
			return nil, ferr
		}
		out, merr := json.Marshal(reply)
		if merr != nil {
			return nil, fmt.Errorf("substrate status-fanout: marshal reply: %w", merr)
		}
		return &pb.InvokeReply{ResultJson: out}, nil
	default:
		return nil, fmt.Errorf("substrate kind %q: unsupported op %q", req.GetReserved(), req.GetOp())
	}
}

func substrateLoad(req *pb.InvokeRequest) (*pb.InvokeReply, error) {
	var env spec.StructuralKindLoadEnv
	if len(req.GetEnvJson()) > 0 {
		if err := json.Unmarshal(req.GetEnvJson(), &env); err != nil {
			return nil, fmt.Errorf("substrate kind %q: decode load env: %w", req.GetReserved(), err)
		}
	}
	if env.Standalone == nil {
		return nil, fmt.Errorf("substrate kind %q: host threaded no pre-decoded node (op.Env.standalone missing)", req.GetReserved())
	}
	// The wire carries the canonical node as OPAQUE BYTES (D-SCH-7): echo the body verbatim
	// and let the shape say which node the host decoded — the host folds it into
	// uf.Pod/uf.VM/… by kind.
	switch env.Standalone.Shape {
	case "template", "deploy":
		if len(env.Standalone.Body) == 0 {
			return nil, fmt.Errorf("substrate kind %q: %s shape carries no body", req.GetReserved(), env.Standalone.Shape)
		}
		return &pb.InvokeReply{ResultJson: env.Standalone.Body}, nil
	default:
		return nil, fmt.Errorf("substrate kind %q: unknown load shape %q (want deploy|template)", req.GetReserved(), env.Standalone.Shape)
	}
}

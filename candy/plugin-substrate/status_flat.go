package substratekind

// status_flat.go — the FLAT status fan-out + deploy-cone enrichment (K6, relocated WHOLE from
// charly/status_collector.go + charly/status_substrate.go). The former "registry-boundary
// blocker" verdict on this file was wrong: the registry access it needed dissolves entirely once
// the fan-out orchestration moves INTO this package — it becomes a direct in-package call to
// statusCollect (status_collect.go, same package) instead of a host-only providerRegistry.resolve
// + wire round-trip. Every other dependency was already sdk-portable, just not yet relocated:
// kit.ExtractMetadata/kit.ResolveBoxName (sdk/kit/box_metadata.go + remote_ref.go, K4 #64),
// kit.QuadletDir/QuadletExistsInstance (moved from deploykit to kit/spec) +
// deploykit.ServiceNameInstance/ResolveBoxEngineForDeploy
// (sdk/deploykit, K4 #64), and loaderkit.LoadHostDeployConfigViaExecutor (the one plugin-side
// reader of the per-host local document). ListProvisionedSecretNames is a pure
// exec.Command("podman","secret","ls",...) with zero host-private state — ported directly, no sdk
// dependency needed.
//
// Served by verb:status-fanout's Invoke(sdk.OpStatusCollectAll) (plugin.go), which command:status
// InvokeProvider's DIRECTLY over the in-proc reverse channel — no status-specific business logic
// remains in core (the former host forwarding seam is gone; the broker threads the channel).

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/deploykit"
	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/sdk/loaderkit"
	"github.com/opencharly/spec/spec"
)

// loadDeployConfig reads the per-host local document through the ONE plugin-side reader every
// deploy plugin uses, loaderkit.LoadHostDeployConfigViaExecutor, over the reverse-channel executor
// the status fan-out (and reap-orphans) runs with. The local document keeps its deployments as
// top-level nodes, so a bare yaml.Unmarshal into DeployConfig (the former reader, which expected a
// `deploy:` map) silently read NO deployments and every status row went unenriched. ex is the
// caller's executor; nil takes the one on ctx (the status fan-out's reverse channel).
func loadDeployConfig(ctx context.Context, ex *sdk.Executor) (*deploykit.DeployConfig, error) {
	if ex == nil {
		var err error
		if ex, err = sdk.ExecutorForInvoke(ctx, 0); err != nil {
			return nil, fmt.Errorf("reach host reverse channel: %w", err)
		}
	}
	return loaderkit.LoadHostDeployConfigViaExecutor(ctx, ex)
}

// runStatusFanout is the sdk.OpStatusCollectAll entry point (plugin.go): req.Single selects the
// pod-scoped detail path (mirrors the former core status command's Collector.Single call);
// otherwise it runs the full multi-substrate fan-out (collectFlat).
func runStatusFanout(ctx context.Context, req spec.StatusSubstrateRequest) (spec.StatusSubstrateReply, error) {
	// ONE resolved-project resolution for the whole fan-out: the kubernetes, kubevirt,
	// kindcluster and firecracker collectors all need the envelope, and resolving it per
	// collector is what pushed the check-pod bed's status probe past its 2-minute ceiling
	// under a concurrent roster.
	ctx = withResolvedProjectMemo(ctx)

	rt, err := kit.ResolveRuntime()
	if err != nil {
		return spec.StatusSubstrateReply{}, fmt.Errorf("status-fanout: resolve runtime: %w", err)
	}
	c := newFlatCollector(ctx, rt)

	if req.Single {
		ds, serr := c.collectSingle(ctx, req.Box, req.Instance)
		if serr != nil {
			return spec.StatusSubstrateReply{}, fmt.Errorf("status-fanout: single: %w", serr)
		}
		return spec.StatusSubstrateReply{Single: ds}, nil
	}

	rows, _, ferr := c.collectFlat(ctx, req.IncludeAll)
	if ferr != nil {
		return spec.StatusSubstrateReply{}, fmt.Errorf("status-fanout: collect: %w", ferr)
	}
	return spec.StatusSubstrateReply{Rows: rows}, nil
}

// flatCollector orchestrates one charly-status flat-fanout invocation. Loop-invariant work
// (charly.yml load, quadlet dir lookup, runtime resolution) happens once at construction.
type flatCollector struct {
	rt      *kit.ResolvedRuntime
	quadlet string
	deploy  *deploykit.DeployConfig
}

// flatCollectOpts is the read-only input one collection pass threads through: the deploy-cone
// data enrichOne/enrichVmRow need, plus RunMode for the per-substrate collector requests.
type flatCollectOpts struct {
	IncludeAll bool                    // mirrors --all
	Deploy     *deploykit.DeployConfig // ~/.config/charly/charly.yml (may be nil)
	RunMode    string                  // c.rt.RunMode
}

// newFlatCollector wires up the runtime + cached deploy + quadlet dir. charly.yml validation
// failures degrade gracefully (deploy lookups skipped, no error) — mirrors the former core
// NewCollector exactly (a missing/invalid charly.yml is normal on a fresh host).
func newFlatCollector(ctx context.Context, rt *kit.ResolvedRuntime) *flatCollector {
	c := &flatCollector{rt: rt}
	if dc, err := loadDeployConfig(ctx, nil); err == nil {
		c.deploy = dc
	}
	if qdir, err := kit.QuadletDir(); err == nil {
		c.quadlet = qdir
	}
	return c
}

// collectFlat collects status across every deployment substrate
// (pod/vm/kubernetes/local/kubevirt/kindcluster/firecracker) — ALL
// words fan out via a DIRECT in-package call to statusCollect (status_collect.go, same package)
// — no registry, no wire round-trip for this leg (the fan-out dissolved the former "registry
// blocker": these words are the SAME substrateWords this provider already owns). Applies the
// deploy-cone enrichment to the pod, vm and kubevirt rows (enrichOne / enrichVmRow /
// enrichKubevirtRow); the other four — local, kubernetes, kindcluster, firecracker — are final,
// because each collector's whole collection is deploy-tree-derived inside its own OpStatusCollect
// handler. Sorted by (Kind, deployKey).
func (c *flatCollector) collectFlat(ctx context.Context, includeAll bool) ([]spec.DeploymentStatus, flatCollectOpts, error) {
	opts := flatCollectOpts{
		IncludeAll: includeAll,
		Deploy:     c.deploy,
		RunMode:    c.rt.RunMode,
	}

	localRows := c.collectWord(ctx, "local", opts)
	kubernetesRows := c.collectWord(ctx, "kubernetes", opts)
	kindclusterRows := c.collectWord(ctx, "kindcluster", opts)
	firecrackerRows := c.collectWord(ctx, "firecracker", opts)
	vmRows := c.collectWord(ctx, "vm", opts)
	for i := range vmRows {
		c.enrichVmRow(&vmRows[i], opts)
	}
	kubevirtRows := c.collectWord(ctx, "kubevirt", opts)
	for i := range kubevirtRows {
		c.enrichKubevirtRow(&kubevirtRows[i], opts)
	}
	podRows := c.collectWord(ctx, "pod", opts)
	for i := range podRows {
		c.enrichOne(&podRows[i], c.rt.RunEngine)
	}

	results := make([]spec.DeploymentStatus, 0, len(localRows)+len(kubernetesRows)+len(kindclusterRows)+len(firecrackerRows)+len(vmRows)+len(kubevirtRows)+len(podRows))
	results = append(results, localRows...)
	results = append(results, kubernetesRows...)
	results = append(results, kindclusterRows...)
	results = append(results, firecrackerRows...)
	results = append(results, vmRows...)
	results = append(results, kubevirtRows...)
	results = append(results, podRows...)

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Kind != results[j].Kind {
			return results[i].Kind < results[j].Kind
		}
		return spec.DeployKey(results[i].Image, results[i].Instance) < spec.DeployKey(results[j].Image, results[j].Instance)
	})
	return results, opts, nil
}

// collectWord calls statusCollect DIRECTLY (in-package Go call — no registry, no wire) for one
// substrate word. A decode/collect error logs a WARNING to stderr and contributes zero rows,
// never aborting the whole command (mirrors the substrate collectors' own graceful degradation).
func (c *flatCollector) collectWord(ctx context.Context, word string, opts flatCollectOpts) []spec.DeploymentStatus {
	req := spec.SubstrateStatusRequest{
		IncludeAll: opts.IncludeAll,
		RunMode:    opts.RunMode,
		QuadletDir: c.quadlet,
		EngineBin:  c.rt.RunEngine,
	}
	reqJSON, err := json.Marshal(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "WARNING: charly status: %s collector: marshal request: %v\n", word, err)
		return nil
	}
	res, err := statusCollect(ctx, word, reqJSON)
	if err != nil {
		fmt.Fprintf(os.Stderr, "WARNING: charly status: %s collector: %v\n", word, err)
		return nil
	}
	var reply spec.SubstrateStatusReply
	if len(res.json) > 0 {
		if uerr := json.Unmarshal(res.json, &reply); uerr != nil {
			fmt.Fprintf(os.Stderr, "WARNING: charly status: %s collector: decode reply: %v\n", word, uerr)
			return nil
		}
	}
	return reply.Rows
}

// collectSingle collects status for one image+instance (the `charly status <image>` detail path,
// pod-scoped). The LIVE snapshot+row is built by the pod collector (OpStatusCollect single); this
// applies the deploy enrichment + resolves systemd state + lists provisioned secrets.
func (c *flatCollector) collectSingle(ctx context.Context, image, instance string) (spec.DeploymentStatus, error) {
	boxName := kit.ResolveBoxName(image)
	runEngine := deploykit.ResolveBoxEngineForDeploy(ctx, boxName, instance, c.rt.RunEngine)

	req := spec.SubstrateStatusRequest{
		Single:     true,
		Box:        boxName,
		Instance:   instance,
		RunMode:    c.rt.RunMode,
		QuadletDir: c.quadlet,
		EngineBin:  runEngine,
	}
	reqJSON, err := json.Marshal(req)
	if err != nil {
		return spec.DeploymentStatus{}, fmt.Errorf("status single: marshal request: %w", err)
	}
	res, err := statusCollect(ctx, "pod", reqJSON)
	if err != nil {
		return spec.DeploymentStatus{}, fmt.Errorf("status single: %w", err)
	}
	var reply spec.SubstrateStatusReply
	if len(res.json) > 0 {
		if uerr := json.Unmarshal(res.json, &reply); uerr != nil {
			return spec.DeploymentStatus{}, fmt.Errorf("status single: decode reply: %w", uerr)
		}
	}
	cs := reply.Single
	c.enrichOne(&cs, runEngine)
	cs.Secrets = listProvisionedSecretNames(runEngine, boxName)

	// When the container isn't in podman, consult systemd/quadlet to
	// distinguish stopped vs failed vs enabled vs not configured.
	if cs.Status == "" || cs.Status == "stopped" {
		cs.Status = c.resolveSystemdState(boxName, instance)
	}
	return cs, nil
}

// enrichOne applies the deploy-config + image-label fallbacks to a LIVE pod row (produced by the
// pod collector's OpStatusCollect). It reads ONLY the row (cs.Image/cs.Instance/cs.Container) + a
// binary-name string — NEVER an enginekit snapshot — so it composes with the plugin-served live
// row.
func (c *flatCollector) enrichOne(cs *spec.DeploymentStatus, bin string) {
	// charly.yml enrichment — preferred for tunnel; only fills ports when
	// runtime didn't. Volume fallback only fires when live mounts are
	// unavailable (stopped container).
	// The image's labels, read once and only when a fallback needs them: its endpoints give a
	// publication's guest side, and stand in for a row with no live or realized ports.
	var meta *spec.BoxMetadata
	imageMeta := func() *spec.BoxMetadata {
		if meta == nil && cs.Image != "" {
			if ref, _ := kit.ResolveNewestLocalCalVer(bin, cs.Image); ref != "" {
				meta, _ = kit.ExtractMetadata(bin, ref)
			}
		}
		return meta
	}
	if dn, ok := c.lookupDeploy(cs.Image, cs.Instance, cs.Container); ok {
		if cs.Tunnel == "" && dn.Tunnel != nil {
			cs.Tunnel = formatTunnelSummary(dn.Tunnel)
		}
		// The deployment's realized publications (D-PUB-3), when the runtime reported none.
		if len(cs.Ports) == 0 && len(dn.Publication) > 0 {
			if m := imageMeta(); m != nil {
				cs.Ports = publicationRows(m.Endpoint, dn.Publication)
			}
		}
		if cs.Network == "" {
			cs.Network = dn.Network
		}
		if len(cs.Volumes) == 0 {
			for _, v := range dn.Volume {
				cs.Volumes = append(cs.Volumes, v.Name)
			}
		}
	}

	// Image-label fallback for stopped/enabled rows (and any running row
	// that had no published ports). Use the BASE image name from the row,
	// not the joined container name.
	if len(cs.Ports) == 0 || len(cs.Volumes) == 0 || cs.Network == "" {
		if meta := imageMeta(); meta != nil {
			// No live binding and no realized publication: the box's endpoints, guest side only.
			if len(cs.Ports) == 0 {
				cs.Ports = endpointPortRows(meta.Endpoint)
			}
			if cs.Network == "" {
				cs.Network = meta.Network
			}
			if len(cs.Volumes) == 0 {
				for _, v := range meta.Volume {
					cs.Volumes = append(cs.Volumes,
						fmt.Sprintf("%s -> %s", v.VolumeName, v.ContainerPath))
				}
			}
		}
	}
}

// enrichVmRow fills network/backend detail from the matching target:vm deploy entry's vm_state
// (~/.config/charly/charly.yml) when one exists. cs.Image already carries the
// libvirt-domain-derived entity name (the vm collector strips the charly- prefix) — the SAME name
// deploykit.FindVmDeployNode matches by deploy NAME first, then by vm: cross-ref. Absence of a
// deploy entry is normal: the libvirt domain still shows with Source:libvirt and no enrichment.
//
// RCA #14 (FINAL/K5 unit 6a): FindVmDeployNode now reports an AMBIGUOUS
// fallback match (2+ same-base top-level vm deploys) as an error rather than
// first-winning silently. Treated the same as "not found" here — a status
// display row must never error a listing, and this is a best-effort
// enrichment (the same "absence is normal" contract this doc comment already
// states); the row still shows with Source:libvirt, just unenriched.
func (c *flatCollector) enrichVmRow(cs *spec.DeploymentStatus, opts flatCollectOpts) {
	if opts.Deploy == nil || opts.Deploy.Deploy == nil {
		return
	}
	node, ok, err := deploykit.FindVmDeployNode(opts.Deploy.Deploy, cs.Image, cs.Image)
	if !ok || err != nil {
		return
	}
	if node.Network != "" {
		cs.Network = node.Network
	}
	// Surface the guest's `ssh` publication (D-PUB-1) as a host->guest:22 port mapping so the
	// PORTS column reflects how an operator reaches the VM: the deployment's realized record.
	cs.Ports = append(cs.Ports, vmSshRows(node.Publication)...)
}

// vmSshRows is a vm deployment's `ssh` publication as its port row (guest 22): the one row the vm
// and kubevirt status rows both surface from the deployment's recorded state (D-PUB-3, D-PUB-4).
func vmSshRows(publication map[string]spec.PublicationRecord) []spec.PortMapping {
	return publicationRows(map[string]spec.Endpoint{"ssh": kit.VmSshEndpoint}, publication)
}

// endpointPortRows is the status fallback for a row with neither a live binding nor a recorded
// publication: the box's provided endpoints, guest side only. HostPort stays 0, because nothing is
// published: under D-PUB a host port exists only as a deployment's publication (D-PUB-3), so
// showing the guest port as a host port would name a port nothing binds.
func endpointPortRows(endpoints map[string]spec.Endpoint) []spec.PortMapping {
	var out []spec.PortMapping
	for _, p := range deploykit.ExposePorts(endpoints) {
		port, proto, _ := strings.Cut(p, "/")
		n, err := strconv.Atoi(port)
		if err != nil {
			continue
		}
		if proto == "" {
			proto = "tcp"
		}
		out = append(out, spec.PortMapping{CtrPort: n, Proto: proto})
	}
	return out
}

// enrichKubevirtRow fills the cluster/venue detail from the matching kind:kubevirt
// deploy entry's kubevirt_state (~/.config/charly/charly.yml) when one exists —
// the kubevirt analogue of enrichVmRow. The deployment's `ssh` publication is surfaced as a
// host->guest:22 port mapping (the managed virtctl port-forward the deploy SSHes
// through). Absence is normal: the row still shows, just unenriched.
//
// Lookup goes through lookupDeploy (the bed-rolled key shapes too), and the
// kubevirt entry is identified by its discriminator so a same-named pod deploy is
// not matched.
func (c *flatCollector) enrichKubevirtRow(cs *spec.DeploymentStatus, opts flatCollectOpts) {
	if opts.Deploy == nil || opts.Deploy.Deploy == nil {
		return
	}
	node, ok := c.lookupDeploy(cs.Image, cs.Instance, cs.Container)
	if !ok {
		return
	}
	if node.KubeVirtState == nil {
		return
	}
	st := node.KubeVirtState
	if st.Cluster != "" {
		cs.Tunnel = st.Cluster
	}
	// The managed `virtctl port-forward`'s local side is the deployment's `ssh` publication.
	cs.Ports = append(cs.Ports, vmSshRows(node.Publication)...)
}

// lookupDeploy resolves the charly.yml entry for one image+instance. Tries the canonical
// deployKey() shape first, then the bed-rolled key shapes (joined container name minus the
// charly- prefix). Those alternates are NOT a legacy charly format — a bed names its own
// containers, so they are shapes charly must still match, not a superseded path to delete.
func (c *flatCollector) lookupDeploy(box, instance, joinedContainerName string) (spec.DeployNode, bool) {
	if c.deploy == nil || c.deploy.Deploy == nil {
		return spec.DeployNode{}, false
	}
	if box != "" {
		if dn, ok := c.deploy.Deploy[spec.DeployKey(box, instance)]; ok {
			return dn, true
		}
		if dn, ok := c.deploy.Deploy[box]; ok && instance == "" {
			return dn, true
		}
	}
	stripped := strings.TrimPrefix(joinedContainerName, "charly-")
	if dn, ok := c.deploy.Deploy[stripped]; ok {
		return dn, true
	}
	return spec.DeployNode{}, false
}

// resolveSystemdState consults systemctl + the quadlet dir to decide whether a non-podman-listed
// deployment is stopped, failed, enabled, or not configured. Used by collectSingle().
func (c *flatCollector) resolveSystemdState(box, instance string) string {
	if c.rt.RunMode != "quadlet" {
		return "stopped"
	}
	svc := deploykit.ServiceNameInstance(box, instance)
	out, err := exec.Command("systemctl", "--user", "is-active", svc).Output()
	if err == nil {
		switch strings.TrimSpace(string(out)) {
		case "active":
			return "running"
		case "failed":
			return "failed"
		default:
			return "stopped"
		}
	}
	exists, _ := kit.QuadletExistsInstance(box, instance)
	if exists {
		return "enabled"
	}
	return "not configured"
}

// listProvisionedSecretNames returns the engine-side podman secrets provisioned for a box (the
// charly-<box>-* names, sidecar secrets included), sorted — a pure exec.Command with zero
// host-private state (ported verbatim, no sdk dependency needed).
func listProvisionedSecretNames(engineBin, boxName string) []string {
	out, err := exec.Command(engineBin, "secret", "ls", "--format", "{{.Name}}").Output()
	if err != nil {
		return nil
	}
	prefix := "charly-" + boxName + "-"
	var names []string
	for n := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if n != "" && strings.HasPrefix(n, prefix) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names
}

// publicationRows renders a deployment's realized publications (D-PUB-3) as status port rows: one
// per distinct guest port and transport its endpoints publish, the host side from the record and
// the protocol from the endpoint's transport (tcp when unset). Sorted by host port.
func publicationRows(endpoints map[string]spec.Endpoint, records map[string]spec.PublicationRecord) []spec.PortMapping {
	seen := map[spec.PortMapping]bool{}
	var out []spec.PortMapping
	for name, rec := range records {
		ep, ok := endpoints[name]
		if !ok || ep.Port <= 0 {
			continue
		}
		proto := ep.Transport
		if proto == "" {
			proto = "tcp"
		}
		row := spec.PortMapping{HostIP: rec.Address, HostPort: rec.Port, CtrPort: int(ep.Port), Proto: proto}
		if !seen[row] {
			seen[row] = true
			out = append(out, row)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].HostPort < out[j].HostPort })
	return out
}

// formatTunnelSummary renders a TunnelYAML as a one-line human-readable summary.
func formatTunnelSummary(t *spec.TunnelYAML) string {
	if t == nil {
		return ""
	}
	provider := t.Provider
	if provider == "" {
		provider = "tailscale"
	}
	if t.Public.All || t.Private.All {
		return fmt.Sprintf("%s (all ports)", provider)
	}
	ports := make([]int, 0, len(t.Public.Ports)+len(t.Private.Ports))
	ports = append(ports, t.Public.Ports...)
	ports = append(ports, t.Private.Ports...)
	if len(ports) > 0 {
		ps := make([]string, len(ports))
		for i, p := range ports {
			ps[i] = fmt.Sprintf("%d", p)
		}
		return fmt.Sprintf("%s (ports %s)", provider, strings.Join(ps, ","))
	}
	return provider
}

// plugin-substrate's OWN CUE schema (with schema/pod.cue) — the SINGLE SOURCE for this
// plugin's served declaration surface (there is no schema-less plugin: every plugin ships a
// non-empty schema over Describe).
//
// ONE CUE MODULE PACKAGE, EIGHT FILES. This file carries the declaration surface and
// references no base def; `firecracker.cue` carries the `kind: firecracker` ENTITY body and
// the module's single contract import, `kindcluster.cue` the `kind: kindcluster` body,
// `kubernetes.cue` the `kind: kubernetes` body (with its own policy sub-defs and vocabulary
// tables), `kubevirt.cue` the `kind: kubevirt` body (with its twelve sub-defs), and
// `local.cue` / `pod.cue` / `vm.cue` their bodies.
// The module composes as ONE package — `schemaconcat.ConcatSchema` concatenates a schema
// dir's files in sorted order and strips only the package clause, so the single `import`
// lives in the file that sorts FIRST (`firecracker.cue`, before the other seven). It is composed by
// the SAME code on both sides of the wire — spec/schemacompose on the serve side
// (sdk.BuildCapabilitiesWithRequires → ServedSchema) and on the host side
// (registerPluginUnitSchema → ServedText, which unifies the unit onto the base); a unit that
// will not compose alone or will not splice is a LOUD load failure, never a silent skip.
//
// NO GO CONSUMER: the plugin declares no typed `plugin_input` (its authored input is
// its pass-through CLI grammar), so this schema generates NO `params` package and has
// NO `cue exp gengotypes` artifact — it is the SERVED documentation/config surface,
// not a code-generation source. The pod body's one consumer (resolve.go) decodes the
// authored bytes straight into the contract's `#ResolvedPod` envelope, so it needs no
// generated type either.
//
// It DOCUMENTS the substrate provider's kind/command/verb words and the deploy traits they carry. The rich substrate VALUES are validated HOST-SIDE against the kept `#<Kind>Value` defs. EVERY served kind declares `InputDef:"#<Word>Value"` and owns its body in this schema dir (`schema/<word>.cue`), so the host resolves the gate def from that DECLARATION and reads it out of the composed unit rather than the base's `spec.KindValueDefs` compatibility fallback.
// ⚑ PLUGIN-SCOPED NAME. This def used the plugin word unprefixed, which the POD kind's plugin
// also declares; the host splice unifies same-name definitions across sources, so the merged shape
// matched neither plugin's input and `charly deploy add` refused the whole deploy plugin set
// (opencharly/plugin-substrate#53). Two consumers name it today — charly's
// kind_value_composed_test.go resolves it, and plugin-substrate#53 records why — so a rename must
// move them in the same wave. Never rename it back to a name another plugin declares.
#SubstrateProvider: {
	// The structural deploy kind words this provider serves.
	kinds: [...string]

	// The command words this provider serves (reap-orphans).
	commands: [...string]

	// The internal-only verb words this provider serves (status-fanout).
	verbs: [...string]

	// What this provider does, in one line (the public-docs surface).
	contract: string & !=""

	// The configuration surface: env var names the collectors read.
	config?: [string]: string
}

package libbox

// Q21 — the document's own OBJECT and REFERENCE graph, and the build capability it is read in.
//
// # What the earlier account was, and what was missing
//
// AnalyzeConfig used to report how MANY objects a document declares (inbounds, outbounds,
// rule_sets, ...) plus a short, hand-written list of reference checks (route.final, dns.final,
// group members, rule_set tags). Two things were therefore unavailable to a client:
//
//   - which objects exist, of what type, under which tag - the identity a reference names;
//   - which object points at which other object, for every reference the option schema declares -
//     a detour, a domain_resolver server, a download_detour, a rule action's server, a rule's
//     inbound condition. The hand-written list simply did not know about them.
//
// "Write a coverage account" is not the same as "project the document", and the review said so.
// This file projects the graph itself.
//
// # Where the facts come from
//
// NOT from a second table maintained here. The option schema already declares every reference it
// has, as a struct tag: `reference:"outbound"`, `reference:"dns_server"`, `reference:"rule_set"`, ...
// The decoder is not the only consumer of that tag - a walk of the DECODED document can read it,
// which is what this file does. Consequences:
//
//   - a new reference field in the option schema is projected the moment it is declared, and this
//     file does not have to be taught about it;
//   - the projection shows the values the decoder produced, so a value it normalised (an empty
//     string, a list) is what the report shows;
//   - nothing here recomputes a constructor default. Effective values remain the four load-bearing
//     ones analyseEffective documents, and the runtime side stays pending (Checks.RuntimeChecked).
//
// # What a STATE means, and why there are four
//
// A reference is resolved against the tags the document declares. The four answers are different
// facts, and collapsing them would either invent a failure or hide one:
//
//   - `resolved`: the document declares the target.
//   - `pending`: the target is materialised at start by a provider fetch. The document cannot name
//     it, so it is neither resolved nor missing - this is the same rule that keeps a remote
//     provider's rendered members out of `findings`.
//   - `dangling`: nothing in the document can satisfy the target, and the core fails when it needs
//     it (at start, or when the rule or dial that names it runs). These are the entries `findings`
//     is built from, so the report's reference list and its findings are one projection read
//     twice instead of two lists that can disagree.
//   - `unresolved`: nothing in the document can satisfy the target, and the report does NOT claim a
//     failure: an inbound condition that names no declared inbound simply never matches, and a
//     network namespace may exist in the operating system without being declared here. Saying
//     `dangling` for these would be a false failure report; saying `resolved` would hide a dead
//     rule. The reason field says which of the two a client is looking at.
//
// The line between `dangling` and `unresolved` is a fact about the core's own resolution points,
// not a preference: the router refuses to start with a rule_set it never declared, a group resolves
// its members at start, and neither checks a rule's inbound condition against the declared inbounds.
//
// # The capability list
//
// `capabilities` answers "what can THIS BINARY construct", from the registries the same build
// registered - not from a table of type names in the analysis. A client that receives a report from
// a build it cannot otherwise identify can compare the document's types against it. Types the build
// refuses at CONSTRUCTION time (a removed protocol registered through a stub) are not visible here:
// the registry keeps them constructible so the decoder can produce the core's own error, and the
// analysis path does not construct anything to find out.
//
// # Bounds
//
// A document can name thousands of references (one per rule). The list is bounded
// (maxAnalysisReferences) and says so (referencesTruncated) rather than growing without limit: this
// report is produced on a phone, and a silently truncated list would be worse than a stated one.
// Objects are not bounded - they are exactly the objects the document declares.

import (
	"context"
	"reflect"
	"strconv"
	"strings"
	"sync"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
)

// maxAnalysisReferences bounds the reference list of one analysis.
const maxAnalysisReferences = 512

// maxReferenceWalkDepth bounds the reflection walk. An option document is a finite tree a few
// levels deep; the bound only exists so a malformed hand-built value cannot recurse forever.
const maxReferenceWalkDepth = 32

// ConfigObject is one object the document declares.
//
// Kind is the namespace the object lives in (inbound, outbound, endpoint, service, provider,
// certificate_provider, dns_server, rule_set, network_namespace). Tag is the name a reference uses,
// and Type is what the document asked the registry for.
type ConfigObject struct {
	Kind string `json:"kind"`
	Tag  string `json:"tag,omitempty"`
	Type string `json:"type,omitempty"`
}

// ConfigReference is one reference the option schema declares, with the path it sits at.
//
// From is the document path of the FIELD (for a list, the element): `outbounds[1].detour`,
// `route.rules[0].action.server`, `route.final`. State is resolved / pending / dangling /
// unresolved; see the file comment for what each one is a fact about.
type ConfigReference struct {
	From   string `json:"from"`
	Kind   string `json:"kind"`
	Tag    string `json:"tag"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

// ConfigCapability lists the types one registry of THIS BUILD can construct.
type ConfigCapability struct {
	Kind  string   `json:"kind"`
	Types []string `json:"types"`
}

// Object kinds. They are the namespaces a tag lives in, and the values a reference's `kind` takes.
const (
	objectKindInbound             = "inbound"
	objectKindOutbound            = "outbound"
	objectKindEndpoint            = "endpoint"
	objectKindService             = "service"
	objectKindProvider            = "provider"
	objectKindCertificateProvider = "certificate_provider"
	objectKindDNSServer           = "dns_server"
	objectKindRuleSet             = "rule_set"
	objectKindNetworkNamespace    = "network_namespace"
)

// Reference states. See the file comment.
const (
	referenceStateResolved   = "resolved"
	referenceStatePending    = "pending"
	referenceStateDangling   = "dangling"
	referenceStateUnresolved = "unresolved"
)

// Reason texts. Each one names the moment the core would fail, because "missing" alone does not
// tell a client whether the profile is broken or merely has a rule that can never match.
const (
	referenceReasonOutboundMissing = "no outbound or endpoint with this tag is declared, so the core cannot resolve it"
	referenceReasonProviderMember  = "a provider renders this member at start, so the document cannot declare it"
	referenceReasonDNSServer       = "no DNS server with this tag is declared, so the core cannot resolve it"
	referenceReasonRuleSet         = "the box fails to start with: rule-set not found: "
	referenceReasonProvider        = "no provider with this tag is declared, so the group cannot load its members"
	referenceReasonInbound         = "no inbound with this tag is declared, so a condition or hand-off naming it " +
		"never applies; the box still starts"
	referenceReasonNetworkNamespace = "the document declares no such namespace; the name is resolved by the " +
		"operating system when a socket is created, which this analysis cannot observe"
	referenceReasonUnknownKind = "this build does not know what resolving this reference would mean"
)

// objectGraph is what one walk of the decoded document produced.
type objectGraph struct {
	Objects      []ConfigObject
	References   []ConfigReference
	Truncated    bool
	Findings     []ConfigFinding
	Capabilities []ConfigCapability
}

// analyseObjectGraph projects the document's objects and references, derives the dangling-reference
// findings from that same projection, and lists this build's constructible types.
func analyseObjectGraph(ctx context.Context, options *option.Options) objectGraph {
	var graph objectGraph
	objects, declaredTags, objectTypes := collectDeclaredObjects(options)
	graph.Objects = make([]ConfigObject, 0, len(objects))
	for _, object := range objects {
		graph.Objects = append(graph.Objects, object.ConfigObject)
	}
	fields := collectDocumentReferences(options)
	if len(fields) > maxAnalysisReferences {
		graph.Truncated = true
		fields = fields[:maxAnalysisReferences]
	}
	graph.References = make([]ConfigReference, 0, len(fields))
	for _, field := range fields {
		state, reason := classifyReference(field.kind, field.tag, declaredTags)
		graph.References = append(graph.References, ConfigReference{
			From:   field.path,
			Kind:   field.kind,
			Tag:    field.tag,
			State:  state,
			Reason: reason,
		})
		if state != referenceStateDangling {
			continue
		}
		graph.Findings = append(graph.Findings, danglingFinding(field, objectTypes))
	}
	graph.Capabilities = analyseCapabilities(ctx)
	return graph
}

// danglingFinding renders one dangling reference as a finding.
//
// The detail strings for the cases the report already carried are kept verbatim ("group member x",
// "route.final x", "route.rules[0] rule_set x"): a client that keys on them must not have to change
// because the projection behind them became complete.
func danglingFinding(field referenceField, objectTypes map[string]string) ConfigFinding {
	switch field.kind {
	case objectKindRuleSet:
		return ConfigFinding{
			Code:   findingDanglingReference,
			Detail: referenceOwnerPath(field.path) + " rule_set " + field.tag,
			Reason: referenceReasonRuleSet + field.tag,
		}
	}
	if owner, fieldName := splitReferencePath(field.path); groupKinds[objectTypes[owner]] {
		switch fieldName {
		case "outbounds":
			return ConfigFinding{Code: findingDanglingReference, Detail: "group member " + field.tag}
		case "providers":
			return ConfigFinding{Code: findingDanglingReference, Detail: "group provider " + field.tag}
		}
	}
	if field.path == "route.final" || field.path == "dns.final" {
		return ConfigFinding{Code: findingDanglingReference, Detail: field.path + " " + field.tag}
	}
	return ConfigFinding{
		Code:   findingDanglingReference,
		Detail: field.path + " " + field.kind + " " + field.tag,
	}
}

// groupKinds are the outbound types whose member list is a reference list.
var groupKinds = map[string]bool{
	C.TypeSelector:    true,
	C.TypeURLTest:     true,
	C.TypeLoadBalance: true,
}

// splitReferencePath separates the path of the owning object from the field inside it:
// "outbounds[1].outbounds[0]" -> ("outbounds[1]", "outbounds").
func splitReferencePath(path string) (string, string) {
	dot := strings.LastIndex(path, ".")
	if dot < 0 {
		return path, ""
	}
	field := path[dot+1:]
	if bracket := strings.Index(field, "["); bracket >= 0 {
		field = field[:bracket]
	}
	return path[:dot], field
}

// referenceOwnerPath drops the trailing field segment, keeping any indices of the owner:
// "route.rules[0].rule_set[1]" -> "route.rules[0]".
func referenceOwnerPath(path string) string {
	owner, _ := splitReferencePath(path)
	return owner
}

// declaredObject pairs an object with the document path it was declared at.
type declaredObject struct {
	path string
	ConfigObject
}

// collectDeclaredObjects lists every object the document declares, and the tag sets a reference is
// resolved against.
func collectDeclaredObjects(options *option.Options) (objects []declaredObject, tags map[string]map[string]bool, objectTypes map[string]string) {
	tags = make(map[string]map[string]bool)
	objectTypes = make(map[string]string)
	addObject := func(kind string, path string, tag string, objectType string) {
		if tag != "" {
			if tags[kind] == nil {
				tags[kind] = make(map[string]bool)
			}
			tags[kind][tag] = true
		}
		objectTypes[path] = objectType
		objects = append(objects, declaredObject{
			path:         path,
			ConfigObject: ConfigObject{Kind: kind, Tag: tag, Type: objectType},
		})
	}
	for index, inbound := range options.Inbounds {
		addObject(objectKindInbound, "inbounds["+strconv.Itoa(index)+"]", inbound.Tag, inbound.Type)
	}
	for index, outbound := range options.Outbounds {
		addObject(objectKindOutbound, "outbounds["+strconv.Itoa(index)+"]", outbound.Tag, outbound.Type)
	}
	for index, endpoint := range options.Endpoints {
		addObject(objectKindEndpoint, "endpoints["+strconv.Itoa(index)+"]", endpoint.Tag, endpoint.Type)
	}
	for index, service := range options.Services {
		addObject(objectKindService, "services["+strconv.Itoa(index)+"]", service.Tag, service.Type)
	}
	for index, provider := range options.Providers {
		addObject(objectKindProvider, "providers["+strconv.Itoa(index)+"]", provider.Tag, provider.Type)
	}
	for index, certificateProvider := range options.CertificateProviders {
		addObject(objectKindCertificateProvider,
			"certificate_providers["+strconv.Itoa(index)+"]", certificateProvider.Tag, certificateProvider.Type)
	}
	if options.DNS != nil {
		for index, server := range options.DNS.Servers {
			addObject(objectKindDNSServer, "dns.servers["+strconv.Itoa(index)+"]", server.Tag, server.Type)
		}
	}
	if options.Route != nil {
		for index, ruleSet := range options.Route.RuleSet {
			// A rule set may carry several tags; each one is a name a reference can use, so each one
			// is an object entry. The type is the same for all of them.
			if len(ruleSet.Tag) == 0 {
				addObject(objectKindRuleSet, "route.rule_set["+strconv.Itoa(index)+"]", "", ruleSet.Type)
				continue
			}
			for tagIndex, tag := range ruleSet.Tag {
				addObject(objectKindRuleSet,
					"route.rule_set["+strconv.Itoa(index)+"].tag["+strconv.Itoa(tagIndex)+"]", tag, ruleSet.Type)
			}
		}
	}
	for index, namespace := range options.NetworkNamespaces {
		addObject(objectKindNetworkNamespace, "network_namespaces["+strconv.Itoa(index)+"]", namespace.Tag, namespace.Type)
	}
	return objects, tags, objectTypes
}

// referenceField is one reference-tagged field found in the decoded document.
type referenceField struct {
	path string
	kind string
	tag  string
}

// referenceWalkPlan is the TYPE-level half of the reference walk: which fields of a struct can
// matter, and whether the type can hold a reference at all.
//
// # Why it exists
//
// The walk used to do its type work per INSTANCE: for every struct value it re-read `json` and
// `reference` struct tags and re-derived the JSON field name. On a 1.08 MB document (800 outbounds,
// 16000 route rules) that is millions of `reflect.StructTag.Lookup` calls whose answers depend only
// on the type - and it was the single most expensive thing the analysis did after parsing
// (NEW-OB-01: `AnalyzeConfig` cost more than `CheckConfig`, which parses the same document AND
// builds a throwaway Box).
//
// # The invariants the plan has to keep, because they are the old walk's behaviour
//
//  1. `json:"-"` fields are still WALKED, at the owner's path, and their `reference` tag is NOT
//     honoured (the old code recursed and `continue`d before looking at it). The typed body of an
//     object, a rule's default/logical half and a rule set's per-type body all live behind such a
//     field, so skipping them would skip most of the document.
//  2. Anonymous fields keep the owner's path and DO honour a `reference` tag (the old code applied
//     the tag check outside the `!Anonymous` block).
//  3. Unexported fields are not part of the document.
//  4. Document order: struct fields in index order, slice elements in index order. The reference
//     list is truncated to the FIRST `maxAnalysisReferences` entries, so order is load-bearing.
//
// `mayContainReference` is the pruning fact: it is false only when no field of the type, at any
// depth, can produce a reference. A false negative would silently drop references, so the builder
// errs toward true: an interface can hold anything, and a type that is still being built (a cycle)
// is treated as "may contain" for the edge that asked.
type referenceWalkPlan struct {
	fields              []referenceWalkField
	mayContainReference bool
}

// referenceWalkField is one field of a planned struct type.
//
// pathName is the JSON name this field contributes to a path; empty means the field keeps the
// owner's path (anonymous field, or `json:"-"`). referenceKind is non-empty for a field whose value
// IS the reference (recorded instead of recursed into).
type referenceWalkField struct {
	index         int
	pathName      string
	referenceKind string
}

// referenceWalkPlans caches one plan per struct type. It is keyed by reflect.Type, so the same plan
// serves every instance of that type in every analysis this process runs.
var referenceWalkPlans sync.Map // reflect.Type -> *referenceWalkPlan

// referenceWalkPlanFor returns the plan for a type, building (and caching) it on first use.
func referenceWalkPlanFor(valueType reflect.Type) *referenceWalkPlan {
	if cached, ok := referenceWalkPlans.Load(valueType); ok {
		return cached.(*referenceWalkPlan)
	}
	builder := referenceWalkPlanBuilder{
		plans:      make(map[reflect.Type]*referenceWalkPlan),
		inProgress: make(map[reflect.Type]bool),
	}
	plan := builder.plan(valueType)
	// Every type reached from here is cached, not just the requested one: a document is a tree of
	// the same few dozen option types, and the first analysis pays for all of them.
	for plannedType, planned := range builder.plans {
		referenceWalkPlans.Store(plannedType, planned)
	}
	return plan
}

// referenceWalkPlanBuilder builds plans for one type graph, with the recursion guard cycles need.
type referenceWalkPlanBuilder struct {
	plans      map[reflect.Type]*referenceWalkPlan
	inProgress map[reflect.Type]bool
}

// plan builds the plan for one struct type.
func (b *referenceWalkPlanBuilder) plan(valueType reflect.Type) *referenceWalkPlan {
	if planned, ok := b.plans[valueType]; ok {
		return planned
	}
	if b.inProgress[valueType] {
		// A cycle. The edge that asks is answered conservatively; the real plan is built when the
		// outermost call for this type completes, and it is never overwritten by this placeholder.
		return &referenceWalkPlan{mayContainReference: true}
	}
	b.inProgress[valueType] = true
	planned := &referenceWalkPlan{}
	for index := 0; index < valueType.NumField(); index++ {
		field := valueType.Field(index)
		if field.PkgPath != "" {
			continue
		}
		walkField := referenceWalkField{index: index}
		if !field.Anonymous {
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "-" {
				// Invariant 1: walked at the owner's path, tag not honoured. It is kept only when
				// something under it can be a reference, for the same reason as below.
				if !b.kindMayContain(field.Type) {
					continue
				}
				planned.fields = append(planned.fields, walkField)
				planned.mayContainReference = true
				continue
			}
			if name == "" {
				name = field.Name
			}
			walkField.pathName = name
		}
		if referenceKind := field.Tag.Get("reference"); referenceKind != "" {
			walkField.referenceKind = referenceKind
			planned.mayContainReference = true
			planned.fields = append(planned.fields, walkField)
			continue
		}
		// A field whose static type cannot reach a reference is not kept in the plan at all: walking
		// into it could only ever end in "nothing here". This is what removes most of the document
		// from the walk (every matcher list, every transport body) without a runtime check per field.
		if !b.kindMayContain(field.Type) {
			continue
		}
		planned.fields = append(planned.fields, walkField)
		planned.mayContainReference = true
	}
	delete(b.inProgress, valueType)
	b.plans[valueType] = planned
	return planned
}

// kindMayContain reports whether a value of this static type can reach a reference field.
func (b *referenceWalkPlanBuilder) kindMayContain(valueType reflect.Type) bool {
	for {
		switch valueType.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			valueType = valueType.Elem()
		case reflect.Interface:
			// The dynamic value can be any type, including one this plan has never seen.
			return true
		case reflect.Struct:
			return b.plan(valueType).mayContainReference
		default:
			return false
		}
	}
}

// typeMayContainReference is kindMayContain for the walk, where the plan for every statically
// reachable type already exists. It exists so a slice of scalars (the overwhelming majority of the
// lists in a document) is skipped BEFORE an index string is built for each of its elements: building
// those strings was, by itself, 10% of the whole analysis.
func typeMayContainReference(valueType reflect.Type) bool {
	for {
		switch valueType.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			valueType = valueType.Elem()
		case reflect.Interface:
			return true
		case reflect.Struct:
			return referenceWalkPlanFor(valueType).mayContainReference
		default:
			return false
		}
	}
}

// collectDocumentReferences walks the decoded document and returns every reference the option
// schema declares, in document order.
func collectDocumentReferences(options *option.Options) []referenceField {
	var fields []referenceField
	walkReferenceFields(nil, reflect.ValueOf(options), &fields, 0)
	return fields
}

// walkReferenceFields recurses through the decoded value, carrying the document path as a stack of
// segments.
//
// The path is a slice, not a joined string: a segment is appended in place and never joined until a
// reference is actually recorded. Joining on every field (the old behaviour) was ~10% of the whole
// analysis, because it allocated a string per field per instance - including the millions that
// could not possibly hold a reference.
func walkReferenceFields(path []string, value reflect.Value, fields *[]referenceField, depth int) {
	if depth > maxReferenceWalkDepth || !value.IsValid() {
		return
	}
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		if value.IsNil() {
			return
		}
		walkReferenceFields(path, value.Elem(), fields, depth+1)
	case reflect.Slice, reflect.Array:
		if value.Kind() == reflect.Slice && value.IsNil() {
			return
		}
		if !typeMayContainReference(value.Type().Elem()) {
			// A list of scalars (domain_suffix, ip_cidr, keyword, ...) cannot hold a reference.
			// Skipping it here is what avoids building an index string per element - by itself 10%
			// of the whole analysis before this check existed.
			return
		}
		for index := 0; index < value.Len(); index++ {
			walkReferenceFields(appendReferenceIndex(path, index), value.Index(index), fields, depth+1)
		}
	case reflect.Struct:
		planned := referenceWalkPlanFor(value.Type())
		if !planned.mayContainReference {
			// Nothing under this type can name a reference. This is the pruning that pays for the
			// walk: most of a document (log, DNS servers, matcher conditions, transport bodies)
			// never does.
			return
		}
		for _, walkField := range planned.fields {
			fieldValue := value.Field(walkField.index)
			if walkField.referenceKind != "" {
				appendReferenceTags(path, walkField.pathName, walkField.referenceKind, fieldValue, fields)
				continue
			}
			walkReferenceFields(appendReferenceName(path, walkField.pathName), fieldValue, fields, depth+1)
		}
	}
}

// appendReferenceName pushes one JSON field name onto the path stack. An empty name (anonymous
// field, `json:"-"`) pushes nothing, which is what "keep the owner's path" means.
func appendReferenceName(path []string, name string) []string {
	if name == "" {
		return path
	}
	return append(path, name)
}

// appendReferenceIndex pushes one list index onto the path stack.
func appendReferenceIndex(path []string, index int) []string {
	return append(path, "["+strconv.Itoa(index)+"]")
}

// referencePathString joins a path stack into the document path a client sees: names joined by ".",
// an index attached to the segment before it without a separator.
func referencePathString(path []string) string {
	var builder strings.Builder
	for index, segment := range path {
		if index > 0 && !strings.HasPrefix(segment, "[") {
			builder.WriteByte('.')
		}
		builder.WriteString(segment)
	}
	return builder.String()
}

// appendReferenceTags records the non-empty tags a reference field holds. A reference field is a
// string, a pointer to one, or a list of them; anything else is a schema change this build does not
// know how to read, and it is skipped rather than guessed at.
func appendReferenceTags(path []string, pathName string, kind string, value reflect.Value, fields *[]referenceField) {
	appendReferenceValue(appendReferenceName(path, pathName), kind, value, fields)
}

// appendReferenceValue is appendReferenceTags for a value whose path is already complete.
func appendReferenceValue(path []string, kind string, value reflect.Value, fields *[]referenceField) {
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		if value.IsNil() {
			return
		}
		appendReferenceValue(path, kind, value.Elem(), fields)
	case reflect.String:
		if tag := value.String(); tag != "" {
			*fields = append(*fields, referenceField{path: referencePathString(path), kind: kind, tag: tag})
		}
	case reflect.Slice, reflect.Array:
		for index := 0; index < value.Len(); index++ {
			appendReferenceValue(appendReferenceIndex(path, index), kind, value.Index(index), fields)
		}
	}
}

// classifyReference resolves one reference against the tags the document declares.
func classifyReference(kind string, tag string, declared map[string]map[string]bool) (state string, reason string) {
	switch kind {
	case objectKindOutbound:
		// An endpoint is a route target too: a group member or a detour may name one.
		if declared[objectKindOutbound][tag] || declared[objectKindEndpoint][tag] {
			return referenceStateResolved, ""
		}
		if strings.Contains(tag, "/") {
			return referenceStatePending, referenceReasonProviderMember
		}
		return referenceStateDangling, referenceReasonOutboundMissing
	case objectKindDNSServer:
		if declared[objectKindDNSServer][tag] {
			return referenceStateResolved, ""
		}
		return referenceStateDangling, referenceReasonDNSServer
	case objectKindRuleSet:
		if declared[objectKindRuleSet][tag] {
			return referenceStateResolved, ""
		}
		return referenceStateDangling, referenceReasonRuleSet + tag
	case objectKindProvider:
		if declared[objectKindProvider][tag] {
			return referenceStateResolved, ""
		}
		return referenceStateDangling, referenceReasonProvider
	case objectKindInbound:
		if declared[objectKindInbound][tag] {
			return referenceStateResolved, ""
		}
		return referenceStateUnresolved, referenceReasonInbound
	case objectKindNetworkNamespace:
		if declared[objectKindNetworkNamespace][tag] {
			return referenceStateResolved, ""
		}
		return referenceStateUnresolved, referenceReasonNetworkNamespace
	default:
		if declared[kind][tag] {
			return referenceStateResolved, ""
		}
		return referenceStateUnresolved, referenceReasonUnknownKind
	}
}

// analyseCapabilities reports the types each registry of this build can construct.
//
// It asks the SAME registries the decoder used (service.FromContext, populated by baseContext), so
// the list cannot drift from what the build actually accepts. A registry that is absent from the
// context contributes nothing rather than an empty claim.
func analyseCapabilities(ctx context.Context) []ConfigCapability {
	capabilities := make([]ConfigCapability, 0, 7)
	add := func(kind string, optionTypes []string) {
		if len(optionTypes) == 0 {
			return
		}
		capabilities = append(capabilities, ConfigCapability{Kind: kind, Types: optionTypes})
	}
	if registry := service.FromContext[option.InboundOptionsRegistry](ctx); registry != nil {
		add(objectKindInbound, registry.OptionTypes())
	}
	if registry := service.FromContext[option.OutboundOptionsRegistry](ctx); registry != nil {
		add(objectKindOutbound, registry.OptionTypes())
	}
	if registry := service.FromContext[option.EndpointOptionsRegistry](ctx); registry != nil {
		add(objectKindEndpoint, registry.OptionTypes())
	}
	if registry := service.FromContext[option.ServiceOptionsRegistry](ctx); registry != nil {
		add(objectKindService, registry.OptionTypes())
	}
	if registry := service.FromContext[option.ProviderOptionsRegistry](ctx); registry != nil {
		add(objectKindProvider, registry.OptionTypes())
	}
	if registry := service.FromContext[option.DNSTransportOptionsRegistry](ctx); registry != nil {
		add(objectKindDNSServer, registry.OptionTypes())
	}
	if registry := service.FromContext[option.CertificateProviderOptionsRegistry](ctx); registry != nil {
		add(objectKindCertificateProvider, registry.OptionTypes())
	}
	return capabilities
}

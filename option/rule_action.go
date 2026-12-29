package option

import (
	"context"
	"math"
	"reflect"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing-box/schema"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badjson"
	"github.com/sagernet/sing/common/json/badoption"
)

// RuleActionType is the `action` discriminator of a route rule action.
//
// The enum check lives on the field type, not in a RuleAction.UnmarshalJSON method, because of how
// the context-aware decoder dispatches unmarshalers: sing/common/json checks
// encoding/json.Unmarshaler before UnmarshalerContext
// (common/json/internal/contextjson/decode.go:501-510), so a struct-level UnmarshalJSON shim
// shadows RuleAction.UnmarshalJSONContext and replaces the caller's context with a background one.
// `fallback_delay` reports its deprecation through that context
// (FallbackDelayCompat.UnmarshalJSONContext -> deprecated.Report), so such a shim turns a numeric
// fallback_delay into a successful parse with no deprecation note. Validating the action name needs
// no context: doing it here keeps the context-aware path intact while plain encoding/json still
// rejects removed and unknown actions.
type RuleActionType string

func (t *RuleActionType) UnmarshalJSON(data []byte) error {
	var value string
	err := json.Unmarshal(data, &value)
	if err != nil {
		return err
	}
	switch value {
	case "", C.RuleActionTypeRoute, C.RuleActionTypeRouteOptions, C.RuleActionTypeBypass,
		C.RuleActionTypeReject, C.RuleActionTypeHijackDNS, C.RuleActionTypeSniff, C.RuleActionTypeResolve:
		*t = RuleActionType(value)
		return nil
	default:
		return E.New("unknown rule action: ", value)
	}
}

type _RuleAction struct {
	Action              RuleActionType            `json:"action,omitempty" enum:"route,route-options,bypass,reject,hijack-dns,sniff,resolve"`
	RouteOptions        RouteActionOptions        `json:"-"`
	RouteOptionsOptions RouteOptionsActionOptions `json:"-"`
	BypassOptions       RouteActionOptions        `json:"-"`
	RejectOptions       RejectActionOptions       `json:"-"`
	SniffOptions        RouteActionSniff          `json:"-"`
	ResolveOptions      RouteActionResolve        `json:"-"`
}

type RuleAction _RuleAction

func (r RuleAction) MarshalJSON() ([]byte, error) {
	if r.Action == "" {
		return json.Marshal(struct{}{})
	}
	var v any
	switch r.Action {
	case C.RuleActionTypeRoute:
		r.Action = ""
		v = r.RouteOptions
	case C.RuleActionTypeRouteOptions:
		v = r.RouteOptionsOptions
	case C.RuleActionTypeBypass:
		v = r.BypassOptions
	case C.RuleActionTypeReject:
		v = r.RejectOptions
	case C.RuleActionTypeHijackDNS:
		v = nil
	case C.RuleActionTypeSniff:
		v = r.SniffOptions
	case C.RuleActionTypeResolve:
		v = r.ResolveOptions
	default:
		return nil, E.New("unknown rule action: " + string(r.Action))
	}
	if v == nil {
		return badjson.MarshallObjects(_RuleAction(r))
	}
	return badjson.MarshallObjects(_RuleAction(r), v)
}

func (r *RuleAction) UnmarshalJSONContext(ctx context.Context, data []byte) error {
	err := json.UnmarshalContext(ctx, data, (*_RuleAction)(r))
	if err != nil {
		return err
	}
	var v any
	switch r.Action {
	case "", C.RuleActionTypeRoute:
		r.Action = C.RuleActionTypeRoute
		v = &r.RouteOptions
	case C.RuleActionTypeRouteOptions:
		v = &r.RouteOptionsOptions
	case C.RuleActionTypeBypass:
		v = &r.BypassOptions
	case C.RuleActionTypeReject:
		v = &r.RejectOptions
	case C.RuleActionTypeHijackDNS:
		v = nil
	case C.RuleActionTypeSniff:
		v = &r.SniffOptions
	case C.RuleActionTypeResolve:
		v = &r.ResolveOptions
	default:
		return E.New("unknown rule action: " + string(r.Action))
	}
	if v == nil {
		return json.UnmarshalContextDisallowUnknownFields(ctx, data, &_RuleAction{})
	}
	err = badjson.UnmarshallExcludedContext(ctx, data, (*_RuleAction)(r), v)
	if err != nil {
		return err
	}
	return nil
}

type _DNSRuleAction struct {
	Action              string                       `json:"action,omitempty" enum:"route,evaluate,respond,route-options,reject,predefined,adblock"`
	Race                bool                         `json:"race,omitempty"`
	RouteOptions        DNSRouteActionOptions        `json:"-"`
	EvaluateOptions     DNSEvaluateActionOptions     `json:"-"`
	RouteOptionsOptions DNSRouteOptionsActionOptions `json:"-"`
	RejectOptions       RejectActionOptions          `json:"-"`
	PredefinedOptions   DNSRouteActionPredefined     `json:"-"`
}

type DNSRuleAction _DNSRuleAction

func (r DNSRuleAction) MarshalJSON() ([]byte, error) {
	if r.Action == "" {
		return json.Marshal(struct{}{})
	}
	var v any
	switch r.Action {
	case C.RuleActionTypeRoute:
		r.Action = ""
		v = r.RouteOptions
	case C.RuleActionTypeEvaluate:
		v = r.EvaluateOptions
	case C.RuleActionTypeRespond:
		v = nil
	case C.RuleActionTypeRouteOptions:
		v = r.RouteOptionsOptions
	case C.RuleActionTypeReject:
		v = r.RejectOptions
	case C.RuleActionTypePredefined:
		v = r.PredefinedOptions
	case C.RuleActionTypeAdblock:
		// adblock is deliberately option-less, exactly like `respond`: it is a semantic
		// terminal action, and every knob it could grow is a policy decision this fork made
		// on the operator's behalf. v stays nil so MarshalJSON emits no companion object.
		v = nil
	default:
		return nil, E.New("unknown DNS rule action: " + r.Action)
	}
	if v == nil {
		return badjson.MarshallObjects(_DNSRuleAction(r))
	}
	return badjson.MarshallObjects(_DNSRuleAction(r), v)
}

func (r *DNSRuleAction) UnmarshalJSONContext(ctx context.Context, data []byte) error {
	err := json.Unmarshal(data, (*_DNSRuleAction)(r))
	if err != nil {
		return err
	}
	var v any
	switch r.Action {
	case "", C.RuleActionTypeRoute:
		r.Action = C.RuleActionTypeRoute
		v = &r.RouteOptions
	case C.RuleActionTypeEvaluate:
		v = &r.EvaluateOptions
	case C.RuleActionTypeRespond:
		v = nil
	case C.RuleActionTypeRouteOptions:
		v = &r.RouteOptionsOptions
	case C.RuleActionTypeReject:
		v = &r.RejectOptions
	case C.RuleActionTypePredefined:
		v = &r.PredefinedOptions
	case C.RuleActionTypeAdblock:
		// No options. v stays nil, so the branch below runs
		// UnmarshalDisallowUnknownFields and `race`, `ttl`, `method` or any other field a user
		// might reach for is a hard error rather than a silently ignored one.
		v = nil
	default:
		return E.New("unknown DNS rule action: " + r.Action)
	}
	if v == nil {
		return json.UnmarshalDisallowUnknownFields(data, &_DNSRuleAction{})
	}
	err = badjson.UnmarshallExcludedContext(ctx, data, (*_DNSRuleAction)(r), v)
	if err != nil {
		return err
	}
	return nil
}

type _RouteActionOptions struct {
	Outbound string `json:"outbound,omitempty" reference:"outbound"`
	RawRouteOptionsActionOptions
}

type RouteActionOptions _RouteActionOptions

type legacyRouteActionOptions struct {
	*_RouteActionOptions
	TLSRecordFragment bool `json:"tls_record_fragment,omitempty"`
}

func (r *RouteActionOptions) UnmarshalJSONContext(ctx context.Context, data []byte) error {
	options := legacyRouteActionOptions{_RouteActionOptions: (*_RouteActionOptions)(r)}
	err := json.UnmarshalContextDisallowUnknownFields(ctx, data, &options)
	if err != nil {
		return err
	}
	return r.TLSFragment.mergeRecordFragment(ctx, options.TLSRecordFragment, "tls_")
}

type RawRouteOptionsActionOptions struct {
	OverrideAddress string `json:"override_address,omitempty"`
	OverridePort    uint16 `json:"override_port,omitempty"`

	NetworkStrategy *NetworkStrategy    `json:"network_strategy,omitempty"`
	FallbackDelay   FallbackDelayCompat `json:"fallback_delay,omitempty"`

	UDPDisableDomainUnmapping bool               `json:"udp_disable_domain_unmapping,omitempty"`
	UDPConnect                bool               `json:"udp_connect,omitempty"`
	UDPTimeout                badoption.Duration `json:"udp_timeout,omitempty"`

	TLSFragment              TLSFragment        `json:"tls_fragment,omitempty"`
	TLSFragmentFallbackDelay badoption.Duration `json:"tls_fragment_fallback_delay,omitempty"`
	TLSSpoof                 string             `json:"tls_spoof,omitempty"`
	TLSSpoofMethod           string             `json:"tls_spoof_method,omitempty" enum:"wrong-sequence,wrong-checksum,wrong-ack,wrong-md5,wrong-timestamp"`
}

// FallbackDelayCompat accepts `fallback_delay` in either documented form.
//
// # Why a compat type
//
// The field used to be `uint32`, so `"fallback_delay": "200ms"` — which is exactly what
// `docs/configuration/shared/dial.md` shows in its structure block — failed to parse, while the
// number form was silently read as NANOSECONDS by the consumer (`time.Duration(options.FallbackDelay)`).
// A documented field that only accepts an undocumented form is the kind of silent divergence a fork
// accumulates without noticing.
//
// Numbers keep their existing meaning (nanoseconds), so no configuration changes behaviour; strings
// now parse, which is what the documentation always promised.
type FallbackDelayCompat badoption.Duration

func (c FallbackDelayCompat) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(c).String())
}

func (c *FallbackDelayCompat) UnmarshalJSONContext(ctx context.Context, data []byte) error {
	var valueNumber uint64
	err := json.Unmarshal(data, &valueNumber)
	if err == nil {
		if valueNumber > math.MaxInt64 {
			return E.New("fallback_delay overflow")
		}
		deprecated.Report(ctx, deprecated.OptionLegacyRouteOptionsFallbackDelay)
		*c = FallbackDelayCompat(valueNumber)
		return nil
	}
	return json.UnmarshalContext(ctx, data, (*badoption.Duration)(c))
}

func (c FallbackDelayCompat) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return builder.Define("Duration", func() (*schema.Node, error) {
		return schema.DurationNode(), nil
	})
}

type RouteOptionsActionOptions RawRouteOptionsActionOptions

func (r *RouteOptionsActionOptions) UnmarshalJSONContext(ctx context.Context, data []byte) error {
	options := struct {
		*RawRouteOptionsActionOptions
		TLSRecordFragment bool `json:"tls_record_fragment,omitempty"`
	}{RawRouteOptionsActionOptions: (*RawRouteOptionsActionOptions)(r)}
	err := json.UnmarshalContextDisallowUnknownFields(ctx, data, &options)
	if err != nil {
		return err
	}
	err = r.TLSFragment.mergeRecordFragment(ctx, options.TLSRecordFragment, "tls_")
	if err != nil {
		return err
	}
	if *r == (RouteOptionsActionOptions{}) {
		return E.New("empty route option action")
	}
	return nil
}

type DNSRouteActionOptions struct {
	Server      string `json:"server,omitempty" reference:"dns_server"`
	Speculative bool   `json:"speculative,omitempty"`
	AbstractDNSRouteActionOptions
}

type DNSEvaluateActionOptions struct {
	Server      string `json:"server,omitempty" reference:"dns_server"`
	Tag         string `json:"tag,omitempty"`
	Speculative bool   `json:"speculative,omitempty"`
	AbstractDNSRouteActionOptions
}

type AbstractDNSRouteActionOptions struct {
	Timeout                badoption.Duration    `json:"timeout,omitempty"`
	Strategy               DomainStrategy        `json:"strategy,omitempty" schema:"omit"`
	DisableCache           bool                  `json:"disable_cache,omitempty"`
	DisableOptimisticCache bool                  `json:"disable_optimistic_cache,omitempty"`
	RewriteTTL             *uint32               `json:"rewrite_ttl,omitempty"`
	ClientSubnet           *badoption.Prefixable `json:"client_subnet,omitempty"`
	RemoveClientSubnet     bool                  `json:"remove_client_subnet,omitempty"`
}

type DNSRouteOptionsActionOptions AbstractDNSRouteActionOptions

func (r *DNSRouteOptionsActionOptions) UnmarshalJSONContext(ctx context.Context, data []byte) error {
	err := json.UnmarshalContextDisallowUnknownFields(ctx, data, (*AbstractDNSRouteActionOptions)(r))
	if err != nil {
		return err
	}
	if *r == (DNSRouteOptionsActionOptions{}) {
		return E.New("empty DNS route option action")
	}
	return nil
}

type _RejectActionOptions struct {
	Method string `json:"method,omitempty" enum:"default,drop,reply"`
	NoDrop bool   `json:"no_drop,omitempty"`
}

type RejectActionOptions _RejectActionOptions

func (r RejectActionOptions) MarshalJSON() ([]byte, error) {
	switch r.Method {
	case C.RuleActionRejectMethodDefault:
		r.Method = ""
	}
	return json.Marshal(_RejectActionOptions(r))
}

func (r *RejectActionOptions) UnmarshalJSONContext(ctx context.Context, bytes []byte) error {
	err := json.UnmarshalContextDisallowUnknownFields(ctx, bytes, (*_RejectActionOptions)(r))
	if err != nil {
		return err
	}
	switch r.Method {
	case "", C.RuleActionRejectMethodDefault:
		r.Method = C.RuleActionRejectMethodDefault
	case C.RuleActionRejectMethodDrop:
	case C.RuleActionRejectMethodReply:
	default:
		return E.New("unknown reject method: " + r.Method)
	}
	if r.Method == C.RuleActionRejectMethodDrop && r.NoDrop {
		return E.New("no_drop is not available in current context")
	}
	return nil
}

type RouteActionSniff struct {
	Sniffer badoption.Listable[string] `json:"sniffer,omitempty" enum:"tls,http,quic,dns,stun,wireguard,tailscale-disco,bittorrent,dtls,ssh,rdp,ntp"`
	Timeout badoption.Duration         `json:"timeout,omitempty"`
}

type RouteActionResolve struct {
	RouteOnly              bool                  `json:"route_only,omitempty"`
	Server                 string                `json:"server,omitempty" reference:"dns_server"`
	Timeout                badoption.Duration    `json:"timeout,omitempty"`
	Strategy               DomainStrategy        `json:"strategy,omitempty"`
	MatchOnly              bool                  `json:"match_only,omitempty"`
	DisableCache           bool                  `json:"disable_cache,omitempty"`
	DisableOptimisticCache bool                  `json:"disable_optimistic_cache,omitempty"`
	RewriteTTL             *uint32               `json:"rewrite_ttl,omitempty"`
	ClientSubnet           *badoption.Prefixable `json:"client_subnet,omitempty"`
}

type DNSRouteActionPredefined struct {
	Rcode  *DNSRCode                            `json:"rcode,omitempty"`
	Answer badoption.Listable[DNSRecordOptions] `json:"answer,omitempty"`
	Ns     badoption.Listable[DNSRecordOptions] `json:"ns,omitempty"`
	Extra  badoption.Listable[DNSRecordOptions] `json:"extra,omitempty"`
}

type actionVariant struct {
	action         string
	actionOptional bool
	structType     reflect.Type
	build          func(variant *schema.Node) error
}

func actionUnion(builder schema.Builder, variants []actionVariant) (*schema.Node, error) {
	variantNodes := make([]*schema.Node, 0, len(variants))
	for _, variant := range variants {
		variantNode := schema.LooseObject()
		variantNode.Properties.Put("action", schema.StringConst(variant.action))
		if !variant.actionOptional {
			variantNode.Required = []string{"action"}
		}
		if variant.build != nil {
			err := variant.build(variantNode)
			if err != nil {
				return nil, err
			}
		}
		if variant.structType != nil {
			err := builder.FlattenStruct(variantNode, variant.structType)
			if err != nil {
				return nil, err
			}
		}
		variantNodes = append(variantNodes, variantNode)
	}
	return schema.OneOf(variantNodes...), nil
}

func rejectProperties(variant *schema.Node) error {
	variant.Properties.Put("method", schema.StringEnum(
		"",
		C.RuleActionRejectMethodDefault,
		C.RuleActionRejectMethodDrop,
		C.RuleActionRejectMethodReply,
	))
	variant.Properties.Put("no_drop", schema.BooleanNode())
	return nil
}

func routeActionUnion(builder schema.Builder) (*schema.Node, error) {
	return actionUnion(builder, []actionVariant{
		{action: C.RuleActionTypeRoute, actionOptional: true, structType: reflect.TypeFor[RouteActionOptions]()},
		{action: C.RuleActionTypeRouteOptions, structType: reflect.TypeFor[RawRouteOptionsActionOptions]()},
		{action: C.RuleActionTypeBypass, structType: reflect.TypeFor[RouteActionOptions]()},
		{action: C.RuleActionTypeReject, build: rejectProperties},
		{action: C.RuleActionTypeHijackDNS},
		{action: C.RuleActionTypeSniff, structType: reflect.TypeFor[RouteActionSniff]()},
		{action: C.RuleActionTypeResolve, structType: reflect.TypeFor[RouteActionResolve]()},
	})
}

func dnsActionUnion(builder schema.Builder) (*schema.Node, error) {
	raceProperty := func(variant *schema.Node) error {
		variant.Properties.Put("race", schema.BooleanNode())
		return nil
	}
	rejectWithRace := func(variant *schema.Node) error {
		err := raceProperty(variant)
		if err != nil {
			return err
		}
		return rejectProperties(variant)
	}
	return actionUnion(builder, []actionVariant{
		{action: C.RuleActionTypeRoute, actionOptional: true, structType: reflect.TypeFor[DNSRouteActionOptions](), build: raceProperty},
		{action: C.RuleActionTypeEvaluate, structType: reflect.TypeFor[DNSEvaluateActionOptions](), build: raceProperty},
		{action: C.RuleActionTypeRespond, build: raceProperty},
		{action: C.RuleActionTypeRouteOptions, structType: reflect.TypeFor[DNSRouteOptionsActionOptions](), build: raceProperty},
		{action: C.RuleActionTypeReject, build: rejectWithRace},
		{action: C.RuleActionTypePredefined, structType: reflect.TypeFor[DNSRouteActionPredefined](), build: raceProperty},
		// adblock is the one DNS action with no properties at all - not even `race`.
		//
		// `race` is not withheld for tidiness: it means "start the real lookup before the
		// response-bound match has decided". adblock's whole purpose is that its verdict is
		// reached without any lookup, so a schema that offered `race` here would advertise a
		// combination whose only possible effect is an upstream query the action exists to
		// prevent. Leaving it out rejects that configuration at parse time, which is where a
		// user can still see why.
		{action: C.RuleActionTypeAdblock},
	})
}

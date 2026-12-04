package option

import "github.com/sagernet/sing/common/json/badoption"

type SelectorOutboundOptions struct {
	Outbounds []string `json:"outbounds" reference:"outbound"`
	// Providers names the outbound providers whose nodes join this selector in addition to
	// `outbounds`. The provider renders each node as "<provider tag>/<node tag>", and that rendered
	// tag is what `outbounds` and the Clash API see.
	Providers []string `json:"providers,omitempty" reference:"provider"`
	// UseAllProviders is a shortcut for naming every configured provider. It is resolved at start,
	// so a provider added to the configuration later is not picked up without a restart.
	UseAllProviders bool `json:"use_all_providers,omitempty"`
	// Include and Exclude filter provider nodes by their rendered tag. Exclude wins when both match.
	Include *badoption.Regexp `json:"include,omitempty"`
	Exclude *badoption.Regexp `json:"exclude,omitempty"`
	Default string            `json:"default,omitempty" reference:"outbound"`
	// InterruptExistConnections closes the group's ESTABLISHED connections when the selection
	// changes. It is a promise about flows that already carry traffic, not about setup: a dial that
	// has not produced a connection yet is always cancelled by the switch, because it is still
	// bound to the member the user just left and would otherwise hold new requests on that path.
	InterruptExistConnections bool `json:"interrupt_exist_connections,omitempty"`
	// Hidden keeps this group out of the client's GROUP LIST without taking the group away.
	//
	// The group is still created, registered, started, closed, referenced by tag, usable as another
	// group's member or as a detour, and it still selects, measures and persists exactly as it did.
	// Only the list a client builds its group screen from omits it - so a wrapper group whose members
	// are visible through their parent does not get a card of its own.
	//
	// It is a DISPLAY property, not a runtime policy: see adapter.HiddenOutboundGroup. It is
	// deliberately declared on the group options rather than on the shared outbound envelope, so a
	// leaf protocol that names it is refused by the decoder instead of silently accepting a key the
	// core would ignore.
	Hidden bool `json:"hidden,omitempty"`
}

type URLTestOutboundOptions struct {
	Outbounds []string `json:"outbounds" reference:"outbound"`
	// Providers names the outbound providers whose nodes join this group; see SelectorOutboundOptions.
	Providers       []string          `json:"providers,omitempty" reference:"provider"`
	UseAllProviders bool              `json:"use_all_providers,omitempty"`
	Include         *badoption.Regexp `json:"include,omitempty"`
	Exclude         *badoption.Regexp `json:"exclude,omitempty"`
	URL             string            `json:"url,omitempty"`
	// ExpectedStatus restricts which HTTP statuses count as reachable.
	//
	// Empty means no constraint, which is the historical behaviour: any response counts. A
	// configuration that needs a strict 204 says so explicitly, so an existing config is never
	// silently tightened.
	ExpectedStatus string `json:"expected_status,omitempty"`
	// Failover, when present, selects the stable/failover probing policy. It is ABSENT by default
	// and an absent field is the historical behaviour: every member is probed every round. A
	// configuration opts in by naming the block, even with no fields, which means "use the
	// defaults".
	Failover    *FailoverPolicyOptions `json:"failover,omitempty"`
	Interval    badoption.Duration     `json:"interval,omitempty"`
	Tolerance   uint16                 `json:"tolerance,omitempty"`
	IdleTimeout badoption.Duration     `json:"idle_timeout,omitempty"`
	// InterruptExistConnections is the selector's setting with the same split: established flows
	// follow it, in-flight setup is always cancelled when the selection moves. See
	// SelectorOutboundOptions.InterruptExistConnections.
	InterruptExistConnections bool `json:"interrupt_exist_connections,omitempty"`
	// Hidden is the same display-only property as SelectorOutboundOptions.Hidden: the group keeps
	// probing, switching and serving its members, and only its own group card is omitted.
	Hidden bool `json:"hidden,omitempty"`
}

// FailoverPolicyOptions configures the stable/failover probing policy of a URLTest group.
//
// The policy is a power and stability decision, not a selection override: a healthy stable member
// is the only member probed in a periodic round, the probe set widens only after the member has
// failed for `widen_after` consecutive rounds, and a challenger replaces it only after beating it by
// more than `tolerance` for `settle_after` consecutive rounds. A non-positive threshold takes its
// default, and the defaults are the conservative ones (see urltest.FailoverPolicy).
type FailoverPolicyOptions struct {
	WidenAfter   int    `json:"widen_after,omitempty"`
	SettleAfter  int    `json:"settle_after,omitempty"`
	RecoverAfter int    `json:"recover_after,omitempty"`
	Tolerance    uint16 `json:"tolerance,omitempty"`
}

// LoadBalanceOutboundOptions configures the loadbalance outbound group.
//
// # What this group is
//
// It distributes NEW flows over its members and keeps each flow on the member it was
// given. It does not bond, stripe or reassemble anything: one flow is one member for
// the flow's whole life, which is what keeps NAT, TLS and application state intact.
//
// # Strategy
//
// The default is round_robin, not the consistent-hashing default that Clash-derived
// clients use. Hashing on the destination sends every flow to the same site to the same
// member, which for a client whose traffic is concentrated on a few sites is the
// opposite of what the group is for. A configuration that wants the hashing behaviour
// states it.
type LoadBalanceOutboundOptions struct {
	Outbounds []string `json:"outbounds" reference:"outbound"`
	// Strategy selects how a member is chosen for a new flow:
	//
	//	round_robin        successive flows go to successive members (default)
	//	consistent_hashing flows to the same destination key keep the same member
	//	sticky_sessions    flows from the same source to the same destination keep the
	//	                   same member for a bounded time
	Strategy string `json:"strategy,omitempty"`
	// URL enables health-aware candidate filtering, using the same measurement the
	// urltest group uses. Empty disables it: with nothing measuring the members,
	// "no health entry" cannot mean "dead", so every member stays a candidate.
	URL string `json:"url,omitempty"`
	// ExpectedStatus restricts which HTTP statuses count as reachable, as in urltest.
	ExpectedStatus string `json:"expected_status,omitempty"`
	// Interval is the health re-check interval. Defaults to three minutes.
	Interval badoption.Duration `json:"interval,omitempty"`
	// Tolerance is accepted but unused for selection: it is a urltest notion of how much
	// slower a node may be and still be preferred, and a balancing group does not rank.
	Tolerance uint16 `json:"tolerance,omitempty"`
	// IdleTimeout stops the health checker after the group has been idle this long.
	IdleTimeout badoption.Duration `json:"idle_timeout,omitempty"`
	// Failover enables the bounded retry and the live-dial failure ledger.
	//
	// # Why this is opt-in and not always-on
	//
	// Before this option existed the group made exactly one dial attempt per flow and never
	// recorded a failure, and an upgrade must not silently change which member carries a
	// flow. Turning the option on adds two observable behaviours: a second dial attempt
	// against one alternate when the first member's own path is provably broken, and the
	// penalty records that retry can accumulate until a member is demoted out of the primary
	// rotation. Both are visible to an operator, so neither may happen unless the
	// configuration asks for them.
	//
	// # What enabling it does not change
	//
	// The chosen member, the strategy and the health filter are untouched in the normal
	// case. A flow whose first dial succeeds makes exactly one attempt, and a success is
	// never second-guessed. round_robin still rotates, consistent_hashing still keeps the
	// bucket space fixed, and sticky_sessions still honours a pin; the retry is a
	// replacement for a dead path, not a second selection policy.
	//
	// # One budget for the whole flow
	//
	// The retry is bounded to ONE alternate for the entire flow, including a nested group's
	// own retry: the budget is per-flow state created by the outermost capability dial and
	// consumed by every nested one, so nesting depth cannot multiply the cost of one outage.
	// The one exception is a nested group that spends that alternate itself and then reports
	// that the attempt failed: the group above reclaims the alternate once and replaces the
	// whole nested member, so the flow makes at most three dial attempts rather than a
	// per-level multiple or a scan of the member list.
	Failover bool `json:"failover,omitempty"`
	// Hidden is the same display-only property as SelectorOutboundOptions.Hidden: the group keeps
	// balancing its flows over the same member set, and only its own group card is omitted.
	Hidden bool `json:"hidden,omitempty"`
}

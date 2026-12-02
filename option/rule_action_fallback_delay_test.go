package option

// `fallback_delay` must accept the form the documentation shows.
//
// # What was wrong
//
// `docs/configuration/shared/dial.md` prints `"fallback_delay": ""` in its structure block — a
// duration string. The field was `uint32`, so that documented form failed to parse while the numeric
// form was read as NANOSECONDS by the consumer (`time.Duration(options.FallbackDelay)` in
// `route/rule/rule_action.go`). A user following the documentation could not use the field, and a
// user guessing the number had no way to learn the unit.
//
// The compat type keeps the numeric meaning exactly as it was and adds the string form.

import (
	"testing"
	"time"

	"github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

func TestFallbackDelayAcceptsBothDocumentedForms(t *testing.T) {
	// The documented form: a duration string.
	var fromString RawRouteOptionsActionOptions
	require.NoError(t, json.Unmarshal([]byte(`{"fallback_delay":"200ms"}`), &fromString))
	require.Equal(t, 200*time.Millisecond, time.Duration(fromString.FallbackDelay),
		"the form the documentation shows must parse")

	// The numeric form, whose meaning must not change: nanoseconds.
	var fromNumber RawRouteOptionsActionOptions
	require.NoError(t, json.Unmarshal([]byte(`{"fallback_delay":200000000}`), &fromNumber))
	require.Equal(t, 200*time.Millisecond, time.Duration(fromNumber.FallbackDelay),
		"a number keeps its existing meaning; changing it here would silently rescale every config")

	// Absent stays absent.
	var absent RawRouteOptionsActionOptions
	require.NoError(t, json.Unmarshal([]byte(`{}`), &absent))
	require.Zero(t, time.Duration(absent.FallbackDelay))

	// Marshal emits the readable form, so a dump of the config is not a bare nanosecond count.
	encoded, err := json.Marshal(RawRouteOptionsActionOptions{FallbackDelay: FallbackDelayCompat(200 * time.Millisecond)})
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"200ms"`, "marshal should round-trip to the documented form")
}

func TestFallbackDelayRejectsOverflow(t *testing.T) {
	var options RawRouteOptionsActionOptions
	// Larger than MaxInt64: a duration cannot represent it, and silently truncating would turn an
	// unrepresentable delay into a small positive one.
	require.Error(t, json.Unmarshal([]byte(`{"fallback_delay":18446744073709551615}`), &options))
}

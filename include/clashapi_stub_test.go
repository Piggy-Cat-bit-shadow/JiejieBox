//go:build !with_clash_api

package include_test

// A3 / A-05 tag-off control.
//
// The release profiles all carry `with_clash_api`, so "the tag is off" is not a shipped
// configuration. The reason it still has to be pinned is the failure mode: `experimental.clash_api`
// is a NORMAL, always-compiled option field (option/experimental.go), so an untagged build decodes
// it perfectly well. The only thing that separates "configured and working" from "configured and
// silently doing nothing" is the constructor registration in include/clashapi_stub.go.
//
// These tests assert the refusal is an explicit STARTUP error naming the tag, not an ignored field:
// the configuration parses, the option tree carries it, and box.New refuses the whole Box.

import (
	"context"
	"testing"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"
	"github.com/stretchr/testify/require"
)

func TestClashAPIWithoutTheBuildTagRefusesToStart(t *testing.T) {
	// An empty object is in the table on purpose: `needClashAPI` is true for a NON-NIL
	// experimental.clash_api even when no field is set, so "I only wrote the key" must not be the way
	// to get a server that never listens.
	for name, clashAPI := range map[string]string{
		"with an external controller": `{"external_controller": "127.0.0.1:19090"}`,
		"empty object":                `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			ctx := include.Context(context.Background())
			config := `{
  "log": {"disabled": true},
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "experimental": {"clash_api": ` + clashAPI + `}
}`
			options, err := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
			require.NoError(t, err, "the field must decode: it is rejected by the constructor, not the parser")
			require.NotNil(t, options.Experimental)
			require.NotNil(t, options.Experimental.ClashAPI,
				"the option tree must carry the configuration; a dropped field would make this a parse-only check")

			instance, err := box.New(box.Options{Context: ctx, Options: options})
			require.Nil(t, instance, "no Box may be returned when its control plane cannot be built")
			require.Error(t, err, "an untagged build must refuse to start with a Clash API configuration")
			require.Contains(t, err.Error(), "clash api is not included in this build",
				"the error must say the feature is absent from the build, got: %v", err)
			require.Contains(t, err.Error(), "with_clash_api",
				"the error must name the build tag that supplies it, got: %v", err)
			require.Contains(t, err.Error(), "create clash-server",
				"the error must name the failing component, got: %v", err)
		})
	}
}

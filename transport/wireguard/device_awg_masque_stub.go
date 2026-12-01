//go:build with_awg

package wireguard

import (
	"strings"

	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
)

// The WireSock-style id/ip/ib masquerade is declarative sugar over the I1
// control-packet (CPS) string: the user names a domain (id), a protocol
// (ip: quic|dns|stun|sip) and a browser (ib: chrome|firefox|curl), and a
// generator renders either a static I1 CPS string or — for the QUIC profile,
// where a static blob would repeat byte for byte on every rekey — a decoy
// datagram generated per handshake and installed on the device through the
// vendored hook device.SetDecoyPacketsFunc (wireguard-go device/device.go:637).
//
// That generator is not part of this port. Nothing in this repository renders
// an I1 from id/ip/ib and nothing installs the per-handshake hook (the vendored
// fork declares device.SetDecoyPacketsFunc at device/device.go:637; this
// repository has no call site), so in the `with_awg` profile these options had
// no implementation at all: the previous version of awgIpcLines asked two
// constant-empty stubs here, got "" back, wrote no i1 and reported no error, so
// a config that set id/ip/ib validated, started and ran with the obfuscation
// the user asked for silently absent. rejectUnsupportedMasquerade turns exactly
// that case into a configuration error; a config that does not set the options
// is untouched.
//
// A future integration replaces this file: it adds the two hooks
//
//	masqueI1I2(option.AmneziaWGOptions) (string, string, error) // static I1 (and I2) CPS string
//	masqueQUICDynamic(option.AmneziaWGOptions) bool             // QUIC profile: per-handshake decoy
//
// back into awgIpcLines, and installs device.SetDecoyPacketsFunc on the device
// it builds.

// masqueradeOptionsSet lists the id/ip/ib options the caller set, in
// configuration order. Empty for every configuration that does not use the
// masquerade.
func masqueradeOptionsSet(o option.AmneziaWGOptions) []string {
	var set []string
	if o.Id != "" {
		set = append(set, "id")
	}
	if o.Ip != "" {
		set = append(set, "ip")
	}
	if o.Ib != "" {
		set = append(set, "ib")
	}
	return set
}

// rejectUnsupportedMasquerade refuses a set id/ip/ib with an error naming the
// options and the build profile.
//
// The alternative — keeping the silent no-op — is the one thing this cannot
// do: id/ip/ib exist to add obfuscation, and a config that asks for
// obfuscation and gets a plain WireGuard handshake is worse than one that
// fails to load, because nothing at run time says so. The check is driven
// entirely by the options, so a config that does not mention them (every
// existing `with_awg` config, the default release profile) takes the same path
// as before.
func rejectUnsupportedMasquerade(o option.AmneziaWGOptions) error {
	set := masqueradeOptionsSet(o)
	if len(set) == 0 {
		return nil
	}
	quoted := make([]string, len(set))
	for index, name := range set {
		quoted[index] = "`" + name + "`"
	}
	listed := strings.Join(quoted, ", ")
	subject := "option " + listed + " is"
	if len(set) > 1 {
		subject = "options " + listed + " are"
	}
	return E.New("amneziawg: ", subject, " set, but the id/ip/ib masquerade is not included in this build profile (with_awg): ",
		"nothing here renders it into an i1 control packet and nothing installs device.SetDecoyPacketsFunc, ",
		"so it would be accepted and silently produce no decoy. Remove ", listed,
		" or write the decoy it would generate as an explicit i1 string")
}

//go:build with_tailscale

package tailssh

// Tests for the SSH environment path that arrived with the tailscale v1.106.1
// tailssh sync: accept_env.go (acceptClientEnv and its helpers), the
// accept-env narrowing check used by policy re-evaluation (conn.go), and the
// filter buildEnvironment applies to the client's requested variables.
//
// The rules are not cosmetic. A forwarded variable can execute code in the
// spawned shell (LD_*, BASH_ENV, GLOBIGNORE), and a forwarded USER/HOME/SHELL/PATH
// overrides the identity the server just resolved from the tailnet policy. The
// tests therefore pin both the allow side (a matching AcceptEnv pattern, the
// always-on TERM/LANG/LC_ class) and the deny side (dangerous, forbidden,
// identity-carrying, malformed).

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAcceptClientEnvAcceptsMatchingPatterns(t *testing.T) {
	acceptEnv := []string{"FOO", "BAR*", "BAZ_?X"}
	testCases := []struct {
		pair   string
		accept bool
		reason string
	}{
		{"FOO=value", true, "an exact pattern matches"},
		{"FOO=", true, "an empty value is still a well-formed assignment"},
		{"BAR=value", true, "a trailing star matches the empty suffix"},
		{"BARBAZ=value", true, "a trailing star matches any suffix"},
		{"BAZ_1X=value", true, "? matches exactly one character"},
		{"BAZ_X=value", false, "? must consume one character"},
		{"BAZ_12X=value", false, "? must consume exactly one character"},
		{"NOPE=value", false, "no pattern matches"},
		{"FOO", false, "a pair without = is not an assignment"},
		{"=value", false, "an empty name is refused"},
		{"FOO=BAR=merged", true, "only the first = separates name and value"},
	}
	for _, testCase := range testCases {
		require.Equal(t, testCase.accept, acceptClientEnv(testCase.pair, acceptEnv),
			"%s: %q", testCase.reason, testCase.pair)
	}
}

func TestAcceptClientEnvAcceptsTheAlwaysOnClass(t *testing.T) {
	// TERM/LANG/LC_* are accepted without an AcceptEnv pattern, but only when the
	// value cannot reach outside the environment (no slash, no leading dash).
	var acceptEnv []string
	require.True(t, acceptClientEnv("TERM=xterm-256color", acceptEnv))
	require.False(t, acceptClientEnv("TERM=/tmp/evil", acceptEnv),
		"a TERM that looks like a path must be refused")
	require.True(t, acceptClientEnv("LANG=zh_CN.UTF-8", acceptEnv))
	require.False(t, acceptClientEnv("LANG=/tmp/evil", acceptEnv))
	require.False(t, acceptClientEnv("LANG=-oops", acceptEnv),
		"a leading dash could be parsed as an option by a child program")
	require.True(t, acceptClientEnv("LC_ALL=zh_CN.UTF-8", acceptEnv))
	require.False(t, acceptClientEnv("LC_ALL=-oops", acceptEnv))
}

func TestAcceptClientEnvRefusesDangerousVariables(t *testing.T) {
	// Even a catch-all AcceptEnv must not forward these: they choose code that the
	// shell loads, so forwarding them is code execution in the target user's shell.
	acceptEnv := []string{"*"}
	for _, name := range []string{
		"LD_PRELOAD", "LD_LIBRARY_PATH", "DYLD_INSERT_LIBRARIES", "DYLD_LIBRARY_PATH",
		"GOTRACEBACK", "GCONV_PATH", "LOCPATH", "NLSPATH", "HOSTALIASES", "RES_OPTIONS",
		"GLIBC_TUNABLES", "IFS", "ENV", "BASH_ENV", "SHELLOPTS", "BASHOPTS", "PS4", "GLOBIGNORE",
	} {
		require.False(t, acceptClientEnv(name+"=value", acceptEnv),
			"%s must never be forwarded, even under a * pattern", name)
	}
	// The check is case-insensitive: the loader treats ld_preload and LD_PRELOAD
	// alike, so a case-sensitive filter would be a bypass on some platforms.
	require.False(t, acceptClientEnv("ld_preload=value", acceptEnv))
	require.False(t, acceptClientEnv("Bash_Env=value", acceptEnv))
}

func TestAcceptClientEnvRefusesIdentityVariables(t *testing.T) {
	// buildEnvironment sets these from the resolved local user; a forwarded
	// duplicate would win at execve time and redirect the shell or its command
	// lookup to a client-chosen value.
	acceptEnv := []string{"*"}
	for _, name := range []string{"USER", "LOGNAME", "HOME", "SHELL", "PATH"} {
		require.False(t, acceptClientEnv(name+"=/tmp/evil", acceptEnv),
			"%s must be set from the resolved local user, not forwarded", name)
	}
}

func TestAcceptClientEnvRefusesMalformedNames(t *testing.T) {
	acceptEnv := []string{"*"}
	require.False(t, acceptClientEnv("A B=value", acceptEnv), "space is not allowed in a name")
	require.True(t, acceptClientEnv("A=B=C", acceptEnv), "control: a normal name is accepted")
	require.False(t, acceptClientEnv("A=B\x00C", acceptEnv), "NUL can truncate the value in C consumers")
	require.False(t, acceptClientEnv("A=B\x00", acceptEnv))
	require.False(t, acceptClientEnv(strings.Repeat("A", maxAcceptEnvNameLen+1)+"=value", acceptEnv),
		"a name longer than %d bytes is refused", maxAcceptEnvNameLen)
	require.True(t, acceptClientEnv(strings.Repeat("A", maxAcceptEnvNameLen)+"=value", acceptEnv),
		"the limit itself must be accepted")
}

func TestMatchAcceptEnvPattern(t *testing.T) {
	testCases := []struct {
		pattern string
		target  string
		matches bool
	}{
		{"*", "anything", true},
		{"*", "", true},
		{"", "", true},
		{"", "x", false},
		{"A*B", "AxxB", true},
		{"A*B", "AB", true},
		{"A*B", "AxxC", false},
		{"A*B", "B", false},
		{"*A*B*", "xAyBz", true},
		{"*A*B*", "xByAz", false},
		{"A?C", "ABC", true},
		{"A?C", "AC", false},
		{"A?C", "ABBC", false},
		{"ABC", "abc", false},
	}
	for _, testCase := range testCases {
		require.Equal(t, testCase.matches, matchAcceptEnvPattern(testCase.pattern, testCase.target),
			"pattern %q against %q", testCase.pattern, testCase.target)
	}
}

// TestAcceptEnvNarrowed covers the re-evaluation rule: a live session is revoked
// when the new policy would no longer forward a variable the session was granted.
func TestAcceptEnvNarrowed(t *testing.T) {
	require.False(t, acceptEnvNarrowed(nil, nil))
	require.False(t, acceptEnvNarrowed([]string{"FOO"}, []string{"FOO"}))
	require.False(t, acceptEnvNarrowed([]string{"FOO"}, []string{"FOO", "BAR"}),
		"adding patterns broadens, it does not narrow")
	require.False(t, acceptEnvNarrowed([]string{"FOO"}, []string{"F*"}),
		"a fresh pattern that still matches the old name covers it")
	require.False(t, acceptEnvNarrowed([]string{"FOO"}, []string{"*"}))
	require.True(t, acceptEnvNarrowed([]string{"FOO"}, nil),
		"removing every pattern narrows")
	require.True(t, acceptEnvNarrowed([]string{"FOO"}, []string{"BAR"}))
	require.True(t, acceptEnvNarrowed([]string{"FOO*"}, []string{"FOO"}),
		"a wildcard grant cannot be replaced by a narrower literal")
	require.True(t, acceptEnvNarrowed([]string{"FOO"}, []string{"FOO?"}))
}

// TestAcceptedClientEnvironmentFiltersTheClientRequest is the environment-passing
// half: the variables the client asked for reach the shell only through the
// acceptEnv decision, TERM is not duplicated when a PTY is present, and the
// authoritative identity variables are never taken from the client.
func TestAcceptedClientEnvironmentFiltersTheClientRequest(t *testing.T) {
	clientEnvironment := []string{
		"FOO=forwarded",
		"BAR=not-requested",
		"TERM=xterm-client",
		"LANG=zh_CN.UTF-8",
		"PATH=/tmp/evil",
		"LD_PRELOAD=/tmp/evil.so",
		"BASH_ENV=/tmp/evil.sh",
	}

	accepted := acceptedClientEnvironment(clientEnvironment, []string{"FOO"}, true)
	require.Equal(t, []string{"FOO=forwarded", "LANG=zh_CN.UTF-8"}, accepted,
		"only the accepted pattern and the always-on class may pass; TERM comes from the PTY request")

	accepted = acceptedClientEnvironment(clientEnvironment, []string{"FOO"}, false)
	require.Equal(t, []string{"FOO=forwarded", "TERM=xterm-client", "LANG=zh_CN.UTF-8"}, accepted,
		"without a PTY the client's TERM is the only one there is")

	accepted = acceptedClientEnvironment(clientEnvironment, nil, true)
	require.Equal(t, []string{"LANG=zh_CN.UTF-8"}, accepted,
		"with no AcceptEnv patterns only the always-on class passes, and the capability gate "+
			"clears the patterns before this call")
}

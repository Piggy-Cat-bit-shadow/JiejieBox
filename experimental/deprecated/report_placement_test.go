package deprecated

// Where the deprecation note is REPORTED is part of the fix, not an implementation detail.
//
// The 0.1.60 Android incident: a remote outbound provider without `http_client` resolves to the
// shared default transport, and the note for that transport was reported from the transport's own
// initializer. A note is a modal warning in the client, so every subscription-based profile showed
// "Deprecated Warning" on every start while naming remote rule-sets - a shape the profile did not
// use and could not change, because an outbound provider has no per-provider `http_client` field to
// migrate to.
//
// The report now sits next to the consumer the note is about (`route/rule/rule_set_remote.go`). Two
// properties have to hold, and neither is observable from the transport:
//
//	1. Report forwards the note to the manager installed in the context, and does nothing when there
//	   is no manager (the CLI and the tests run without one);
//	2. the implicit-default-http-client note is reported by the RULE-SET download that uses the
//	   shared transport, and NOT by the transport initializer - the exact inversion that produced the
//	   modal warning for profiles that never touch remote rule-sets.
//
// The second one is a source-level assertion on purpose. The defect lived in the placement of one
// call, the two files are the complete statement of that placement, and a behavioural fixture would
// have to build a router, a provider manager and a rule-set download to observe the same line. A
// tripwire on the pair of files fails with the reason, on the line, instead of on a missing mock.

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

type recordingManager struct {
	notes []Note
}

func (m *recordingManager) ReportDeprecated(feature Note) {
	m.notes = append(m.notes, feature)
}

func TestReportForwardsToTheManagerInTheContext(t *testing.T) {
	manager := &recordingManager{}
	ctx := service.ContextWith[Manager](context.Background(), manager)

	Report(ctx, OptionImplicitDefaultHTTPClient)

	require.Len(t, manager.notes, 1, "the note must reach the manager installed in the context")
	require.Equal(t, OptionImplicitDefaultHTTPClient.Name, manager.notes[0].Name)
}

func TestReportWithoutAManagerIsSilent(t *testing.T) {
	// The daemon tests and the CLI run without a manager. A nil lookup must be a no-op, not a panic:
	// `Report` is called from code paths that also run in those hosts.
	require.NotPanics(t, func() {
		Report(context.Background(), OptionImplicitDefaultHTTPClient)
	})
}

// repositoryFile reads a file from the module root, computed from this test file's location, so the
// assertion does not depend on the process working directory.
func repositoryFile(t *testing.T, relative string) string {
	t.Helper()
	_, currentFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	root := filepath.Dir(filepath.Dir(filepath.Dir(currentFile)))
	content, err := os.ReadFile(filepath.Join(root, relative))
	require.NoError(t, err, "cannot read %s", relative)
	return string(content)
}

// stripLineComments removes `//` comments so a mention of the symbol in prose cannot satisfy or
// violate the placement rule. A package comment describing the incident names the same constant, and
// a tripwire that read comments would turn documentation into a failure.
func stripLineComments(source string) string {
	var builder strings.Builder
	for _, line := range strings.Split(source, "\n") {
		if index := strings.Index(line, "//"); index >= 0 {
			line = line[:index]
		}
		builder.WriteString(line)
		builder.WriteString("\n")
	}
	return builder.String()
}

func TestTheImplicitHTTPClientNoteIsReportedByItsConsumerNotTheTransport(t *testing.T) {
	// Whitespace-tolerant: renaming the receiver or wrapping the call should not fail the check, but
	// reporting the note from a different file must.
	report := regexp.MustCompile(`deprecated\.Report\([^)]*deprecated\.OptionImplicitDefaultHTTPClient\)`)

	consumer := stripLineComments(repositoryFile(t, filepath.Join("route", "rule", "rule_set_remote.go")))
	require.Regexp(t, report, consumer,
		"the rule-set download is the consumer the note describes; it must be the one reporting it")

	// box.go builds the shared default transport. Reporting there makes every profile that resolves
	// that transport show the warning, whether or not it uses the deprecated shape - the incident.
	initializer := stripLineComments(repositoryFile(t, "box.go"))
	// `require.False` rather than `require.NotContains`: the container is a 30 KB source file, and a
	// failed assertion would print all of it.
	require.False(t, strings.Contains(initializer, "deprecated.OptionImplicitDefaultHTTPClient"),
		"the note must not be reported from the transport initializer: that is what made unrelated "+
			"profiles show a modal warning on every start")
}

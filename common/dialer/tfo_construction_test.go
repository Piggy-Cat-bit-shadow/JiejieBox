package dialer

// WP-TFO (S05) - the TFO dialer must be constructed in exactly one place.
//
// # Why a test and not a grep in a report
//
// The acceptance for this row is "grep every tfo.Dialer construction site and confirm nobody built a
// self-made bypass". That grep is a fact about ONE revision: it cannot fail later. The bypass this
// guards against is not exotic - a new dial path that wants "just TCP" constructs its own
// tfo.Dialer{}, and from then on TCP Fast Open is disabled (or enabled) on that path independently of
// the option the user set, with no code review trigger and no failing test.
//
// So the invariant is pinned as a test: the SET of files that construct a tfo.Dialer is asserted, not
// listed. A new construction site fails this test and the author has to say which list it belongs to
// - production (extend productionTFOConstructors, and explain why the single entry point cannot serve
// it) or a test fixture (extend fixtureTFOConstructors).
//
// The sanctioned shape is:
//
//	common/dialer/default.go        the two family dialers built from the SAME options.TCPFastOpen
//	common/dialer/netns_device_linux_test.go  a Linux-only test fixture that disables TFO on purpose
//
// and every dial that wants the option honoured goes through DialSlowContext, which is the only place
// that reads dialer.DisableTFO.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// productionTFOConstructors are the non-test files allowed to build a tfo.Dialer.
var productionTFOConstructors = []string{
	"common/dialer/default.go",
}

// fixtureTFOConstructors are the test files allowed to build a tfo.Dialer.
var fixtureTFOConstructors = []string{
	"common/dialer/netns_device_linux_test.go",
	// Disables TFO so the strategy-publication race test only exercises the
	// socket-control EPERM fallback, not TFO's own dial path.
	"common/dialer/round23_strategy_race_test.go",
}

// moduleRootFromThisFile walks up from this source file to the directory holding go.mod. It uses the
// file's own path rather than the process working directory because a test may be started from any
// package directory by `go test ./...`.
func moduleRootFromThisFile(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok, "the test cannot locate its own source file")
	directory := filepath.Dir(file)
	for {
		if _, statErr := os.Stat(filepath.Join(directory, "go.mod")); statErr == nil {
			return directory
		}
		parent := filepath.Dir(directory)
		require.NotEqual(t, directory, parent, "walked past the module root without finding go.mod")
		directory = parent
	}
}

// tfoDialerConstruction is one `tfo.Dialer{...}` literal, reported with enough context to review it.
type tfoDialerConstruction struct {
	File string
	Line int
	// Text is the literal's own source text, so a failure names the construction rather than only
	// the file it is in.
	Text string
}

// findTFOConstructors walks every Go file under root and collects composite literals of type
// tfo.Dialer. It parses without resolving imports: the question is syntactic ("does this file build
// the type"), and resolution would make the test depend on the build tags of the current platform -
// the Linux fixture must be found while running on Windows.
func findTFOConstructors(t *testing.T, root string) []tfoDialerConstruction {
	t.Helper()
	var found []tfoDialerConstruction
	fileSet := token.NewFileSet()
	walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "vendor", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".go") {
			return nil
		}
		source, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		parsed, parseErr := parser.ParseFile(fileSet, path, source, parser.SkipObjectResolution)
		if parseErr != nil {
			// A file this tree cannot parse is not a TFO finding; failing the whole guard on it
			// would make the test the arbiter of unrelated syntax.
			return nil
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			literal, isLiteral := node.(*ast.CompositeLit)
			if !isLiteral {
				return true
			}
			selector, isSelector := literal.Type.(*ast.SelectorExpr)
			if !isSelector {
				return true
			}
			packageName, isIdent := selector.X.(*ast.Ident)
			if !isIdent || packageName.Name != "tfo" || selector.Sel.Name != "Dialer" {
				return true
			}
			relative, relativeErr := filepath.Rel(root, path)
			if relativeErr != nil {
				relative = path
			}
			position := fileSet.Position(literal.Pos())
			text := ""
			if position.Offset >= 0 && position.Offset < len(source) {
				end := fileSet.Position(literal.End()).Offset
				if end > len(source) {
					end = len(source)
				}
				text = strings.Join(strings.Fields(string(source[position.Offset:end])), " ")
			}
			found = append(found, tfoDialerConstruction{
				File: filepath.ToSlash(relative),
				Line: position.Line,
				Text: text,
			})
			return true
		})
		return nil
	})
	require.NoError(t, walkErr, "the guard must be able to walk the module")
	sort.Slice(found, func(left, right int) bool {
		if found[left].File != found[right].File {
			return found[left].File < found[right].File
		}
		return found[left].Line < found[right].Line
	})
	return found
}

func TestTheTFODialerIsConstructedOnlyWhereTheOptionIsApplied(t *testing.T) {
	root := moduleRootFromThisFile(t)
	constructors := findTFOConstructors(t, root)

	files := make([]string, 0, len(constructors))
	details := make([]string, 0, len(constructors))
	for _, constructor := range constructors {
		files = append(files, constructor.File)
		details = append(details, constructor.File+":"+strconv.Itoa(constructor.Line)+"  "+constructor.Text)
	}
	sort.Strings(files)
	unique := make([]string, 0, len(files))
	for _, file := range files {
		if len(unique) == 0 || unique[len(unique)-1] != file {
			unique = append(unique, file)
		}
	}

	// The grep half of the acceptance, asserted instead of merely reported: a tfo.Dialer built
	// anywhere else is a dial path that decided the TFO option for itself.
	allowed := make([]string, 0, len(productionTFOConstructors)+len(fixtureTFOConstructors))
	allowed = append(allowed, productionTFOConstructors...)
	allowed = append(allowed, fixtureTFOConstructors...)
	sort.Strings(allowed)
	require.Equal(t, allowed, unique,
		"a tfo.Dialer must be built only where options.TCPFastOpen is read; found:\n  %s",
		strings.Join(details, "\n  "))

	// The production file must build BOTH families from the SAME option: one of them silently
	// missing the option was the shape of an earlier drift, and a construction site count of two is
	// not by itself that statement.
	productionCount := 0
	for _, constructor := range constructors {
		if constructor.File == "common/dialer/default.go" {
			productionCount++
			require.Contains(t, constructor.Text, "DisableTFO: !options.TCPFastOpen",
				"the production TFO dialer must take the user's option verbatim; got: "+constructor.Text)
		}
	}
	require.Equal(t, 2, productionCount,
		"exactly the two family dialers are built, and both from options.TCPFastOpen")
}

// TestTheTFOOptionIsReadInOnePlace pins the other half: the option may only be consulted by the
// dial entry point, so a dial path cannot branch on DisableTFO itself and skip the slow-open handle.
func TestTheTFOOptionIsReadInOnePlace(t *testing.T) {
	root := moduleRootFromThisFile(t)
	readers := make(map[string][]int)
	fileSet := token.NewFileSet()
	walkErr := filepath.WalkDir(filepath.Join(root, "common", "dialer"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			return err
		}
		source, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		parsed, parseErr := parser.ParseFile(fileSet, path, source, parser.SkipObjectResolution)
		if parseErr != nil {
			return nil
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			selector, isSelector := node.(*ast.SelectorExpr)
			if !isSelector || selector.Sel.Name != "DisableTFO" {
				return true
			}
			relative, relativeErr := filepath.Rel(root, path)
			if relativeErr != nil {
				relative = path
			}
			readers[filepath.ToSlash(relative)] = append(readers[filepath.ToSlash(relative)], fileSet.Position(selector.Pos()).Line)
			return true
		})
		return nil
	})
	require.NoError(t, walkErr)

	// tfo.go is the entry point that reads it; no other production file in this package may.
	for file, lines := range readers {
		switch file {
		case "common/dialer/tfo.go":
			require.NotEmpty(t, lines)
		default:
			t.Fatalf("%s:%v reads DisableTFO outside the dial entry point; the option must be read once, "+
				"by DialSlowContext, or a dial path can disagree with it", file, lines)
		}
	}
	require.Contains(t, readers, "common/dialer/tfo.go",
		"DialSlowContext is the single reader of the option, and it has to exist")
}

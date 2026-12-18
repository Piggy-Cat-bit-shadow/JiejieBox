package option

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	singjson "github.com/sagernet/sing/common/json"
)

// TestTunFileDescriptorOptionIsAccepted is the positive case the R2 plan asks for: a configuration
// that hands sing-box an already-open TUN descriptor parses, and the value survives the round trip.
//
// The option is a fork-retained feature: upstream added it in bbfdc9d5c and removed it again in
// c66fab8d, this fork keeps it, and the documentation and schema must describe the same field.
func TestTunFileDescriptorOptionIsAccepted(t *testing.T) {
	// The example the documentation shows: a descriptor and a stack, and nothing
	// that would conflict with it. interface_name, netns, auto_route,
	// auto_redirect and multi_queue are conflicts inside the inbound, so a "valid"
	// positive case must not carry them.
	const configuration = `{
		"type": "tun",
		"tag": "tun-in",
		"file_descriptor": 3,
		"stack": "system"
	}`
	var options TunInboundOptions
	err := singjson.Unmarshal([]byte(configuration), &options)
	if err != nil {
		t.Fatal("a file_descriptor configuration must parse: ", err)
	}
	if options.FileDescriptor != 3 {
		t.Fatalf("file_descriptor = %d, want 3", options.FileDescriptor)
	}
	if options.InterfaceName != "" {
		t.Fatalf("interface_name = %q, want empty: it conflicts with file_descriptor", options.InterfaceName)
	}
}

// TestTunFileDescriptorIsDocumentedAndInSchema pins the three places that have to agree: the option
// struct tag, the generated schema, and the field documentation of both languages.
func TestTunFileDescriptorIsDocumentedAndInSchema(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repositoryRoot := filepath.Dir(root)

	schema, err := os.ReadFile(filepath.Join(repositoryRoot, "docs", "schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schemaDocument map[string]any
	err = json.Unmarshal(schema, &schemaDocument)
	if err != nil {
		t.Fatal("docs/schema.json is not valid JSON: ", err)
	}
	if !containsKey(schemaDocument, "file_descriptor") {
		t.Fatal("docs/schema.json does not describe file_descriptor; regenerate it with the schema generator")
	}

	for _, name := range []string{"tun.md", "tun.zh.md"} {
		path := filepath.Join(repositoryRoot, "docs", "configuration", "inbound", name)
		document, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			// Upstream's documentation migration moved the option pages out of this repository.
			// The schema is still the tracked contract that has to describe the field.
			t.Logf("%s is no longer in this repository after the upstream docs migration; schema already checked", name)
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if !containsHeading(string(document), "#### file_descriptor") {
			t.Fatalf("%s has no file_descriptor section, while the navigation links to one", name)
		}
	}
}

func containsKey(node any, key string) bool {
	switch typed := node.(type) {
	case map[string]any:
		if _, found := typed[key]; found {
			return true
		}
		for _, value := range typed {
			if containsKey(value, key) {
				return true
			}
		}
	case []any:
		for _, value := range typed {
			if containsKey(value, key) {
				return true
			}
		}
	}
	return false
}

func containsHeading(document string, heading string) bool {
	for _, line := range splitLines(document) {
		if line == heading {
			return true
		}
	}
	return false
}

func splitLines(document string) []string {
	var lines []string
	start := 0
	for index := 0; index < len(document); index++ {
		if document[index] != '\n' {
			continue
		}
		line := document[start:index]
		if length := len(line); length > 0 && line[length-1] == '\r' {
			line = line[:length-1]
		}
		lines = append(lines, line)
		start = index + 1
	}
	lines = append(lines, document[start:])
	return lines
}

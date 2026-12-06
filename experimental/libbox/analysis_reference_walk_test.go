package libbox

// NEW-OB-01 — the reference walk was made type-planned instead of instance-wise.
//
// # What changed and why this file exists
//
// The walk used to re-read struct tags and re-join a path string for EVERY field of EVERY instance,
// which is why `AnalyzeConfig` cost more than `CheckConfig` on the same document (profile:
// `W2-回传/W2-OPT/NEW-OB-01-基线与热点.md` — 41% of the analysis was `walkReferenceFields`, 33% of it
// flat, plus ~10% joining paths nothing would use).
//
// The optimisation is allowed to change HOW the walk finds references, never WHICH references it
// finds. That is what these tests pin:
//
//  1. `TestTheOptimisedWalkMatchesTheInstanceWiseWalk` keeps a verbatim copy of the OLD algorithm as
//     an oracle and compares the two on real documents: the object-graph fixture, a document with no
//     references at all, a document exercising every reference shape, and the three benchmark
//     corpora. Same order, same paths, same kinds.
//  2. `TestTheReferencePlanPrunesOnlyWhatCannotHoldAReference` pins the pruning fact itself.
//  3. `TestTheReferencePlanKeepsTheWalkRules` pins the three rules a type-level plan could plausibly
//     get wrong: `json:"-"` bodies, anonymous fields, and the depth bound.
//
// A pruning bug is silent — the analysis just reports fewer references — so the oracle comparison is
// the load-bearing guard, and the structural tests exist to say WHY pruning is safe.

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// The oracle: the instance-wise walk exactly as it was before the optimisation.
// ---------------------------------------------------------------------------

func walkReferenceFieldsOracle(prefix string, value reflect.Value, fields *[]referenceField, depth int) {
	if depth > maxReferenceWalkDepth || !value.IsValid() {
		return
	}
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		if value.IsNil() {
			return
		}
		walkReferenceFieldsOracle(prefix, value.Elem(), fields, depth+1)
	case reflect.Slice, reflect.Array:
		if value.Kind() == reflect.Slice && value.IsNil() {
			return
		}
		for index := 0; index < value.Len(); index++ {
			walkReferenceFieldsOracle(prefix+"["+strconv.Itoa(index)+"]", value.Index(index), fields, depth+1)
		}
	case reflect.Struct:
		valueType := value.Type()
		for index := 0; index < value.NumField(); index++ {
			field := valueType.Field(index)
			if field.PkgPath != "" {
				continue
			}
			fieldValue := value.Field(index)
			fieldPath := prefix
			if !field.Anonymous {
				name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
				if name == "-" {
					walkReferenceFieldsOracle(prefix, fieldValue, fields, depth+1)
					continue
				}
				if name == "" {
					name = field.Name
				}
				fieldPath = joinReferencePathOracle(prefix, name)
			}
			if referenceKind := field.Tag.Get("reference"); referenceKind != "" {
				appendReferenceTagsOracle(fieldPath, referenceKind, fieldValue, fields)
				continue
			}
			walkReferenceFieldsOracle(fieldPath, fieldValue, fields, depth+1)
		}
	}
}

func appendReferenceTagsOracle(path string, kind string, value reflect.Value, fields *[]referenceField) {
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		if value.IsNil() {
			return
		}
		appendReferenceTagsOracle(path, kind, value.Elem(), fields)
	case reflect.String:
		if tag := value.String(); tag != "" {
			*fields = append(*fields, referenceField{path: path, kind: kind, tag: tag})
		}
	case reflect.Slice, reflect.Array:
		for index := 0; index < value.Len(); index++ {
			appendReferenceTagsOracle(path+"["+strconv.Itoa(index)+"]", kind, value.Index(index), fields)
		}
	}
}

func joinReferencePathOracle(prefix string, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

// ---------------------------------------------------------------------------
// 1. The oracle comparison.
// ---------------------------------------------------------------------------

type referenceFieldList []referenceField

func (list referenceFieldList) project() []string {
	projected := make([]string, 0, len(list))
	for _, field := range list {
		projected = append(projected, field.path+"|"+field.kind+"|"+field.tag)
	}
	return projected
}

func instanceWiseReferences(t *testing.T, configContent string) (referenceFieldList, referenceFieldList) {
	t.Helper()
	options, err := parseConfig(baseContext(nil), configContent)
	require.NoError(t, err)
	var oracle []referenceField
	walkReferenceFieldsOracle("", reflect.ValueOf(&options), &oracle, 0)
	return referenceFieldList(collectDocumentReferences(&options)), referenceFieldList(oracle)
}

func TestTheOptimisedWalkMatchesTheInstanceWiseWalk(t *testing.T) {
	documents := map[string]string{
		"object-graph fixture": objectGraphConfig,
		"no references at all": `{"log":{"level":"warn"},"inbounds":[{"type":"socks","tag":"in"}],` +
			`"outbounds":[{"type":"direct","tag":"a"}]}`,
		"every reference shape": `{
		  "outbounds": [
		    {"type": "direct", "tag": "a"},
		    {"type": "direct", "tag": "b", "detour": "a", "domain_resolver": {"server": "dns"}},
		    {"type": "selector", "tag": "g", "outbounds": ["a", "b"]}
		  ],
		  "dns": {"servers": [{"type": "local", "tag": "dns"}]},
		  "route": {"final": "g", "rules": [{"domain": ["x.example"], "action": "resolve", "server": "dns"}]}
		}`,
	}
	for _, corpus := range append(append([]analysisBenchCorpus{}, analysisBenchCorpora...), analysisBenchRatioCorpus) {
		documents["benchmark corpus "+corpus.name] = buildAnalysisBenchConfig(corpus)
	}
	for name, document := range documents {
		t.Run(name, func(t *testing.T) {
			optimised, oracle := instanceWiseReferences(t, document)
			require.Equal(t, oracle.project(), optimised.project(),
				"the planned walk must project the same references, in the same order, as the instance-wise one")
		})
	}
}

// ---------------------------------------------------------------------------
// 2. The pruning fact.
// ---------------------------------------------------------------------------

type referenceFreeBody struct {
	Name   string   `json:"name"`
	Values []int    `json:"values"`
	Inner  struct{} `json:"inner"`
}

type referenceHoldingBody struct {
	Ref string `json:"ref" reference:"outbound"`
}

type referenceFreeHolder struct {
	Body referenceFreeBody `json:"body"`
}

type referenceHoldingHolder struct {
	Body referenceHoldingBody `json:"body"`
}

type interfaceHolder struct {
	Anything any `json:"anything"`
}

type parentOfPruneableChild struct {
	Child referenceFreeHolder `json:"child"`
}

func TestTheReferencePlanPrunesOnlyWhatCannotHoldAReference(t *testing.T) {
	require.False(t, referenceWalkPlanFor(reflect.TypeOf(referenceFreeHolder{})).mayContainReference,
		"a type whose whole subtree declares no reference must be skipped")
	require.False(t, referenceWalkPlanFor(reflect.TypeOf(parentOfPruneableChild{})).mayContainReference,
		"the fact has to propagate upwards, otherwise the parent still walks the child")
	require.True(t, referenceWalkPlanFor(reflect.TypeOf(referenceHoldingHolder{})).mayContainReference,
		"a type that reaches a reference tag must be walked")
	require.True(t, referenceWalkPlanFor(reflect.TypeOf(interfaceHolder{})).mayContainReference,
		"an interface can hold any type, so it must never be pruned")

	require.Empty(t, walkSynthetic(referenceFreeHolder{}),
		"the pruned walk finds nothing, which is the point of pruning it")

	kept := walkSynthetic(referenceHoldingHolder{Body: referenceHoldingBody{Ref: "a"}})
	require.Len(t, kept, 1)
	require.Equal(t, "body.ref", kept[0].path)
	require.Equal(t, objectKindOutbound, kept[0].kind)
}

// ---------------------------------------------------------------------------
// 3. The walk rules a type-level plan could get wrong.
// ---------------------------------------------------------------------------

type dashedBody struct {
	Ref string `json:"ref" reference:"outbound"`
}

type dashedHolder struct {
	Body dashedBody `json:"-"`
}

// The embedded types are exported on purpose: an anonymous field's name is its type's name, and an
// unexported one would be skipped as "not part of the document", which is a different rule.
type WalkRuleAnonymousInner struct {
	Ref string `json:"ref" reference:"outbound"`
}

type walkRuleAnonymousHolder struct {
	WalkRuleAnonymousInner
}

type WalkRuleTaggedValue string

type walkRuleTaggedHolder struct {
	WalkRuleTaggedValue `reference:"outbound"`
}

type deepNode struct {
	Next *deepNode `json:"next"`
	Ref  string    `json:"ref" reference:"outbound"`
}

func walkSynthetic(value any) []referenceField {
	var fields []referenceField
	walkReferenceFields(nil, reflect.ValueOf(value), &fields, 0)
	return fields
}

func walkSyntheticOracle(value any) []referenceField {
	var fields []referenceField
	walkReferenceFieldsOracle("", reflect.ValueOf(value), &fields, 0)
	return fields
}

func TestTheReferencePlanKeepsTheWalkRules(t *testing.T) {
	t.Run("a json:- body is walked at the owner path and its tag is not honoured", func(t *testing.T) {
		// The old walk recursed into a `json:"-"` field and never looked at that field's own
		// `reference` tag; the reference INSIDE the body is still found, at the owner's path.
		value := dashedHolder{Body: dashedBody{Ref: "a"}}
		optimised := walkSynthetic(value)
		require.Equal(t, walkSyntheticOracle(value), optimised)
		require.Len(t, optimised, 1)
		require.Equal(t, "ref", optimised[0].path, "the dashed field must not contribute a path segment")
	})

	t.Run("an anonymous field keeps the owner path", func(t *testing.T) {
		value := walkRuleAnonymousHolder{WalkRuleAnonymousInner{Ref: "a"}}
		optimised := walkSynthetic(value)
		require.Equal(t, walkSyntheticOracle(value), optimised)
		require.Len(t, optimised, 1)
		require.Equal(t, "ref", optimised[0].path, "an embedded field's name is not part of the document path")
	})

	t.Run("an anonymous field's own reference tag is honoured at the owner path", func(t *testing.T) {
		value := walkRuleTaggedHolder{WalkRuleTaggedValue("a")}
		optimised := walkSynthetic(value)
		require.Equal(t, walkSyntheticOracle(value), optimised)
		require.Len(t, optimised, 1)
		require.Equal(t, "", optimised[0].path)
		require.Equal(t, objectKindOutbound, optimised[0].kind)
	})

	t.Run("the depth bound still truncates", func(t *testing.T) {
		root := &deepNode{Ref: "depth-0"}
		deepest := root
		for index := 1; index < maxReferenceWalkDepth+8; index++ {
			next := &deepNode{Ref: "depth-" + strconv.Itoa(index)}
			deepest.Next = next
			deepest = next
		}
		optimised := walkSynthetic(root)
		require.Equal(t, walkSyntheticOracle(root), optimised,
			"both walks must stop at the same depth, not merely at the same count")
		require.Less(t, len(optimised), maxReferenceWalkDepth+8,
			"the walk must stop: a chain deeper than the bound cannot be fully reported")
	})
}

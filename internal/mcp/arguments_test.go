package mcp

import (
	"strings"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

func TestAnObjectWithoutPropertiesTakesAnyFields(t *testing.T) {
	parse := func(text string) any {
		t.Helper()
		v, err := ojson.Loads([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	free := parse(`{"type": "object"}`).(jsonval.Dict)
	model := parse(`{"services": [{"id": "srv", "procs": []}], "commit": "abc1234"}`)
	if err := CheckArguments(model, free, "arguments.units"); err != nil {
		t.Fatalf("a model was refused: %v", err)
	}
	if err := CheckArguments("a model", free, "arguments.units"); err == nil {
		t.Fatal("a text passed as an object")
	}
	if err := CheckArguments(parse(`[1, "a", {}]`), parse(`{"type": "array"}`).(jsonval.Dict), "arguments.list"); err != nil {
		t.Fatalf("an array without items was refused: %v", err)
	}
	closed := parse(`{"type": "object", "properties": {"a": {"type": "string"}}, "required": ["a"],
		"additionalProperties": false}`).(jsonval.Dict)
	if err := CheckArguments(parse(`{"a": "x", "b": 1}`), closed, "arguments"); err == nil ||
		!strings.Contains(err.Error(), "unknown property b") {
		t.Fatalf("an unknown property passed: %v", err)
	}
	if err := CheckArguments(parse(`{}`), closed, "arguments"); err == nil || !strings.Contains(err.Error(), "missing a") {
		t.Fatalf("a missing property passed: %v", err)
	}
	typed := parse(`{"type": "array", "items": {"type": "string"}}`).(jsonval.Dict)
	if err := CheckArguments(parse(`["a", 1]`), typed, "arguments.anchors"); err == nil ||
		!strings.Contains(err.Error(), "arguments.anchors[1]") {
		t.Fatalf("an item of another type passed: %v", err)
	}
}

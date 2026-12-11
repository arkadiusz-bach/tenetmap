package store

// The two states of an element of a model. Its life state says whether the thing exists: an idea, planned, being
// built, live or retired; it is written in the model (life) and changes through a draft. Its verification state says
// how far the description was checked against the code; nobody writes it, the server works it out. src/system.mjs
// holds the same rule for the views, and testdata/unit-states.json is the table the tests of both sides read.
//
// Until the code index of the scan exists, the verification state comes from what the model says by hand: the state v
// (kod: confirmed in the code, plan: from plans, zal: assumed, brak: not in the code) and the element's own reference
// ref (path:symbol).

import (
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// UnitLives are the life states of an element, from the first thought to the end.
var UnitLives = []string{"idea", "planned", "building", "live", "retired"}

var unitLives = set(UnitLives...)

// unbuiltLives are the life states of an element that is not expected in the code.
var unbuiltLives = set("idea", "planned", "retired")

// UnitVerifications are the verification states of an element that should be in the code: confirmed there with its
// own reference, anchored (it names a place in the code that nobody confirmed), unanchored (described without a place
// in the code) and not_in_code (looked for and not found).
var UnitVerifications = []string{"confirmed", "anchored", "unanchored", "not_in_code"}

// statedKinds are the kinds of elements that have the two states.
var statedKinds = set(UnitService, UnitThread, UnitFunction, UnitStep, UnitExchange, UnitMeeting, UnitScenario)

// LifeAndVerification are the two states of an element of a kind, both "" for a kind without states (the root, a process, an
// assumption). above is the life state of the element it stands under, "" without one.
//
// The life state is the one the element names. Without one, an element that is not in the code (v: brak) is planned;
// an element under one that is not expected in the code (an idea, planned, retired) shares that state, as a step of a
// planned function is planned too; any other is live.
//
// The verification state is "" when there is nothing to check: an element that is not expected in the code, and a
// service that is an external system.
func LifeAndVerification(kind string, item jsonval.Dict, above string) (life, verification string) {
	if !statedKinds[kind] {
		return "", ""
	}
	v := Get(item, "v")
	switch own, _ := Get(item, "life").(string); {
	case unitLives[own]:
		life = own
	case v == "brak":
		life = "planned"
	case unbuiltLives[above]:
		life = above
	default:
		life = "live"
	}
	if unbuiltLives[life] || (kind == UnitService && Get(item, "k") == "zewn") {
		return life, ""
	}
	ref, _ := Get(item, "ref").(string)
	anchored := strings.TrimSpace(ref) != ""
	switch {
	case v == "brak":
		return life, "not_in_code"
	case v == "kod" && anchored:
		return life, "confirmed"
	case anchored:
		return life, "anchored"
	}
	return life, "unanchored"
}

// states are the two states of an element in its place in the tree.
func (tree *unitTree) states(ref *unitRef) (life, verification string) {
	above := ""
	for at := tree.refs[ref.parent]; at != nil; at = tree.refs[at.parent] {
		if statedKinds[at.kind] { // a process has no states: its threads stand under its service
			above, _ = tree.states(at)
			break
		}
	}
	return LifeAndVerification(ref.kind, ref.item, above)
}

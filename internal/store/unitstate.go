package store

// The two states of an element of a model. Its life state says whether the thing exists: an idea, planned, being
// built, live or retired; it is written in the model (life) and changes through a draft. Its verification state says
// how far the description was checked against the code; nobody writes it, the server works it out. src/system.mjs
// holds the same two rules for the views.
//
// Until the code index of the scan exists, the verification state comes from what the model says by hand: the state v
// (kod: confirmed in the code, plan: from plans, zal: assumed, brak: not in the code) and the element's own reference
// ref (file:line).

import (
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// UnitLives are the life states of an element, from the first thought to the end.
var UnitLives = []string{"idea", "planned", "building", "live", "retired"}

var unitLives = set(UnitLives...)

// UnitVerifications are the verification states of an element that should be in the code: confirmed there with its
// own reference, anchored (it names a place in the code that nobody confirmed), unanchored (described without a place
// in the code) and not_in_code (looked for and not found).
var UnitVerifications = []string{"confirmed", "anchored", "unanchored", "not_in_code"}

var unitVerifications = set(UnitVerifications...)

// statedKinds are the kinds of elements that have the two states.
var statedKinds = set(UnitService, UnitThread, UnitFunction, UnitStep, UnitExchange, UnitMeeting, UnitScenario)

// UnitLife is the life state of an element: the one it names, else what its state v says. An element that is not in
// the code (brak) without a life state of its own is planned; any other is live.
func UnitLife(item py.Dict) string {
	if life, ok := Get(item, "life").(string); ok && unitLives[life] {
		return life
	}
	if Get(item, "v") == "brak" {
		return "planned"
	}
	return "live"
}

// UnitVerification is the verification state of an element, "" when there is nothing to check: an idea, a planned or
// a retired element, and a service that is an external system.
func UnitVerification(kind string, item py.Dict) string {
	if !statedKinds[kind] || (kind == UnitService && Get(item, "k") == "zewn") {
		return ""
	}
	switch UnitLife(item) {
	case "idea", "planned", "retired":
		return ""
	}
	ref, _ := Get(item, "ref").(string)
	anchored := strings.TrimSpace(ref) != ""
	switch v := Get(item, "v"); {
	case v == "brak":
		return "not_in_code"
	case v == "kod" && anchored:
		return "confirmed"
	case anchored:
		return "anchored"
	}
	return "unanchored"
}

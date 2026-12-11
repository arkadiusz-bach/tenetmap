package logicgen

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

const englishShopCode = "../../examples/test-shop/code"
const englishShopModel = "../../examples/test-shop/units.json"

// The English copy of the test shop (examples/test-shop) stores the logic that its own code gives, as the Polish shop
// does: a change of its code that nobody generated again fails here.
func TestEnglishShopStoresTheGeneratedLogic(t *testing.T) {
	files, err := ReadTree(englishShopCode)
	if err != nil {
		t.Fatal(err)
	}
	els, stored, err := ReadModel(englishShopModel)
	if err != nil {
		t.Fatal(err)
	}
	res := Generate(files, els)
	if errs := errorsOf(res.Problems); len(errs) > 0 {
		t.Fatalf("problems: %v", errs)
	}
	if d := Drift(res, stored); len(d) > 0 {
		t.Fatalf("the model is out of date (run the gen of examples/test-shop/README.md): %v", d)
	}
	if w := Unannotated(files); len(w) > 0 {
		t.Fatalf("branches without annotations: %v", w)
	}
	var lanes []string
	for _, l := range res.Scenarios["place-order"].Lanes {
		lanes = append(lanes, l.El)
	}
	want := []string{"customer", "web/checkout#CheckoutPage", "web/api-client#createOrder", "api/order-ctl#OrderHandler", "api/order-svc#OrderService", "api/repo#Repository", "api/payment-svc#PaymentService", "api/payment-svc#PayClient"}
	if !reflect.DeepEqual(lanes, want) {
		t.Fatalf("lanes %v, want %v", lanes, want)
	}
}

// The texts the two shops must share word for word: the kinds of things and the names that come from the code (files,
// signatures, API paths, SQL, tests, the methods of a step). A number or a yes-no value is the same in both anyway.
var sameInBothShops = map[string]bool{
	"format": true, "k": true, "c4": true, "t": true, "file": true, "sig": true, "api": true, "sql": true,
	"test": true, "fk": true, "af": true, "bf": true, "to": true,
}

// The texts that are always for a person, so never the same in both shops: the group of a scenario and the name of a
// branch, an error, the note about the model. An equal one was left untranslated. Names and descriptions are not
// here: some of them are names from the code.
var translatedInBothShops = map[string]bool{"g": true, "err": true, "about": true}

// sameShape walks the two models together and reports where they stop being one model in two languages.
func sameShape(pl, en any, path, key string, out *[]string) {
	switch a := pl.(type) {
	case map[string]any:
		b, ok := en.(map[string]any)
		if !ok {
			*out = append(*out, path+": an object in the Polish model only")
			return
		}
		keys := map[string]bool{}
		for k := range a {
			keys[k] = true
		}
		for k := range b {
			keys[k] = true
		}
		names := make([]string, 0, len(keys))
		for k := range keys {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			x, inPL := a[k]
			y, inEN := b[k]
			if !inPL || !inEN {
				*out = append(*out, fmt.Sprintf("%s.%s: in one model only", path, k))
				continue
			}
			sameShape(x, y, path+"."+k, k, out)
		}
	case []any:
		b, ok := en.([]any)
		if !ok || len(a) != len(b) {
			*out = append(*out, fmt.Sprintf("%s: %d items in the Polish model, other in the English one", path, len(a)))
			return
		}
		for i := range a {
			sameShape(a[i], b[i], fmt.Sprintf("%s[%d]", path, i), key, out)
		}
	default:
		if reflect.TypeOf(pl) != reflect.TypeOf(en) {
			*out = append(*out, fmt.Sprintf("%s: %T in the Polish model, %T in the English one", path, pl, en))
			return
		}
		if _, text := pl.(string); (!text || sameInBothShops[key]) && !reflect.DeepEqual(pl, en) {
			*out = append(*out, fmt.Sprintf("%s: %v in the Polish model, %v in the English one", path, pl, en))
		}
		if translatedInBothShops[key] && pl != "" && pl == en {
			*out = append(*out, fmt.Sprintf("%s: %v in both models, so not translated", path, pl))
		}
		// the names the generator gives the branches of an `if` that names none (then=, else=)
		if en == "tak" || en == "nie" {
			*out = append(*out, fmt.Sprintf("%s: %v in the English model", path, en))
		}
	}
}

// The English shop is the Polish one in another language: the same services, parts, code, scenarios, steps, frames
// and nodes of the Logic in the same order, and the same names from the code. Of the Polish text left in it the test
// finds what it can tell from English without reading: a Polish letter, an untranslated text of translatedInBothShops
// and the generator's own names of branches. A Polish name without Polish letters passes.
func TestEnglishShopIsThePolishOneInEnglish(t *testing.T) {
	read := func(path string) (string, any) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return string(raw), v
	}
	_, pl := read(shopModel)
	text, en := read(englishShopModel)
	var diffs []string
	sameShape(pl, en, "", "", &diffs)
	if len(diffs) > 0 {
		if len(diffs) > 20 {
			diffs = append(diffs[:20], fmt.Sprintf("… and %d more", len(diffs)-20))
		}
		t.Fatalf("the shops differ in more than the language:\n%s", strings.Join(diffs, "\n"))
	}
	for i, line := range strings.Split(text, "\n") {
		if strings.ContainsAny(line, "ąćęłńóśźżĄĆĘŁŃÓŚŹŻ") {
			t.Errorf("%s:%d has Polish letters: %s", englishShopModel, i+1, strings.TrimSpace(line))
		}
	}
	files, err := ReadTree(englishShopCode)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		for i, line := range strings.Split(f.Text, "\n") {
			if strings.ContainsAny(line, "ąćęłńóśźżĄĆĘŁŃÓŚŹŻ") {
				t.Errorf("%s/%s:%d has Polish letters: %s", englishShopCode, f.Path, i+1, strings.TrimSpace(line))
			}
		}
	}
}

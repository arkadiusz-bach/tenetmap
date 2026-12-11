package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// languages are the two sides of data.json, in the order the shops are loaded: sklep-testowy, then test-shop.
var languages = []string{"pl", "en"}

// J is a JSON object with its keys in order, as data.json, the models of the shops and the answers of the app have
// them. What the loader sends keeps that order, so the app stores the same documents on every run.
type J = *ojson.Object

// obj builds an object from key, value pairs.
func obj(kv ...any) J {
	o := ojson.NewObject()
	for i := 0; i+1 < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

// readObject reads a JSON file that holds an object. The paths of data.json start at the root of the repository.
func readObject(root, path string) (J, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		return nil, err
	}
	value, err := ojson.Loads(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	read, ok := value.(J)
	if !ok || read == nil {
		return nil, fmt.Errorf("%s: not a JSON object", path)
	}
	return read, nil
}

// pick is a value of data.json in one language: every {"pl": …, "en": …} pair in it becomes its text in that
// language.
func pick(value any, lang string) any {
	switch v := value.(type) {
	case J:
		if _, pl := v.Get("pl"); pl && v.Len() == 2 {
			if _, en := v.Get("en"); en {
				return pick(v.Value(lang), lang)
			}
		}
		out := ojson.NewObject()
		for _, key := range v.Keys() {
			out.Set(key, pick(v.Value(key), lang))
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = pick(item, lang)
		}
		return out
	}
	return value
}

// failed is why the story of the demo stops: a piece of data.json it needs and does not find, or an answer of the
// app it cannot go on with. The steps of the story panic with it, and the function that runs them gives it back as
// its error (load, and repositories for the stand-in).
type failed string

func (f failed) Error() string { return string(f) }

func fail(format string, args ...any) { panic(failed(fmt.Sprintf(format, args...))) }

// stopped turns the panic of fail into the error of the function that defers it.
func stopped(err *error) {
	switch r := recover().(type) {
	case nil:
	case failed:
		*err = r
	default:
		panic(r)
	}
}

// need is the value of a key that the story cannot go on without.
func need(o J, key string) any {
	if o != nil {
		if value, ok := o.Get(key); ok {
			return value
		}
	}
	fail("no %q in %s", key, cut(ojson.Dumps(o, -1), 200))
	return nil
}

// The values of data.json and of the app's answers, as what the story expects there.

func str(o J, key string) string {
	value, ok := need(o, key).(string)
	if !ok {
		fail("%q is not a text in %s", key, cut(ojson.Dumps(o, -1), 200))
	}
	return value
}

func object(o J, key string) J {
	value, ok := need(o, key).(J)
	if !ok || value == nil {
		fail("%q is not an object in %s", key, cut(ojson.Dumps(o, -1), 200))
	}
	return value
}

func list(o J, key string) []any {
	value, ok := need(o, key).([]any)
	if !ok {
		fail("%q is not a list in %s", key, cut(ojson.Dumps(o, -1), 200))
	}
	return value
}

func number(o J, key string) int {
	if n, ok := need(o, key).(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
	}
	fail("%q is not a whole number in %s", key, cut(ojson.Dumps(o, -1), 200))
	return 0
}

// objects are the items of a list, each of them an object.
func objects(items []any) []J {
	out := make([]J, len(items))
	for i, item := range items {
		o, ok := item.(J)
		if !ok || o == nil {
			fail("%s is not an object", cut(ojson.Dumps(item, -1), 200))
		}
		out[i] = o
	}
	return out
}

// texts are the items of a list, each of them a text.
func texts(items []any) []string {
	out := make([]string, len(items))
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			fail("%s is not a text", cut(ojson.Dumps(item, -1), 200))
		}
		out[i] = s
	}
	return out
}

// said is whether an optional value says anything: it is there and is not false, zero or empty.
func said(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case json.Number:
		f, err := v.Float64()
		return err != nil || f != 0
	case []any:
		return len(v) > 0
	case J:
		return v != nil && v.Len() > 0
	}
	return true
}

// shown is a text or a number of an answer as a text.
func shown(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	}
	return ""
}

// cut is the start of a text, at most n characters of it.
func cut(text string, n int) string {
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return string([]rune(text)[:n])
}

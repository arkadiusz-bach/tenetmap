// Package i18n translates the server's English texts. The English text is the catalog key; locales/pl.json
// holds the Polish one. The language of a request travels in its context.Context (With, Language), the way
// the Python server kept it in a context variable of the request's thread.
package i18n

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"

	tenetmap "github.com/arkadiusz-bach/tenetmap"
	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// Languages the server speaks; English is the default.
var Languages = []string{"en", "pl"}

const (
	Default = "en"
	Cookie  = "tenetmap_lang" // set by the interface's language switch
)

// Catalogs maps a language to its catalog: English text -> translation, or -> plural forms.
var Catalogs = map[string]map[string]any{}

// Raw is each catalog file as it is, for /locales/<lang>.json.
var Raw = map[string][]byte{}

var placeholder = regexp.MustCompile(`\{(\w+)\}`)

func init() {
	for _, lang := range Languages {
		data, err := tenetmap.Locales.ReadFile("locales/" + lang + ".json")
		if err != nil {
			continue
		}
		var catalog map[string]any
		if json.Unmarshal(data, &catalog) == nil {
			Catalogs[lang] = catalog
			Raw[lang] = data
		}
	}
}

type key struct{}

// With returns a context in the given language (English when it is not supported).
func With(ctx context.Context, lang string) context.Context {
	if !supported(lang) {
		lang = Default
	}
	return context.WithValue(ctx, key{}, lang)
}

// Language is the language of the context.
func Language(ctx context.Context) string {
	if ctx != nil {
		if lang, ok := ctx.Value(key{}).(string); ok {
			return lang
		}
	}
	return Default
}

func supported(lang string) bool {
	for _, l := range Languages {
		if l == lang {
			return true
		}
	}
	return false
}

// P holds the parameters of a text.
type P = map[string]any

// Fill puts the parameters into {name} placeholders; a placeholder without a parameter stays as it is.
func Fill(text string, params P) string {
	return placeholder.ReplaceAllStringFunc(text, func(m string) string {
		if v, ok := params[m[1:len(m)-1]]; ok {
			return jsonval.Str(v)
		}
		return m
	})
}

// T is the text in the language of the context, with its placeholders filled.
func T(ctx context.Context, text string, params ...P) string {
	if translated, ok := Catalogs[Language(ctx)][text].(string); ok {
		text = translated
	}
	var p P
	if len(params) > 0 {
		p = params[0]
	}
	return Fill(text, p)
}

// N_ marks a text for the catalog that the code translates later with T.
func N_(text string) string { return text }

// PluralForm is the CLDR plural category of a whole number: one or other in English; one, few or many in Polish.
func PluralForm(lang string, count int64) string {
	if lang == "pl" {
		if count == 1 {
			return "one"
		}
		if m := count % 10; (m == 2 || m == 3 || m == 4) && !(count%100 >= 12 && count%100 <= 14) {
			return "few"
		}
		return "many"
	}
	if count == 1 {
		return "one"
	}
	return "other"
}

// Nf is the form of the text for count; the catalog keeps every Polish form under the English one.
func Nf(ctx context.Context, one, other string, count int64, params ...P) string {
	lang := Language(ctx)
	text := other
	if count == 1 {
		text = one
	}
	if forms, ok := Catalogs[lang][one].(map[string]any); ok {
		if form, ok := forms[PluralForm(lang, count)].(string); ok {
			text = form
		}
	}
	p := P{"count": count}
	if len(params) > 0 {
		for k, v := range params[0] {
			p[k] = v
		}
	}
	return Fill(text, p)
}

// Negotiate is the supported language an Accept-Language header prefers most, or "".
func Negotiate(header string) string {
	type ranked struct {
		quality  float64
		position int
		lang     string
	}
	var found []ranked
	for position, part := range strings.Split(header, ",") {
		pieces := strings.Split(part, ";")
		quality := 1.0
		for _, param := range pieces[1:] {
			name, value, _ := strings.Cut(strings.TrimSpace(param), "=")
			if name == "q" {
				q, err := strconv.ParseFloat(value, 64)
				if err != nil {
					q = 0
				}
				quality = q
			}
		}
		lang := strings.Split(strings.ToLower(strings.TrimSpace(pieces[0])), "-")[0]
		if supported(lang) && quality > 0 {
			found = append(found, ranked{quality, position, lang})
		}
	}
	if len(found) == 0 {
		return ""
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].quality != found[j].quality {
			return found[i].quality > found[j].quality
		}
		if found[i].position != found[j].position {
			return found[i].position < found[j].position
		}
		return found[i].lang < found[j].lang
	})
	return found[0].lang
}

// LanguageOf is the language of a request: the interface's choice in the cookie, then Accept-Language, then English.
func LanguageOf(cookie, acceptLanguage string) string {
	for _, part := range strings.Split(cookie, ";") {
		name, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		if name == Cookie && supported(value) {
			return value
		}
	}
	if lang := Negotiate(acceptLanguage); lang != "" {
		return lang
	}
	return Default
}

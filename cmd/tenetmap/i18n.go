package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"

	tenetmap "github.com/arkadiusz-bach/tenetmap"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// Messages are English. In a Polish shell (LANGUAGE, LC_ALL, LC_MESSAGES or LANG starting with pl) they come
// from the Tenetmap catalog built into the program. The catalog keys are the English texts.

var (
	language    = "en"
	catalog     = map[string]any{}
	placeholder = regexp.MustCompile(`\{(\w+)\}`)
)

func shellLanguage() string {
	for _, name := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(name); value != "" {
			if strings.HasPrefix(strings.ToLower(value), "pl") {
				return "pl"
			}
			return "en"
		}
	}
	return "en"
}

func loadCatalog(lang string) {
	catalog = map[string]any{}
	if lang == "en" {
		return
	}
	data, err := tenetmap.Locales.ReadFile("locales/" + lang + ".json")
	if err != nil {
		return
	}
	_ = json.Unmarshal(data, &catalog)
}

// P is the named parameters of a message.
type P map[string]any

// tr translates text and fills its {name} placeholders, leaving unknown ones as they are.
func tr(text string, params ...P) string {
	if translated, ok := catalog[text].(string); ok {
		text = translated
	}
	var values P
	if len(params) > 0 {
		values = params[0]
	}
	return placeholder.ReplaceAllStringFunc(text, func(m string) string {
		name := m[1 : len(m)-1]
		if v, ok := values[name]; ok {
			return pyStr(v)
		}
		return m
	})
}

// pyStr formats a value as Python's str() does for the values the messages use.
func pyStr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case bool:
		if t {
			return "True"
		}
		return "False"
	case string:
		return t
	case json.Number:
		return t.String()
	case error:
		return t.Error()
	case []any, *ojson.Object:
		return ojson.Dumps(t, -1)
	}
	return fmt.Sprint(v)
}

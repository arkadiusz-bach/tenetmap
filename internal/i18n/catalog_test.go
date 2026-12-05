package i18n

// The catalog locales/pl.json has to translate exactly the texts the code marks: i18n.T, i18n.Nf and i18n.N_ in the
// server (and the helpers that pass their text on to i18n.T), tr in the command line, and t() and tn() in the
// interface. It keeps their {placeholders} and gives every plural text all Polish forms.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const root = "../.."

// goString is the value of a string literal or of a sum of them, or false.
func goString(e ast.Expr) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			s, err := strconv.Unquote(x.Value)
			return s, err == nil
		}
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			a, ok1 := goString(x.X)
			b, ok2 := goString(x.Y)
			return a + b, ok1 && ok2
		}
	case *ast.ParenExpr:
		return goString(x.X)
	}
	return "", false
}

func goFiles(t *testing.T) map[string]*ast.File {
	files := map[string]*ast.File{}
	set := token.NewFileSet()
	for _, dir := range []string{"cmd", "internal"} {
		filepath.WalkDir(filepath.Join(root, dir), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(set, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			files[path] = f
			return nil
		})
	}
	return files
}

func callName(call *ast.CallExpr) string {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		if x, ok := f.X.(*ast.Ident); ok {
			return x.Name + "." + f.Sel.Name
		}
	}
	return ""
}

// marks are the functions that translate their argument at index n: i18n's own, the command line's tr, and the
// helpers of a package (functions or local closures) that pass a string parameter on to one of them as its text.
func marks(files map[string]*ast.File) map[string]map[string]int {
	type helper struct {
		dir, name string
		params    map[string]int
		body      *ast.BlockStmt
	}
	byPackage := map[string]map[string]int{}
	var helpers []helper
	paramsOf := func(ft *ast.FuncType) map[string]int {
		params, index := map[string]int{}, 0
		for _, field := range ft.Params.List {
			for _, name := range field.Names {
				params[name.Name] = index
				index++
			}
			if len(field.Names) == 0 {
				index++
			}
		}
		return params
	}
	for path, f := range files {
		dir := filepath.Dir(path)
		if byPackage[dir] == nil {
			byPackage[dir] = map[string]int{"i18n.T": 1, "i18n.N_": 0}
			if filepath.Base(dir) == "i18n" {
				byPackage[dir]["T"], byPackage[dir]["N_"] = 1, 0
			}
			if strings.HasSuffix(filepath.ToSlash(dir), "cmd/tenetmap") {
				byPackage[dir]["tr"] = 0
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				if x.Recv == nil && x.Body != nil {
					helpers = append(helpers, helper{dir, x.Name.Name, paramsOf(x.Type), x.Body})
				}
			case *ast.AssignStmt:
				if len(x.Lhs) == 1 && len(x.Rhs) == 1 {
					if id, ok := x.Lhs[0].(*ast.Ident); ok {
						if lit, ok := x.Rhs[0].(*ast.FuncLit); ok {
							helpers = append(helpers, helper{dir, id.Name, paramsOf(lit.Type), lit.Body})
						}
					}
				}
			}
			return true
		})
	}
	for changed := true; changed; {
		changed = false
		for _, h := range helpers {
			known := byPackage[h.dir]
			if _, ok := known[h.name]; ok {
				continue
			}
			ast.Inspect(h.body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if i, ok := known[callName(call)]; ok && i < len(call.Args) {
					if id, ok := call.Args[i].(*ast.Ident); ok {
						if p, ok := h.params[id.Name]; ok {
							known[h.name] = p
							changed = true
						}
					}
				}
				return true
			})
		}
	}
	return byPackage
}

// constants are the string constants and variables of each package, by name.
func constants(files map[string]*ast.File) map[string]map[string]string {
	out := map[string]map[string]string{}
	for path, f := range files {
		dir := filepath.Dir(path)
		if out[dir] == nil {
			out[dir] = map[string]string{}
		}
		for _, decl := range f.Decls {
			g, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range g.Specs {
				v, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range v.Names {
					if i < len(v.Values) {
						if s, ok := goString(v.Values[i]); ok {
							out[dir][name.Name] = s
						}
					}
				}
			}
		}
	}
	return out
}

// goTexts are {text: plural?} for the marked texts of the Go code.
func goTexts(t *testing.T) map[string]bool {
	files := goFiles(t)
	byPackage := marks(files)
	named := constants(files)
	texts := map[string]bool{}
	for path, f := range files {
		known := byPackage[filepath.Dir(path)]
		values := named[filepath.Dir(path)]
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := callName(call)
			if name == "i18n.Nf" || (name == "Nf" && filepath.Base(filepath.Dir(path)) == "i18n") {
				one, ok1 := goString(call.Args[1])
				other, ok2 := goString(call.Args[2])
				if ok1 && ok2 {
					texts[one] = true
					_ = other
				}
				return true
			}
			if i, ok := known[name]; ok && i < len(call.Args) {
				if s, ok := goString(call.Args[i]); ok {
					texts[s] = false
				} else if id, ok := call.Args[i].(*ast.Ident); ok && values[id.Name] != "" {
					texts[values[id.Name]] = false
				}
			}
			return true
		})
	}
	return texts
}

var (
	jsCall   = regexp.MustCompile(`(?:^|[^\w$.])(tn|t)\(\s*`)
	jsString = regexp.MustCompile(`^(?:'((?:\\.|[^'\\\n])*)'|"((?:\\.|[^"\\\n])*)")\s*`)
	jsComma  = regexp.MustCompile(`^,\s*`)
)

// jsValue is the value of the body of a JavaScript string literal that uses only JSON's escapes and \'.
func jsValue(body string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		switch {
		case body[i] == '\\' && i+1 < len(body) && body[i+1] == '\'':
			b.WriteByte('\'')
			i++
		case body[i] == '\\' && i+1 < len(body):
			b.WriteString(body[i : i+2])
			i++
		case body[i] == '"':
			b.WriteString(`\"`)
		default:
			b.WriteByte(body[i])
		}
	}
	var out string
	err := json.Unmarshal([]byte(`"`+b.String()+`"`), &out)
	return out, err
}

// interfaceTexts are {text: plural?} for every t() and tn() of the interface, and the calls without a literal.
func interfaceTexts(t *testing.T, sources map[string]string) (map[string]bool, []string) {
	texts, problems := map[string]bool{}, []string{}
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		source := sources[name]
		for _, m := range jsCall.FindAllStringSubmatchIndex(source, -1) {
			plural := source[m[2]:m[3]] == "tn"
			position, values := m[1], []string{}
			want := 1
			if plural {
				want = 2
			}
			for range want {
				literal := jsString.FindStringSubmatch(source[position:])
				if literal == nil {
					break
				}
				body := literal[1] + literal[2]
				value, err := jsValue(body)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				values = append(values, value)
				position += len(literal[0])
				if c := jsComma.FindString(source[position:]); c != "" {
					position += len(c)
				}
			}
			if len(values) == want {
				texts[values[0]] = plural
			} else {
				problems = append(problems, fmt.Sprintf("%s:%d %s() needs a string literal", name,
					strings.Count(source[:m[2]], "\n")+1, source[m[2]:m[3]]))
			}
		}
	}
	return texts, problems
}

func interfaceSources(t *testing.T) map[string]string {
	sources := map[string]string{}
	filepath.WalkDir(filepath.Join(root, "src"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == "i18n.mjs" {
			return nil
		}
		switch filepath.Ext(path) {
		case ".js", ".mjs", ".jsx":
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			rel, _ := filepath.Rel(root, path)
			sources[filepath.ToSlash(rel)] = string(data)
		}
		return nil
	})
	return sources
}

func placeholders(text string) map[string]bool {
	out := map[string]bool{}
	for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
		out[m[1]] = true
	}
	return out
}

func subset(a, b map[string]bool) bool {
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func TestCatalogTranslatesExactlyTheMarkedTexts(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(root, "locales", "pl.json"))
	if err != nil {
		t.Fatal(err)
	}
	var catalog map[string]any
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}
	server := goTexts(t)
	ui, problems := interfaceTexts(t, interfaceSources(t))
	if len(problems) > 0 {
		t.Fatalf("calls without a literal text:\n%s", strings.Join(problems, "\n"))
	}
	used := map[string]bool{}
	for text, plural := range ui {
		used[text] = plural
	}
	for text, plural := range server {
		if p, ok := ui[text]; ok && p != plural {
			t.Errorf("%q is plural in one place only", text)
		}
		used[text] = plural
	}
	var missing, unused []string
	for text := range used {
		if _, ok := catalog[text]; !ok {
			missing = append(missing, text)
		}
	}
	for text := range catalog {
		if _, ok := used[text]; !ok {
			unused = append(unused, text)
		}
	}
	sort.Strings(missing)
	sort.Strings(unused)
	if len(missing) > 0 {
		t.Errorf("texts without a Polish translation:\n%s", strings.Join(missing, "\n"))
	}
	if len(unused) > 0 {
		t.Errorf("translations nobody uses:\n%s", strings.Join(unused, "\n"))
	}
	for text, plural := range used {
		translation, ok := catalog[text]
		if !ok {
			continue
		}
		if plural {
			forms, ok := translation.(map[string]any)
			if !ok || len(forms) != 3 || forms["one"] == nil || forms["few"] == nil || forms["many"] == nil {
				t.Errorf("%q needs the forms one, few and many", text)
				continue
			}
			allowed := placeholders(text)
			allowed["count"] = true
			for form, value := range forms {
				want := placeholders(text)
				if form == "one" {
					delete(want, "count")
				}
				if got := placeholders(value.(string)); !subset(want, got) || !subset(got, allowed) {
					t.Errorf("%q, form %s: placeholders %v", text, form, got)
				}
			}
		} else {
			s, ok := translation.(string)
			if !ok || strings.TrimSpace(s) == "" {
				t.Errorf("%q needs a translation", text)
				continue
			}
			if !reflect.DeepEqual(placeholders(s), placeholders(text)) {
				t.Errorf("%q: the translation has other placeholders", text)
			}
		}
	}
}

// One layout for everybody who adds texts, so parallel changes merge line by line: keys sorted, two spaces.
func TestCatalogFileIsSorted(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(root, "locales", "pl.json"))
	if err != nil {
		t.Fatal(err)
	}
	var catalog map[string]any
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(catalog); err != nil { // Go sorts the keys of a map
		t.Fatal(err)
	}
	if !bytes.Equal(b.Bytes(), data) {
		t.Fatal("locales/pl.json is not sorted: rewrite it with sorted keys and an indent of two spaces")
	}
}

// A text in a CSS content property escapes the catalog, as the badge of a superseded assumption once did. The
// interface passes its translated text in an attribute instead: content: attr(data-rule-label).
func TestStylesHoldNoTexts(t *testing.T) {
	content := regexp.MustCompile(`(?:^|[^\w-])content:\s*([^;}]*)`)
	quoted := regexp.MustCompile(`'([^']*)'|"([^"]*)"`)
	escape := regexp.MustCompile(`\\[0-9a-fA-F]{1,6} ?`)
	letter := regexp.MustCompile(`\pL`)
	var found []string
	for _, pattern := range []string{"src/*.css", "src/*/*.css", "web/*.css"} {
		paths, _ := filepath.Glob(filepath.Join(root, pattern))
		for _, path := range paths {
			data, _ := os.ReadFile(path)
			for number, line := range strings.Split(string(data), "\n") {
				for _, m := range content.FindAllStringSubmatch(line, -1) {
					for _, s := range quoted.FindAllStringSubmatch(m[1], -1) {
						if letter.MatchString(escape.ReplaceAllString(s[1]+s[2], "")) {
							found = append(found, fmt.Sprintf("%s:%d %s", path, number+1, strings.TrimSpace(m[1])))
						}
					}
				}
			}
		}
	}
	if len(found) > 0 {
		t.Fatalf("texts in CSS:\n%s", strings.Join(found, "\n"))
	}
}

func TestExtractionReadsBothKindsOfCalls(t *testing.T) {
	source := "t('It\\'s {name}'); tn(\n  \"{count} \\\"x\\\"\", '{count} xs', n); t(label); split('a');"
	texts, problems := interfaceTexts(t, map[string]string{"src/x.jsx": source})
	if !reflect.DeepEqual(texts, map[string]bool{"It's {name}": false, `{count} "x"`: true}) {
		t.Errorf("texts %v", texts)
	}
	if !reflect.DeepEqual(problems, []string{"src/x.jsx:2 t() needs a string literal"}) {
		t.Errorf("problems %v", problems)
	}
}

func TestPluralCategoriesFollowCLDR(t *testing.T) {
	// The same table as tests/i18n.test.mjs.
	polish := map[int64]string{0: "many", 1: "one", 2: "few", 4: "few", 5: "many", 11: "many", 12: "many", 14: "many",
		21: "many", 22: "few", 104: "few", 112: "many", 1000: "many"}
	for count, form := range polish {
		if got := PluralForm("pl", count); got != form {
			t.Errorf("pl %d: %s, want %s", count, got, form)
		}
	}
	for count, form := range map[int64]string{0: "other", 1: "one", 2: "other"} {
		if got := PluralForm("en", count); got != form {
			t.Errorf("en %d: %s, want %s", count, got, form)
		}
	}
}

func TestRequestLanguage(t *testing.T) {
	for header, want := range map[string]string{"pl-PL,pl;q=0.9,en-US;q=0.8,en;q=0.7": "pl",
		"de-DE, en;q=0.5, pl;q=0.8": "pl", "pl;q=0, EN": "en", "*": "", "": ""} {
		if got := Negotiate(header); got != want {
			t.Errorf("Negotiate(%q) = %q, want %q", header, got, want)
		}
	}
	for _, c := range [][3]string{{"", "pl-PL", "pl"}, {"a=b; " + Cookie + "=en", "pl", "en"},
		{Cookie + "=xx", "pl", "pl"}, {"", "", "en"}} {
		if got := LanguageOf(c[0], c[1]); got != c[2] {
			t.Errorf("LanguageOf(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

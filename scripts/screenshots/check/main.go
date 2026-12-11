// Command check looks for the wrong language in the frames that shots.mjs took, in the text it saved for each one
// (<work>/<lang>/<name>.txt), and in the demo data itself:
//
//   - the English side of examples/demo/data.json has no Polish letters;
//   - an English frame has no Polish letters, no text of the Polish shop (the Polish side of data.json and the texts
//     that only the Polish model has) and no Polish text of the interface (a translation in locales/pl.json);
//   - a Polish frame has no text of the English shop and no text of the interface left in English: a key of
//     locales/pl.json (or its plural form in the code) whose Polish translation is another text.
//
// A text that both languages have proves nothing and is not looked for. What is left can still be right in a frame,
// such as a name from the code that is also a word of the interface: every hit is printed with its frame, and one
// that is right as it is belongs in expected, with the reason.
//
// Usage, from the root of the repository (run.sh beside this folder runs it in a container):
//
//	go run ./scripts/screenshots/check [--repo .] [--work .local/screenshots]
package main

import (
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
)

// known is a hit that is right as it is, by the line of the frame: "<lang>/<frame>: <line>", or "<lang>: <line>" for
// every frame of a language.
type known struct{ line, reason string }

const (
	field = "the table of a draft names a changed field by its key in the model, in every language"
	code  = "a name from the code of the shop, the same in both models"
)

var expected = []known{
	{"pl/draft-review: description", field},
	{"pl/task-plan: Repository", code},
}

const polishLetters = "ąćęłńóśźżĄĆĘŁŃÓŚŹŻ"

// space is the white space of the text of a frame: what a browser's JavaScript calls white space, which shots.mjs
// leaves in the text. It is more than the spaces of ASCII: a frame has no-break spaces too.
func space(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00a0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// lines are the lines of a text as a frame holds them: one piece of text on a line, with single spaces. A text of the
// data is cut and spaced the same way.
func lines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.Join(strings.FieldsFunc(line, space), " "); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// set is a set of texts in the order they were added.
type set struct {
	list []string
	has  map[string]bool
}

func (s *set) add(text string) {
	if s.has == nil {
		s.has = map[string]bool{}
	}
	if !s.has[text] {
		s.has[text] = true
		s.list = append(s.list, text)
	}
}

// J is a JSON object with its keys in the order of the file.
type J = *ojson.Object

// inOrder are the keys of an object in the order the first version of this check went through them, in JavaScript:
// the keys that are whole numbers first, by the number, then the rest as the file has them. The order of the hits
// follows it.
func inOrder(o J) []string {
	var numbers, rest []string
	for _, key := range o.Keys() {
		if n, err := strconv.ParseUint(key, 10, 32); err == nil && n < 1<<32-1 && strconv.FormatUint(n, 10) == key {
			numbers = append(numbers, key)
		} else {
			rest = append(rest, key)
		}
	}
	slices.SortFunc(numbers, func(a, b string) int {
		x, _ := strconv.ParseUint(a, 10, 32)
		y, _ := strconv.ParseUint(b, 10, 32)
		return int(int64(x) - int64(y))
	})
	return append(numbers, rest...)
}

func values(o J) []any {
	out := make([]any, 0, o.Len())
	for _, key := range inOrder(o) {
		out = append(out, o.Value(key))
	}
	return out
}

// texts adds every line of every text of a JSON value.
func texts(value any, out *set) {
	switch v := value.(type) {
	case string:
		for _, line := range lines(v) {
			out.add(line)
		}
	case []any:
		for _, item := range v {
			texts(item, out)
		}
	case J:
		if v != nil {
			for _, item := range values(v) {
				texts(item, out)
			}
		}
	}
}

// sides are the two sides of the pairs of the demo data: {"pl": "…", "en": "…"}.
type sides struct{ pl, en []string }

func pairs(value any, out *sides) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			pairs(item, out)
		}
	case J:
		if v == nil {
			return
		}
		pl, isPL := v.Value("pl").(string)
		en, isEN := v.Value("en").(string)
		if isPL && isEN {
			out.pl = append(out.pl, pl)
			out.en = append(out.en, en)
			return
		}
		for _, item := range values(v) {
			pairs(item, out)
		}
	}
}

func readJSON(repo, file string) (any, error) {
	raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(file)))
	if err != nil {
		return nil, err
	}
	value, err := ojson.Loads(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", file, err)
	}
	return value, nil
}

const (
	// The white space between the pieces of a call in the code, and any character that may follow a backslash.
	gap  = `[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*`
	char = `[^\n\r\x{2028}\x{2029}]`
)

// plural are the calls that hold the two English forms of a text with a number: tn('{count} point', '{count} points',
// n) in the interface and Nf(n, "…", "…") in Go.
var plural = []*regexp.Regexp{
	regexp.MustCompile(`\btn\(` + gap + `'((?:[^'\\]|\\` + char + `)*)'` + gap + `,` + gap + `'((?:[^'\\]|\\` + char + `)*)'`),
	regexp.MustCompile(`\bNf\(` + gap + `\w+` + gap + `,` + gap + `"((?:[^"\\]|\\` + char + `)*)"` + gap + `,` + gap +
		`"((?:[^"\\]|\\` + char + `)*)"`),
}

var (
	escaped = regexp.MustCompile(`\\(` + char + `)`)
	place   = regexp.MustCompile(`\{\w+\}`)
	sources = regexp.MustCompile(`\.(jsx|mjs|go)$`)
)

// interfaceTexts are the texts of the interface: every English one that Polish replaces (a key of the catalog and,
// for a text with a number, the plural form that only the code holds), and the Polish ones that replace them (a text
// with a number has a few forms in Polish).
func interfaceTexts(repo string) (english, polish []string, err error) {
	read, err := readJSON(repo, "locales/pl.json")
	if err != nil {
		return nil, nil, err
	}
	catalog, ok := read.(J)
	if !ok || catalog == nil {
		return nil, nil, fmt.Errorf("locales/pl.json: not a JSON object")
	}
	var en, pl, every set
	for _, key := range inOrder(catalog) {
		every.add(key)
		en.add(key)
	}
	for _, key := range en.list {
		switch translation := catalog.Value(key).(type) {
		case string:
			pl.add(translation)
		case J:
			for _, form := range values(translation) {
				if text, ok := form.(string); ok {
					pl.add(text)
				}
			}
		}
	}
	for _, dir := range []string{"src", "internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(repo, dir), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !sources.MatchString(entry.Name()) {
				return nil
			}
			text, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, pattern := range plural {
				for _, m := range pattern.FindAllStringSubmatch(string(text), -1) {
					if en.has[escaped.ReplaceAllString(m[1], "$1")] {
						en.add(escaped.ReplaceAllString(m[2], "$1"))
					}
				}
			}
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	// A text of the catalog on both sides (the key of one entry, the translation of another) is right in both.
	for _, text := range en.list {
		if !pl.has[text] {
			english = append(english, text)
		}
	}
	for _, text := range pl.list {
		if !every.has[text] {
			polish = append(polish, text)
		}
	}
	return english, polish, nil
}

func letter(text string) bool { return strings.IndexFunc(text, unicode.IsLetter) >= 0 }

func word(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' }

// length is the length of a text as JavaScript counts it, in UTF-16 units: the first version of this check measured
// the texts so.
func length(text string) int {
	n := 0
	for _, r := range text {
		n++
		if r > 0xffff {
			n++
		}
	}
	return n
}

// whole says whether a line holds the text as a whole piece: not inside a longer word or number.
func whole(text string) func(line string) bool {
	return func(line string) bool {
		for from := 0; from <= len(line); {
			i := strings.Index(line[from:], text)
			if i < 0 {
				return false
			}
			start, end := from+i, from+i+len(text)
			before, _ := utf8.DecodeLastRuneInString(line[:start])
			after, _ := utf8.DecodeRuneInString(line[end:])
			if (start == 0 || !word(before)) && (end == len(line) || !word(after)) {
				return true
			}
			_, size := utf8.DecodeRuneInString(line[start:])
			from = start + max(size, 1)
		}
		return false
	}
}

// interfacePattern says whether a line is a text of the interface, where {count} and the like stand for anything. A
// text with such a place, and a text of one short word, count only as a whole line: inside a longer line the first
// would match almost anything, and the second is also a part of names from the code (Code, Plan, main).
func interfacePattern(text string) func(line string) bool {
	trimmed := strings.TrimFunc(text, space)
	places := place.FindAllStringIndex(text, -1)
	if len(places) == 0 {
		if strings.IndexFunc(trimmed, space) < 0 || length(trimmed) < 8 {
			return func(line string) bool { return line == text }
		}
		return whole(text)
	}
	pattern, last := "^(?:", 0
	for _, at := range places {
		pattern += regexp.QuoteMeta(text[last:at[0]]) + ".+?"
		last = at[1]
	}
	return regexp.MustCompile(pattern + regexp.QuoteMeta(text[last:]) + ")$").MatchString
}

// wrong is one kind of text that a frame of a language must not hold, with what says whether a line holds it.
type wrong struct {
	why   string
	texts []string
	holds []func(line string) bool
}

// said are the texts that say something, each with its pattern: a text without a letter says nothing.
func said(why string, list []string, pattern func(string) func(string) bool) wrong {
	w := wrong{why: why}
	for _, text := range list {
		if letter(place.ReplaceAllString(text, "")) {
			w.texts = append(w.texts, text)
			w.holds = append(w.holds, pattern(text))
		}
	}
	return w
}

// only is what one of the two shops says and the other does not. A text of one letter says nothing.
func only(mine, other set) []string {
	var out []string
	for _, text := range mine.list {
		if !other.has[text] && length(text) > 1 && letter(text) {
			out = append(out, text)
		}
	}
	return out
}

// check reads the frames of work and prints what it finds; it gives the exit code of the command.
func check(repo, work string, expected []known, out, problems io.Writer) int {
	stop := func(err error) int {
		fmt.Fprintln(problems, "check:", err)
		return 2
	}
	data, err := readJSON(repo, "examples/demo/data.json")
	if err != nil {
		return stop(err)
	}
	polishModel, err := readJSON(repo, "internal/store/pattern/units-sklep-testowy.json")
	if err != nil {
		return stop(err)
	}
	englishModel, err := readJSON(repo, "examples/test-shop/units.json")
	if err != nil {
		return stop(err)
	}
	english, polish, err := interfaceTexts(repo)
	if err != nil {
		return stop(err)
	}

	reasons := map[string]string{}
	for _, k := range expected {
		reasons[k.line] = k.reason
	}
	var hits, used set
	hit := func(where, text, why string) {
		lang, _, _ := strings.Cut(where, "/")
		for _, key := range []string{where + ": " + text, lang + ": " + text} {
			if _, ok := reasons[key]; ok {
				used.add(key)
				return
			}
		}
		hits.add(where + ": " + ojson.Quote(text) + " " + why)
	}

	var both sides
	pairs(data, &both)
	for _, text := range both.en {
		if strings.ContainsAny(text, polishLetters) {
			hit("examples/demo/data.json", text, "has Polish letters on the English side")
		}
	}

	// What only one of the two shops says: the texts of its model and of its side of the demo data that the other shop
	// does not have.
	var shopPL, shopEN set
	texts(polishModel, &shopPL)
	texts(englishModel, &shopEN)
	for _, text := range both.pl {
		texts(text, &shopPL)
	}
	for _, text := range both.en {
		texts(text, &shopEN)
	}
	// For the frames of a language, what the other language would say there, by where it comes from.
	kinds := map[string][]wrong{
		"en": {said("holds the Polish text", only(shopPL, shopEN), whole), said("is the interface's Polish text", polish, interfacePattern)},
		"pl": {said("holds the English text", only(shopEN, shopPL), whole), said("is the interface's English text", english, interfacePattern)},
	}

	var frames []string
	for _, lang := range []string{"en", "pl"} {
		entries, err := os.ReadDir(filepath.Join(work, lang))
		if err != nil {
			continue
		}
		var names []string
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".txt") {
				names = append(names, entry.Name())
			}
		}
		slices.Sort(names)
		for _, name := range names {
			where := lang + "/" + strings.TrimSuffix(name, ".txt")
			frames = append(frames, where)
			text, err := os.ReadFile(filepath.Join(work, lang, name))
			if err != nil {
				return stop(err)
			}
			for _, line := range lines(string(text)) {
				if lang == "en" && strings.ContainsAny(line, polishLetters) {
					hit(where, line, "has Polish letters")
				}
				for _, kind := range kinds[lang] {
					for i, holds := range kind.holds {
						if holds(line) {
							hit(where, line, kind.why+" "+ojson.Quote(kind.texts[i]))
						}
					}
				}
			}
		}
	}
	// An entry of expected whose frame was read and did not need it is out of date.
	var unused []string
	for _, k := range expected {
		scope, _, _ := strings.Cut(k.line, ": ")
		read := slices.ContainsFunc(frames, func(where string) bool {
			lang, _, _ := strings.Cut(where, "/")
			return where == scope || lang == scope
		})
		if !used.has[k.line] && read {
			unused = append(unused, k.line)
		}
	}

	for _, line := range hits.list {
		fmt.Fprintln(out, line)
	}
	for _, key := range used.list {
		fmt.Fprintf(out, "expected, %s: %s\n", key, reasons[key])
	}
	for _, key := range unused {
		fmt.Fprintf(out, "not needed any more, take it out of expected: %s\n", key)
	}
	fmt.Fprintf(out, "%d frame(s) read, %d hit(s), %d expected\n", len(frames), len(hits.list), len(used.list))
	if len(frames) == 0 {
		fmt.Fprintf(problems, "no frames in %s: run shots.mjs first\n", work)
	}
	if len(hits.list) > 0 || len(unused) > 0 || len(frames) == 0 {
		return 1
	}
	return 0
}

func main() {
	repo := flag.String("repo", ".", "the root of the repository")
	work := flag.String("work", "", "the folder of the frames (default <repo>/.local/screenshots)")
	flag.Parse()
	if flag.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "check: takes options only, got "+flag.Arg(0))
		os.Exit(2)
	}
	if *work == "" {
		*work = filepath.Join(*repo, ".local", "screenshots")
	}
	os.Exit(check(*repo, *work, expected, os.Stdout, os.Stderr))
}

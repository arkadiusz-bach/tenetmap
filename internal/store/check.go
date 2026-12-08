package store

import (
	"context"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/arkadiusz-bach/tenetmap/internal/i18n"
	"github.com/arkadiusz-bach/tenetmap/internal/ojson"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
)

// checkStopwords carry no meaning for matching rules: Polish and English function words and the verbs people use
// to ask for a change ("zmień", "dodaj").
const checkStopwordsText = `
a aby albo ale ani bez bo by być był była było były będzie co czy czyli dla do gdy gdyby gdzie go i ich im
jak jaki jaka jakie jako je jego jej jest jeśli jeżeli już każdy każda każde kiedy kto która które który
którzy ma mają mam mamy może można musi na nad nam nas nic nie niech niż o od on ona one oni oraz po pod
podczas przed przez przy się są ta tak także te tego tej ten teraz to tu tutaj tym tylko u w we więc wszystko
z za ze że żeby też jeszcze również bardzo coś trzeba proszę chcę chce zrób zrobić dodaj dodać zmień zmienić
usuń usunąć popraw poprawić napisz sprawdź ustaw zobacz daj niech
the and or for with of to in on is are be this that it as at by from an please add change make fix remove
`

var checkStopwords = set(py.Split(checkStopwordsText)...)

const checkMaxTerms = 80

var tokenRe = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9_.:-]{2,119}`)

// wordChar is a character of \w in Python's re: a letter, a number or the underscore.
func wordChar(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
}

type span struct {
	start, end int // in code points
	text       string
}

// wordSpans is re.finditer(r"\w+", text) over code points.
func wordSpans(text string) []span {
	runes := []rune(text)
	var out []span
	for i := 0; i < len(runes); {
		if !wordChar(runes[i]) {
			i++
			continue
		}
		j := i
		for j < len(runes) && wordChar(runes[j]) {
			j++
		}
		out = append(out, span{i, j, string(runes[i:j])})
		i = j
	}
	return out
}

func words(text string) []string {
	var out []string
	for _, s := range wordSpans(py.Casefold(text)) {
		out = append(out, s.text)
	}
	return out
}

func contentWords(text string) []string {
	var out []string
	for _, w := range words(text) {
		if !checkStopwords[w] && (py.Len(w) >= 3 || py.IsDigit(w)) {
			out = append(out, w)
		}
	}
	return out
}

func queryTerms(text string) []string {
	terms := unique(contentWords(text))
	if len(terms) > checkMaxTerms {
		terms = terms[:checkMaxTerms]
	}
	return terms
}

// sameWord: equal words, or a shared stem long enough to cover Polish inflection (zgoda, zgody, zgodzie).
func sameWord(a, b string) bool {
	if a == b {
		return true
	}
	shorter := min(py.Len(a), py.Len(b))
	if shorter < 4 || py.IsDigit(a) || py.IsDigit(b) {
		return false
	}
	need := 4
	if shorter > 6 {
		need = min(shorter-2, 8)
	}
	return py.Slice(a, 0, need) == py.Slice(b, 0, need)
}

// splitSentences is re.split(r"(?<=[.!?])\s+|\n+", text).
func splitSentences(text string) []string {
	runes := []rune(text)
	var out []string
	start := 0
	for i := 0; i < len(runes); {
		if i > 0 && strings.ContainsRune(".!?", runes[i-1]) && py.IsSpace(runes[i]) {
			j := i
			for j < len(runes) && py.IsSpace(runes[j]) {
				j++
			}
			out = append(out, string(runes[start:i]))
			start, i = j, j
			continue
		}
		if runes[i] == '\n' {
			j := i
			for j < len(runes) && runes[j] == '\n' {
				j++
			}
			out = append(out, string(runes[start:i]))
			start, i = j, j
			continue
		}
		i++
	}
	return append(out, string(runes[start:]))
}

// rulePassages are the description sentences and assumption items: the fragments check_change quotes.
func rulePassages(node py.Dict) []string {
	texts := splitSentences(py.Str(getOr(node, "description", "")))
	texts = append(texts, StrList(getOr(node, "assumptions", []any{}))...)
	var out []string
	for _, text := range texts {
		if s := py.Strip(text); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// rfind is str.rfind(sub, start, end) over code points for a one-character sub.
func rfind(runes []rune, r rune, start, end int) int {
	if end > len(runes) {
		end = len(runes)
	}
	for i := end - 1; i >= start && i >= 0; i-- {
		if runes[i] == r {
			return i
		}
	}
	return -1
}

func excerpt(text string, terms []string, width int) string {
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	var found []span
	for _, m := range wordSpans(text) {
		w := py.Casefold(m.text)
		if checkStopwords[w] {
			continue
		}
		for _, t := range terms {
			if sameWord(t, w) {
				found = append(found, m)
				break
			}
		}
	}
	first := 0
	if len(found) > 0 {
		first = found[0].start
	}
	start := max(0, first-width/3)
	if start > 0 {
		start = rfind(runes, ' ', 0, start) + 1
	}
	end := min(len(runes), start+width)
	if end < len(runes) {
		if r := rfind(runes, ' ', start, end); r > start {
			end = r
		}
	}
	out := ""
	if start > 0 {
		out = "…"
	}
	out += py.Strip(string(runes[start:end]))
	if end < len(runes) {
		out += "…"
	}
	return out
}

func snippets(node py.Dict, terms []string, count int) []any {
	type ranked struct {
		hits, order int
		passage     string
	}
	var list []ranked
	for order, passage := range rulePassages(node) {
		ws := contentWords(passage)
		hits := 0
		for _, t := range terms {
			for _, w := range ws {
				if sameWord(t, w) {
					hits++
					break
				}
			}
		}
		if hits > 0 || len(terms) == 0 {
			list = append(list, ranked{hits, order, passage})
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].hits != list[j].hits {
			return list[i].hits > list[j].hits
		}
		return list[i].order < list[j].order
	})
	out := []any{}
	for i, r := range list {
		if i == count {
			break
		}
		out = append(out, excerpt(r.passage, terms, 240))
	}
	return out
}

// CheckArgs are the tuning arguments of CheckChange; zero values take the defaults.
type CheckArgs struct {
	ElementIDs any
	Limit      any // 8
	MinScore   any // 0.45
	MinTerms   any // 1
}

// CheckChange lists the binding rules a planned change may touch, ranked by word overlap (BM25 with Polish stems).
//
// ElementIDs adds the rules inside those map elements and the assumptions written on the elements and their
// parents. Rule ids quoted in the description are always included. The result points the agent at rules to read;
// it does not judge whether the change complies with them. Scores are divided by the weight of a word found in a
// single rule, so 1.0 is roughly one rare word and thresholds do not depend on the number of rules. Hooks that run
// on every prompt raise MinScore and MinTerms to stay quiet when nothing clearly matches.
func CheckChange(ctx context.Context, projectID string, description any, args CheckArgs) (py.Dict, error) {
	text, err := Text(ctx, description, "description", true)
	if err != nil {
		return nil, err
	}
	limitV, minScoreV, minTermsV := args.Limit, args.MinScore, args.MinTerms
	if limitV == nil {
		limitV = int64(8)
	}
	if minScoreV == nil {
		minScoreV = 0.45
	}
	if minTermsV == nil {
		minTermsV = int64(1)
	}
	limit, ok := pyInt(limitV)
	if !ok || limit < 1 || limit > 30 {
		return nil, invalid(ctx, "limit takes values from 1 to 30.")
	}
	minScore, ok := pyNumber(minScoreV)
	if !ok || minScore < 0 {
		return nil, invalid(ctx, "min_score cannot be negative.")
	}
	minTerms, ok := pyInt(minTermsV)
	if !ok || minTerms < 1 {
		return nil, invalid(ctx, "min_terms takes values from 1.")
	}
	data, err := MapData(ctx, projectID)
	if err != nil {
		return nil, err
	}
	nodes := Index(List(data, "nodes"))
	elements := Index(List(data, "edges"))
	for _, k := range nodes.Keys() {
		elements.Set(k, nodes.Value(k))
	}
	var binding []string
	for _, rule := range Dicts(ProjectAssumptions(List(data, "nodes"), List(data, "edges"))) {
		if Binding(Item(nodes, Str(rule, "id"))) {
			binding = append(binding, Str(rule, "id"))
		}
	}
	paths := map[string][]string{}
	for _, key := range binding {
		paths[key] = ancestors(nodes, key)
	}

	direct := ojson.NewObject()
	notes := []any{}
	elementIDs := args.ElementIDs
	if !py.Truthy(elementIDs) {
		elementIDs = []any{}
	}
	ids, err := IDs(ctx, elementIDs)
	if err != nil {
		return nil, err
	}
	noted := map[string]bool{}
	for _, given := range ids {
		key := AnchorElement(elements, given) // an element of the System also by its anchor unit:<address>
		if key == "" || !Has(elements, key) {
			return nil, notFound(ctx, "Element {id} not found.", i18n.P{"id": given})
		}
		for _, rule := range binding {
			if (rule == key || contains(paths[rule], key)) && !Has(direct, rule) {
				direct.Set(rule, "element")
			}
		}
		chain := []string{key}
		if Has(nodes, key) {
			up := ancestors(nodes, key)
			for i := len(up) - 1; i >= 0; i-- {
				chain = append(chain, up[i])
			}
			// An element of the System is also bound by the assumptions of everything below it.
			for _, below := range systemScope(List(data, "nodes"), nodes, key) {
				if id := Str(below, "id"); !contains(chain, id) {
					chain = append(chain, id)
				}
			}
		}
		for _, itemID := range chain {
			item := Item(elements, itemID)
			if py.Truthy(item.Value("assumptions")) && !noted[itemID] {
				noted[itemID] = true
				label := item.Value("label")
				if !py.Truthy(label) {
					label = itemID
				}
				notes = append(notes, py.NewDict("id", itemID, "label", label, "assumptions", item.Value("assumptions")))
			}
		}
	}
	for _, token := range tokenRe.FindAllString(text, -1) {
		if _, ok := paths[token]; ok && !Has(direct, token) {
			direct.Set(token, "id")
		}
	}

	type bag struct {
		counts map[string]int
		order  []string
	}
	add := func(b *bag, word string, n int) {
		if _, ok := b.counts[word]; !ok {
			b.order = append(b.order, word)
		}
		b.counts[word] += n
	}
	bags := map[string]*bag{}
	for _, key := range binding {
		node, b := Item(nodes, key), &bag{counts: map[string]int{}}
		for _, w := range contentWords(Str(node, "label")) {
			add(b, w, 3)
		}
		for _, parent := range paths[key] {
			for _, w := range contentWords(py.Str(Get(Item(nodes, parent), "label"))) {
				add(b, w, 1)
			}
		}
		for _, passage := range rulePassages(node) {
			for _, w := range contentWords(passage) {
				add(b, w, 1)
			}
		}
		bags[key] = b
	}
	lengths := map[string]int{}
	sum := 0
	for _, key := range binding {
		n := 0
		for _, c := range bags[key].counts {
			n += c
		}
		if n == 0 {
			n = 1
		}
		lengths[key] = n
		sum += n
	}
	average := 1.0
	if len(lengths) > 0 {
		average = float64(sum) / float64(len(lengths))
	}
	vocabulary := map[string][]string{}
	var vocabularyOrder []string
	for _, key := range binding {
		for _, word := range bags[key].order {
			if _, ok := vocabulary[word]; !ok {
				vocabularyOrder = append(vocabularyOrder, word)
			}
			vocabulary[word] = append(vocabulary[word], key)
		}
	}
	stems := map[string][]string{}
	for _, word := range vocabularyOrder {
		if py.Len(word) >= 4 && !py.IsDigit(word) {
			stem := py.Slice(word, 0, 4)
			stems[stem] = append(stems[stem], word)
		}
	}

	scores := map[string]float64{}
	matched := map[string][]any{}
	total := float64(len(bags))
	rare := math.Log(1 + (total-0.5)/1.5) // idf of a word that occurs in one rule
	if rare == 0 {
		rare = 1
	}
	for _, term := range queryTerms(text) {
		var ws []string
		if py.Len(term) < 4 || py.IsDigit(term) {
			if _, ok := vocabulary[term]; ok {
				ws = []string{term}
			}
		} else {
			for _, word := range stems[py.Slice(term, 0, 4)] {
				if sameWord(term, word) {
					ws = append(ws, word)
				}
			}
		}
		hit := map[string]bool{}
		var hitOrder []string
		for _, word := range ws {
			for _, key := range vocabulary[word] {
				if !hit[key] {
					hit[key] = true
					hitOrder = append(hitOrder, key)
				}
			}
		}
		if len(hit) == 0 {
			continue
		}
		n := float64(len(hit))
		idf := math.Log(1+(total-n+0.5)/(n+0.5)) / rare
		for _, key := range hitOrder {
			frequency := 0.0
			for _, word := range ws {
				frequency += float64(bags[key].counts[word])
			}
			scores[key] += idf * frequency * 2.2 / (frequency + 1.2*(0.25+0.75*float64(lengths[key])/average))
			matched[key] = append(matched[key], term)
		}
	}

	order := map[string]int{}
	for i, key := range binding {
		order[key] = i
	}
	var ranked []string
	for key := range scores {
		ranked = append(ranked, key)
	}
	sort.Slice(ranked, func(i, j int) bool {
		a, b := ranked[i], ranked[j]
		if scores[a] != scores[b] {
			return scores[a] > scores[b]
		}
		return order[a] < order[b]
	})
	top := 0.0
	if len(ranked) > 0 {
		top = scores[ranked[0]]
	}
	chosen := direct.Keys()
	for _, key := range ranked {
		if !Has(direct, key) && int64(len(matched[key])) >= minTerms && scores[key] >= math.Max(minScore, 0.35*top) {
			chosen = append(chosen, key)
		}
	}
	if count := max(int(limit), direct.Len()); len(chosen) > count {
		chosen = chosen[:count]
	}
	result := []any{}
	for _, key := range chosen {
		node := Item(nodes, key)
		terms := matched[key]
		if terms == nil {
			terms = []any{}
		}
		trail := paths[key]
		var group any
		path := []any{}
		if len(trail) > 0 {
			group = trail[len(trail)-1]
		}
		for _, parent := range trail {
			path = append(path, Get(Item(nodes, parent), "label"))
		}
		reason := direct.Value(key)
		if reason == nil {
			reason = "text"
		}
		result = append(result, py.NewDict("id", key, "label", node.Value("label"), "group_id", group, "path", path,
			"reason", reason, "score", py.Round(scores[key], 2), "matched", terms,
			"snippets", snippets(node, StrList(terms), 3)))
	}
	return py.NewDict("project_id", projectID, "revision", data.Value("revision"), "total", len(binding),
		"rules", result, "element_assumptions", notes), nil
}

// CheckFit cuts the lists of a check (CheckChange) to what fits an answer: the rules, the best first, and the
// assumptions written on the elements. A list that is cut says the number of all under <list>_total; a narrower
// description or a deeper element brings the rest.
func CheckFit(found py.Dict) py.Dict {
	out := ojson.NewObject()
	for _, key := range found.Keys() {
		switch key {
		case "rules":
			Shorten(out, key, List(found, key), PageBudget*6/10)
		case "element_assumptions":
			Shorten(out, key, List(found, key), PageBudget*4/10)
		default:
			out.Set(key, found.Value(key))
		}
	}
	return out
}

// pyInt is isinstance(value, int) with its value; Python counts a bool as an int.
func pyInt(v any) (int64, bool) {
	if b, ok := v.(bool); ok {
		if b {
			return 1, true
		}
		return 0, true
	}
	return py.Int(v)
}

// pyNumber is isinstance(value, (int, float)) with its value.
func pyNumber(v any) (float64, bool) {
	if b, ok := v.(bool); ok {
		if b {
			return 1, true
		}
		return 0, true
	}
	return py.Number(v)
}

// CheckMarkdown renders CheckChange for a hook or a terminal. limit (0: none) caps the text.
func CheckMarkdown(ctx context.Context, result py.Dict, url string, limit int) string {
	fetch := baseURL(url)
	project := py.Str(result.Value("project_id"))
	rules := Dicts(List(result, "rules"))
	var ids []string
	for _, rule := range rules {
		ids = append(ids, py.Str(rule.Value("id")))
	}
	lines := []string{
		"# " + t(ctx, "Assumptions of the map this change may touch · revision {revision}", i18n.P{"revision": result.Value("revision")}),
		"",
		t(ctx, "This matches words; it does not judge compliance. Read the full text of these assumptions and check your "+
			"plan against them: MCP `get_rules` with `ids` or `curl -s '{rules_url}'`. When the plan breaks an "+
			"assumption, stop: ask a person or propose a change of the map with MCP `propose_map_change`.",
			i18n.P{"rules_url": fetch + "/api/rules?project=" + project + "&format=md&ids=" + strings.Join(ids, ",")}),
		"",
	}
	notes := Dicts(List(result, "element_assumptions"))
	if len(rules) == 0 && len(notes) == 0 {
		lines = append(lines, t(ctx, "No assumption matches the description. When the change concerns the rules of the product, "+
			"look through the list with `get_rules`."))
	}
	for _, rule := range rules {
		path := anyList(rule.Value("path"))
		if len(path) > 1 {
			path = path[1:]
		}
		var parts []string
		for _, p := range path {
			parts = append(parts, py.Str(p))
		}
		where := strings.Join(parts, " › ")
		head := "- `" + py.Str(rule.Value("id")) + "` **" + py.Str(rule.Value("label")) + "**"
		if where != "" {
			head += " (" + where + ")"
		}
		matched := StrList(rule.Value("matched"))
		if rule.Value("reason") == "element" {
			head += " — " + t(ctx, "in the changed element")
		} else if len(matched) > 0 {
			if len(matched) > 6 {
				matched = matched[:6]
			}
			head += " — " + t(ctx, "matches: {words}", i18n.P{"words": strings.Join(matched, ", ")})
		}
		lines = append(lines, head)
		for _, snippet := range anyList(rule.Value("snippets")) {
			lines = append(lines, "  > "+py.Str(snippet))
		}
	}
	for _, item := range notes {
		lines = append(lines, "- "+t(ctx, "Assumptions of the element {element}:",
			i18n.P{"element": "`" + py.Str(item.Value("id")) + "` " + py.Str(item.Value("label"))}))
		for _, text := range anyList(item.Value("assumptions")) {
			lines = append(lines, "  - "+py.Str(text))
		}
	}
	text := strings.TrimRightFunc(strings.Join(lines, "\n"), py.IsSpace) + "\n"
	if limit <= 0 || py.Len(text) <= limit {
		return text
	}
	return shorten(ctx, text, limit)
}

package store

import (
	"strings"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
)

// LogicDiffCounts are the nodes a change of a scenario's logic adds, removes, changes, and those only on another line.
type LogicDiffCounts struct {
	Added, Removed, Changed, Moved int64
}

// logicKey is what a node says: two nodes with the same key are the same node, perhaps on another line.
func logicKey(n jsonval.Dict) string {
	return strings.Join([]string{Str(n, "t"), Str(n, "in"), Str(n, "l"), Str(n, "c"), Str(n, "to"), Str(n, "k")}, "\x1f")
}

// logicFields are the fields compared besides the key; line and file only move a node.
var logicFields = []string{"t", "in", "l", "c", "to", "k", "v", "s", "code", "join"}

func sameJSON(a, b any) bool { return JSON(a) == JSON(b) }

// validNodes are the nodes of a list: objects with a kind.
func validNodes(v any) []jsonval.Dict {
	var out []jsonval.Dict
	for _, n := range Dicts(asList(v)) {
		if _, ok := n.Value("t").(string); ok {
			out = append(out, n)
		}
	}
	return out
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

// lcsPairs is the longest common subsequence of two lists of keys: the pairs [i, j] in order.
func lcsPairs(ka, kb []string) [][2]int {
	n, m := len(ka), len(kb)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if ka[i] == kb[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	var pairs [][2]int
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case ka[i] == kb[j]:
			pairs = append(pairs, [2]int{i, j})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			i++
		default:
			j++
		}
	}
	return pairs
}

// LogicDiff counts a change of a scenario's logic exactly as the view Logic marks it (src/logicDiff.mjs diffLogic):
// both trees laid over each other, the nodes with the same key kept in place, between them a node of the same kind
// in the same lane, or of the same kind and label, a pair that changed; a whole subtree that went or came counts each
// of its nodes. before or after may be nil.
func LogicDiff(before, after any) LogicDiffCounts {
	var c LogicDiffCounts
	nodes := func(v any) any {
		if d, _ := v.(jsonval.Dict); d != nil {
			return d.Value("nodes")
		}
		return nil
	}
	c.list(nodes(before), nodes(after))
	return c
}

// LogicCounts are the nodes a change of a scenario's logic adds, changes and removes (LogicDiff).
func LogicCounts(before, after any) (added, changed, removed int64) {
	c := LogicDiff(before, after)
	return c.Added, c.Changed, c.Removed
}

func (c *LogicDiffCounts) mark(n jsonval.Dict, added bool) {
	if added {
		c.Added++
	} else {
		c.Removed++
	}
	for _, x := range validNodes(n.Value("do")) {
		c.mark(x, added)
	}
	for _, b := range Dicts(asList(n.Value("br"))) {
		for _, x := range validNodes(b.Value("do")) {
			c.mark(x, added)
		}
	}
}

func (c *LogicDiffCounts) list(before, after any) {
	a, b := validNodes(before), validNodes(after)
	ka := make([]string, len(a))
	for i, n := range a {
		ka[i] = logicKey(n)
	}
	kb := make([]string, len(b))
	for i, n := range b {
		kb[i] = logicKey(n)
	}
	i, j := 0, 0
	label := func(x jsonval.Dict) string {
		if l := Str(x, "l"); l != "" {
			return l
		}
		return Str(x, "c")
	}
	gap := func(ui, uj int) {
		olds, news := a[i:ui], b[j:uj]
		used := map[int]bool{}
		match := map[int]int{}
		wants := []func(x, y jsonval.Dict) bool{
			func(x, y jsonval.Dict) bool { return Str(x, "t") == Str(y, "t") && Str(x, "in") == Str(y, "in") },
			func(x, y jsonval.Dict) bool { return Str(x, "t") == Str(y, "t") && label(x) == label(y) },
		}
		for _, want := range wants {
			from := 0
			for k, n := range news {
				if _, ok := match[k]; ok {
					continue
				}
				for o := from; o < len(olds); o++ {
					if !used[o] && want(olds[o], n) {
						used[o] = true
						match[k] = o
						from = o + 1
						break
					}
				}
			}
		}
		for o, n := range olds {
			if !used[o] {
				c.mark(n, false)
			}
		}
		for k, n := range news {
			if o, ok := match[k]; ok {
				c.pair(olds[o], n)
			} else {
				c.mark(n, true)
			}
		}
		i, j = ui, uj
	}
	for _, p := range lcsPairs(ka, kb) {
		gap(p[0], p[1])
		c.pair(a[p[0]], b[p[1]])
		i, j = p[0]+1, p[1]+1
	}
	gap(len(a), len(b))
}

func (c *LogicDiffCounts) pair(a, b jsonval.Dict) {
	changed := false
	for _, f := range logicFields {
		if !sameJSON(a.Value(f), b.Value(f)) {
			changed = true
		}
	}
	_, aDo := a.Value("do").([]any)
	_, bDo := b.Value("do").([]any)
	if aDo || bDo {
		c.list(a.Value("do"), b.Value("do"))
	}
	_, aBr := a.Value("br").([]any)
	_, bBr := b.Value("br").([]any)
	if aBr || bBr {
		if c.branches(asList(a.Value("br")), asList(b.Value("br"))) {
			changed = true
		}
	}
	switch {
	case changed:
		c.Changed++
	case !sameJSON(a.Value("line"), b.Value("line")) || !sameJSON(a.Value("file"), b.Value("file")):
		c.Moved++
	}
}

// branches lays the branches of a decision or a fork over each other, matched by their guard, else by their place,
// and says whether the node changed by them (a guard, an error branch, a branch that came or went).
func (c *LogicDiffCounts) branches(before, after []any) bool {
	var a, b []jsonval.Dict
	for _, x := range before {
		if d, ok := x.(jsonval.Dict); ok {
			a = append(a, d)
		}
	}
	for _, x := range after {
		if d, ok := x.(jsonval.Dict); ok {
			b = append(b, d)
		}
	}
	ka := make([]string, len(a))
	for k, x := range a {
		ka[k] = Str(x, "g")
	}
	kb := make([]string, len(b))
	for k, x := range b {
		kb[k] = Str(x, "g")
	}
	changed := false
	i, j := 0, 0
	flush := func(ui, uj int) {
		for ; i < ui && j < uj; i, j = i+1, j+1 {
			changed = true
			c.list(a[i].Value("do"), b[j].Value("do"))
		}
		for ; i < ui; i++ {
			changed = true
			for _, x := range validNodes(a[i].Value("do")) {
				c.mark(x, false)
			}
		}
		for ; j < uj; j++ {
			changed = true
			for _, x := range validNodes(b[j].Value("do")) {
				c.mark(x, true)
			}
		}
	}
	for _, p := range lcsPairs(ka, kb) {
		flush(p[0], p[1])
		if !sameJSON(a[p[0]].Value("v"), b[p[1]].Value("v")) {
			changed = true
		}
		c.list(a[p[0]].Value("do"), b[p[1]].Value("do"))
		i, j = p[0]+1, p[1]+1
	}
	flush(len(a), len(b))
	return changed
}

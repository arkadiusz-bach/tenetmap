// Command anonymize anonymizes an export of Tenetmap in place before it goes into the repository
// (examples/update-tenetmap.sh).
//
//   - People: the names in `git config user.name` (the maintainer who runs it, whole name and each part) and the
//     lines `Name = role` of examples/anonymize.local (kept out of git) become their role, by default "właściciel"
//     for the maintainer. Names of agents stay.
//   - Home directories: ~/dir and /home/user/dir become a general description of the folder; the paths of
//     Tenetmap's own configuration (~/.config/tenetmap, ~/.local/bin), which the documentation names, stay.
//
// Usage, from the root of the repository: go run ./examples/anonymize DIR. It rewrites the text files of DIR and
// checks that project.json stays valid JSON.
package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

var folders = map[string]string{
	"tenetmap-views":   "‹laboratorium widoków, poza repozytorium›",
	"tenetmap-backups": "‹katalog kopii zapasowych›",
	"tenetmap-lab":     "‹katalog roboczy poza repozytorium›",
	"tenetmap-audit":   "‹katalog roboczy poza repozytorium›",
	"crease":           "‹repozytorium projektu Crease›",
	"mapaprojektu":     "‹repozytorium Tenetmap›",
}

var keep = map[string]bool{".config": true, ".local": true}

var home = regexp.MustCompile(`(?:~|/home/[A-Za-z0-9._-]+)/([A-Za-z0-9._-]+)`)

// local is the file of further names, beside this command's folder.
const local = "examples/anonymize.local"

type pair struct{ who, role string }

func people() []pair {
	seen := map[pair]bool{}
	add := func(p pair) { seen[p] = true }
	if out, err := exec.Command("git", "config", "user.name").Output(); err == nil {
		if name := strings.TrimSpace(string(out)); name != "" {
			add(pair{name, "właściciel"})
			for _, part := range strings.Fields(name) {
				if utf8.RuneCountInString(part) > 2 {
					add(pair{part, "właściciel"})
				}
			}
		}
	}
	if b, err := os.ReadFile(local); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if !strings.Contains(line, "=") || strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") {
				continue
			}
			who, role, _ := strings.Cut(line, "=")
			who, role = strings.TrimSpace(who), strings.TrimSpace(role)
			if who != "" && role != "" {
				add(pair{who, role})
			}
		}
	}
	pairs := make([]pair, 0, len(seen))
	for p := range seen {
		pairs = append(pairs, p)
	}
	// Longer names first, so the whole name goes before its parts.
	sort.Slice(pairs, func(i, j int) bool {
		li, lj := utf8.RuneCountInString(pairs[i].who), utf8.RuneCountInString(pairs[j].who)
		if li != lj {
			return li > lj
		}
		return pairs[i].who+"\x00"+pairs[i].role < pairs[j].who+"\x00"+pairs[j].role
	})
	return pairs
}

func homeDir(m string) string {
	folder := home.FindStringSubmatch(m)[1]
	if keep[folder] {
		return m
	}
	if d, ok := folders[folder]; ok {
		return d
	}
	if strings.HasPrefix(folder, ".") {
		return "‹katalog domowy›"
	}
	return "‹katalog poza repozytorium›"
}

func wordy(r rune) bool { return r == '_' || r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// replaceWord replaces who with role where it stands as a whole word: no letter, digit, _ or - right before or after
// it, so a module path (github.com/<login>/tenetmap) in lower case stays as it is.
func replaceWord(text, who, role string) string {
	var b strings.Builder
	i := 0
	for {
		j := strings.Index(text[i:], who)
		if j < 0 {
			b.WriteString(text[i:])
			return b.String()
		}
		j += i
		end := j + len(who)
		before, _ := utf8.DecodeLastRuneInString(text[:j])
		after, _ := utf8.DecodeRuneInString(text[end:])
		ok := (j == 0 || !wordy(before)) && (end == len(text) || !wordy(after))
		if ok {
			b.WriteString(text[i:j])
			b.WriteString(role)
			i = end
			continue
		}
		_, size := utf8.DecodeRuneInString(text[j:])
		b.WriteString(text[i : j+size])
		i = j + size
	}
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./examples/anonymize DIR")
		os.Exit(2)
	}
	root := os.Args[1]
	names := people()
	changed := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !(strings.HasSuffix(path, ".md") || strings.HasSuffix(path, ".json")) {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(b)
		next := home.ReplaceAllStringFunc(text, homeDir)
		for _, p := range names {
			next = replaceWord(next, p.who, p.role)
		}
		if next == text {
			return nil
		}
		changed++
		return os.WriteFile(path, []byte(next), 0o644)
	})
	if err == nil {
		var b []byte
		if b, err = os.ReadFile(filepath.Join(root, "project.json")); err == nil && !json.Valid(b) {
			err = fmt.Errorf("%s is no longer valid JSON", filepath.Join(root, "project.json"))
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Anonymized %d files in %s.\n", changed, root)
}

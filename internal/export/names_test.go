package export

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSafeNames(t *testing.T) {
	cases := map[string]string{
		"Réunion d'été":        "Réunion d'été",
		"e\u0301te\u0301":      "été",
		"日本語 🎉":                "日本語 🎉",
		`a/b\c:d*e?f"g<h>i|j`:  "a-b-c-d-e-f-g-h-i-j",
		"Quoi ?":               "Quoi",
		"ligne\nsuivante\x1b":  "lignesuivante",
		".caché":               "caché",
		"fin. . ":              "fin",
		"-rf":                  "rf",
		".":                    "sans titre",
		"..":                   "sans titre",
		"???":                  "sans titre",
		"":                     "sans titre",
		"../../etc/passwd":     "etc-passwd",
		"CON":                  "_CON",
		"nul.txt":              "_nul.txt",
		"com1":                 "_com1",
		"LPT¹":                 "_LPT¹",
		"Console":              "Console",
		"com12":                "com12",
		"facture\u202Egnp.exe": "facturegnp.exe",
		"v1.2":                 "v1.2",
		"invalide \xff fin":    "invalide  fin",
	}
	for title, expected := range cases {
		if name := safeName(title); name != expected {
			t.Errorf("safeName(%q) = %q, attendu %q", title, name, expected)
		}
	}
}

func TestDuplicatesAreNumbered(t *testing.T) {
	names := newUniqueNames(".md")
	for _, item := range [][2]string{
		{"Titre", "Titre.md"},
		{"titre", "titre (2).md"},
		{"Titre (2)", "Titre (2) (2).md"},
		{"TITRE", "TITRE (3).md"},
		{"É", "É.md"},
		{"é", "é (2).md"},
		{"Titre ?", "Titre (4).md"},
	} {
		if name := names.assign(item[0]); name != item[1] {
			t.Errorf("%q devient %q, attendu %q", item[0], name, item[1])
		}
	}
}

func TestLongNamesFitAndStayValid(t *testing.T) {
	names := newUniqueNames(".md")
	seen := map[string]bool{}
	for _, letter := range []string{"a", "é", "日", "🎉"} {
		for range 12 {
			name := names.assign("x" + strings.Repeat(letter, 300))
			if len(name) > maximumNameLength || !utf8.ValidString(name) || !strings.HasSuffix(name, ".md") {
				t.Errorf("nom invalide, %d octets : %q", len(name), name)
			}
			if len(name) < maximumNameLength-4 {
				t.Errorf("nom trop raccourci : %d octets", len(name))
			}
			if seen[name] {
				t.Errorf("nom en double : %q", name)
			}
			seen[name] = true
		}
	}
}

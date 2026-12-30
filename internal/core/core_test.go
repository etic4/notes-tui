package core

import "testing"

func TestSortKeyIgnoresCaseAndAccents(t *testing.T) {
	cases := map[string]string{"Été": "ete", "ÇA": "ca", "Œuvre": "oeuvre", "zoo": "zoo"}
	for text, expected := range cases {
		if key := SortKey(text); key != expected {
			t.Errorf("SortKey(%q) = %q, attendu %q", text, key, expected)
		}
	}
}

func TestCleanNameKeepsOneSafeLine(t *testing.T) {
	if name := cleanName("  Réunion\n\x1b[31m budget\t "); name != "Réunion [31m budget" {
		t.Errorf("nom inattendu : %q", name)
	}
}

func TestCleanBodyNormalizesLineEndings(t *testing.T) {
	if body := cleanBody("un\r\ndeux\rtrois"); body != "un\ndeux\ntrois" {
		t.Errorf("contenu inattendu : %q", body)
	}
}

func TestPriorityCycles(t *testing.T) {
	priority := PriorityNone
	for range 4 {
		priority = priority.Next()
	}
	if priority != PriorityNone {
		t.Errorf("le cycle s'arrête sur %v", priority)
	}
}

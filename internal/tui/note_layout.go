package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"notes-tui/internal/core"
)

// contextLines est le nombre de lignes gardées au-dessus d'une correspondance.
const contextLines = 2

// layoutHeading prépare le titre et la date d'une note, suivis d'une ligne vide.
func layoutHeading(note core.Note, highlights core.Highlights, width int) []string {
	details := "Modifiée le " + note.UpdatedAt.Format(dateFormat)
	if note.Priority != core.PriorityNone {
		details += " · priorité " + note.Priority.Label()
	}
	title := highlightText(note.Title, highlights.Title, styleTitle)
	lines := strings.Split(lipgloss.Wrap(title, max(1, width), ""), "\n")
	return append(lines, styleFaint.Render(details), "")
}

// layoutAroundMatch prépare une note dont le contenu commence un peu avant la
// première correspondance. Seules les lignes utiles sont mises en page.
func layoutAroundMatch(note core.Note, highlights core.Highlights, width, rows int) []string {
	lines := layoutHeading(note, highlights, width)
	isMatchInBody := len(highlights.Title) == 0 && len(highlights.Body) > 0
	if !isMatchInBody {
		return append(lines, wrapHighlighted(note.Body, highlights.Body, width, rows)...)
	}

	match := highlights.Body[0]
	start := startOfParagraphs(note.Body, match.Start, contextLines)
	end := endOfParagraph(note.Body, match.End)
	around := wrapHighlighted(note.Body[start:end], shiftSpans(highlights.Body, start, end), width, 0)
	firstLine := max(0, firstHighlightedLine(around)-contextLines)
	if start > 0 || firstLine > 0 {
		lines = append(lines, styleFaint.Render("…"))
	}
	lines = append(lines, around[firstLine:]...)
	if end < len(note.Body) {
		following := shiftSpans(highlights.Body, end+1, len(note.Body))
		lines = append(lines, wrapHighlighted(note.Body[end+1:], following, width, rows)...)
	}
	return lines
}

// startOfParagraphs recule jusqu'au début du paragraphe, puis de quelques
// paragraphes de plus.
func startOfParagraphs(text string, position, extraParagraphs int) int {
	start := strings.LastIndexByte(text[:position], '\n') + 1
	for range extraParagraphs {
		if start == 0 {
			break
		}
		start = strings.LastIndexByte(text[:start-1], '\n') + 1
	}
	return start
}

func endOfParagraph(text string, position int) int {
	if length := strings.IndexByte(text[position:], '\n'); length >= 0 {
		return position + length
	}
	return len(text)
}

// shiftSpans garde les morceaux situés dans [start, end[ et les exprime par
// rapport à start.
func shiftSpans(spans []core.TextSpan, start, end int) []core.TextSpan {
	var shifted []core.TextSpan
	for _, span := range spans {
		if span.Start >= start && span.End <= end {
			shifted = append(shifted, core.TextSpan{Start: span.Start - start, End: span.End - start})
		}
	}
	return shifted
}

// wrapHighlighted coupe un texte à la largeur voulue, avec ses
// correspondances en évidence. Une limite nulle signifie : tout le texte.
func wrapHighlighted(text string, spans []core.TextSpan, width, limit int) []string {
	var lines []string
	position := 0
	for paragraph := range strings.SplitSeq(text, "\n") {
		end := position + len(paragraph)
		// Les morceaux sont dans l'ordre : on avance dans les deux à la fois.
		inside := 0
		for inside < len(spans) && spans[inside].End <= end {
			inside++
		}
		if inside == 0 {
			lines = append(lines, wrapLines(paragraph, width, 0)...)
		} else {
			marked := highlightText(paragraph, shiftSpans(spans[:inside], position, end), lipgloss.NewStyle())
			lines = append(lines, strings.Split(lipgloss.Wrap(marked, max(1, width), ""), "\n")...)
			spans = spans[inside:]
		}
		if limit > 0 && len(lines) >= limit {
			return lines[:limit]
		}
		position = end + 1
	}
	return lines
}

// highlightText met en évidence les correspondances d'un texte. Chaque
// morceau passe par printable avant de recevoir ses couleurs.
func highlightText(text string, spans []core.TextSpan, base lipgloss.Style) string {
	var marked strings.Builder
	writePlain := func(plain string) {
		if plain != "" {
			marked.WriteString(base.Render(printable(plain)))
		}
	}
	position := 0
	for _, span := range spans {
		writePlain(text[position:span.Start])
		marked.WriteString(styleMatch.Render(printable(text[span.Start:span.End])))
		position = span.End
	}
	writePlain(text[position:])
	return marked.String()
}

// firstHighlightedLine renvoie la première ligne en couleur. Le texte d'une
// note ne peut pas en contenir : printable retire ses caractères de contrôle.
func firstHighlightedLine(lines []string) int {
	for index, line := range lines {
		if strings.IndexByte(line, ansi.ESC) >= 0 {
			return index
		}
	}
	return 0
}

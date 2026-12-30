package tui

import "charm.land/lipgloss/v2"

// Seules les seize couleurs du terminal sont utilisées : l'application suit
// ainsi le thème choisi par l'utilisateur, clair ou sombre.
var (
	styleTitle    = lipgloss.NewStyle().Bold(true)
	styleFaint    = lipgloss.NewStyle().Faint(true)
	styleSelected = lipgloss.NewStyle().Reverse(true)
	styleInactive = lipgloss.NewStyle().Bold(true)
	styleMatch    = lipgloss.NewStyle().Foreground(lipgloss.Black).Background(lipgloss.Yellow)
	styleKey      = lipgloss.NewStyle().Foreground(lipgloss.Cyan)
	styleError    = lipgloss.NewStyle().Foreground(lipgloss.Red)
	styleSuccess  = lipgloss.NewStyle().Foreground(lipgloss.Green)
)

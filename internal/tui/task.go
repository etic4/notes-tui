package tui

import (
	"context"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// backgroundTask est un travail long qui lit la base sans bloquer l'écran.
// Un seul s'exécute à la fois : en commencer un autre annule le précédent.
type backgroundTask struct {
	cancelCurrent context.CancelFunc
	running       sync.Mutex // Tenu tant que le travail lit la base.
}

// begin annule le travail précédent et prépare le suivant. Bubble Tea
// exécute la commande renvoyée en arrière-plan.
func (task *backgroundTask) begin(delay time.Duration, work func(context.Context) tea.Msg) tea.Cmd {
	task.cancel()
	ctx, cancel := context.WithCancel(context.Background())
	task.cancelCurrent = cancel
	return func() tea.Msg {
		defer cancel()
		select {
		case <-time.After(delay):
		case <-ctx.Done():
		}
		task.running.Lock()
		defer task.running.Unlock()
		// Même annulé, le travail est appelé : il s'arrête aussitôt et peut
		// le faire savoir.
		return work(ctx)
	}
}

// cancel demande l'arrêt du travail, sans attendre.
func (task *backgroundTask) cancel() {
	if task.cancelCurrent != nil {
		task.cancelCurrent()
	}
}

// stop annule le travail et attend qu'il ait cessé de lire la base.
func (task *backgroundTask) stop() {
	task.cancel()
	task.running.Lock()
	defer task.running.Unlock()
}

// La commande notes ouvre l'application de prise de notes.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"notes-tui/internal/search"
	"notes-tui/internal/tui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "notes :", err)
		os.Exit(1)
	}
}

func run() error {
	directory := flag.String("dossier", "", "dossier des données (par défaut ~/.local/share/notes)")
	flag.Parse()

	if *directory == "" {
		defaultDirectory, err := defaultDataDirectory()
		if err != nil {
			return err
		}
		*directory = defaultDirectory
	}
	files, err := openDataDirectory(*directory)
	if err != nil {
		return err
	}

	// SIGHUP est envoyé quand la fenêtre du terminal se ferme.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGHUP, syscall.SIGTERM)
	defer stop()
	return tui.Run(ctx, files, search.Engine{})
}

// defaultDataDirectory suit l'usage de Linux : XDG_DATA_HOME s'il est défini,
// sinon ~/.local/share.
func defaultDataDirectory() (string, error) {
	if dataHome := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dataHome) {
		return filepath.Join(dataHome, "notes"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "notes"), nil
}

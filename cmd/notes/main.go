// La commande notes ouvre l'application de prise de notes.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"notes-tui/internal/export"
	"notes-tui/internal/plugins"
	"notes-tui/internal/search"
	"notes-tui/internal/tui"
)

// version est remplacée à la compilation par le Makefile.
var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "notes :", err)
		os.Exit(1)
	}
}

func run() error {
	requestedDirectory := flag.String("dossier", "", "dossier des données (par défaut « donnees » à côté du programme s'il existe, sinon ~/.local/share/notes)")
	showsVersion := flag.Bool("version", false, "afficher la version")
	flag.Parse()

	if *showsVersion {
		fmt.Println("notes", version)
		return nil
	}
	places, err := chooseLocations(*requestedDirectory, os.Executable)
	if err != nil {
		return err
	}
	files, err := openDataDirectory(places.data)
	if err != nil {
		return err
	}

	// SIGHUP est envoyé quand la fenêtre du terminal se ferme.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGHUP, syscall.SIGTERM)
	defer stop()
	exporter := export.NewExporter()
	return tui.Run(ctx, tui.Components{
		Vault:    files,
		Engine:   search.Engine{},
		Exporter: exporter,
		Plugins:  plugins.NewHost(places.plugins, exporter),
	})
}

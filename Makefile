# Commandes courantes du projet. « make » seul affiche cette liste.

BINARY  := notes
PACKAGE := ./cmd/notes

# Numéro affiché par « notes -version ».
VERSION ?= $(or $(shell git describe --tags --always --dirty 2>/dev/null),dev)

# « make install » écrit dans $(DESTDIR)$(PREFIX)/bin. DESTDIR sert aux outils
# qui préparent un paquet, comme .deb ou .rpm.
PREFIX  ?= $(HOME)/.local
DESTDIR ?=

# Dossier de la clé USB pour « make portable ». Le shell le lit dans son
# environnement : un nom avec des espaces ou des guillemets reste intact.
export DEST ?=

# Dossier où « make release » range ses archives.
DIST ?= dist

# L'application est entièrement en Go : aucun compilateur C n'est nécessaire.
export CGO_ENABLED := 0

.DEFAULT_GOAL := help
.PHONY: help build run test bench format check install portable require-destination release clean

help: ## Afficher cette liste
	@awk -F ':.*## ' '/^[a-z]+:.*## / { printf "  make %-9s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

build: ## Compiler le programme dans ./notes
	go build -trimpath -ldflags='-s -w -X main.version=$(VERSION)' -o "$(BINARY)" $(PACKAGE)

run: build ## Compiler puis lancer l'application
	"$(abspath $(BINARY))"

test: ## Lancer tous les tests
	go test ./...

bench: ## Mesurer base, recherche et export avec 10 000 notes
	go test -run '^$$' -bench . ./internal/storage ./internal/search ./internal/export

format: ## Mettre le code en forme
	gofmt -w cmd internal

check: ## Vérifier la mise en forme, le code et les tests
	@unformatted="$$(gofmt -l cmd internal)"; \
	if [ -n "$$unformatted" ]; then \
		echo "À mettre en forme avec « make format » :"; \
		echo "$$unformatted"; \
		exit 1; \
	fi
	go vet ./...
	go test ./...

install: build ## Installer dans ~/.local/bin, ou PREFIX=/chemin
	install -D -m 755 "$(BINARY)" "$(DESTDIR)$(PREFIX)/bin/notes"

# Relancer cette commande sur la même clé met à jour le programme. Le dossier
# « donnees » est créé s'il manque, et n'est jamais modifié ensuite. cp est
# préféré à install, qui change des droits que FAT32 et exFAT ne gèrent pas.
portable: require-destination build ## Copier sur une clé : DEST=/chemin/de/la/cle
	@set -e; \
	target="$$DEST/notes"; \
	mkdir -p -- "$$target"; \
	(umask 077; mkdir -p -- "$$target/donnees"); \
	cp -- "$(BINARY)" "$$target/notes.nouveau"; \
	mv -f -- "$$target/notes.nouveau" "$$target/notes"; \
	if [ ! -x "$$target/notes" ]; then \
		echo "Le programme est copié, mais ce disque interdit de le lancer."; \
		echo "C'est le cas d'une clé FAT32 sous Ubuntu : formatez-la plutôt en exFAT."; \
		exit 1; \
	fi; \
	echo "Prêt : $$target/notes"

require-destination:
	@if [ -z "$$DEST" ] || [ ! -d "$$DEST" ]; then \
		echo "Indiquez le dossier de la clé, qui doit exister : make portable DEST=/chemin/de/la/cle"; \
		exit 1; \
	fi

# Le numéro doit être donné : celui de git describe ne désigne pas une version.
release: ## Préparer les archives d'une version : VERSION=v0.1.0
	@sh outils/release.sh "$(if $(filter command environment,$(firstword $(origin VERSION))),$(VERSION))" "$(DIST)"

clean: ## Supprimer le programme compilé
	rm -f "$(BINARY)"

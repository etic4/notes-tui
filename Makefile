# Commandes courantes du projet. « make » seul affiche cette liste.

BINARY      := notes
PACKAGE     := ./cmd/notes
INSTALL_DIR := $(HOME)/.local/bin

# L'application est entièrement en Go : aucun compilateur C n'est nécessaire.
export CGO_ENABLED := 0

.DEFAULT_GOAL := help
.PHONY: help build run test bench format check install clean

help: ## Afficher cette liste
	@awk -F ':.*## ' '/^[a-z]+:.*## / { printf "  make %-9s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

build: ## Compiler le programme dans ./notes
	go build -trimpath -ldflags='-s -w' -o $(BINARY) $(PACKAGE)

run: build ## Compiler puis lancer l'application
	./$(BINARY)

test: ## Lancer tous les tests
	go test ./...

bench: ## Mesurer la base et la recherche avec 10 000 notes
	go test -run '^$$' -bench . ./internal/storage ./internal/search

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

install: build ## Installer le programme dans ~/.local/bin
	install -D -m 755 $(BINARY) $(INSTALL_DIR)/$(BINARY)

clean: ## Supprimer le programme compilé
	rm -f $(BINARY)

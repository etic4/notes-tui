# Notes

Application de prise de notes pour le terminal : des carnets, des notes, et une base chiffrée par une phrase de passe.

## Installer

Il faut Go 1.27.5 ou plus récent. Aucun compilateur C n'est nécessaire.

```sh
make build
./notes
```

`make install` place le programme dans `~/.local/bin`. `make` seul affiche toutes les commandes.

Les données sont dans `~/.local/share/notes`, ou dans le dossier donné par `-dossier`.

## Touches

| Touche | Action |
| --- | --- |
| Flèches ou `j` `k` | Se déplacer |
| `Entrée` / `Échap` | Entrer / revenir en arrière |
| `n` | Créer un carnet ou une note |
| `e` / `E` | Modifier ici / dans l'éditeur externe (`$VISUAL`, puis `$EDITOR`, puis `vi`) |
| `r` | Renommer |
| `s` | Changer de tri |
| `p` | Changer la priorité |
| `d` | Supprimer, après confirmation |
| `P` | Changer de phrase de passe, depuis la liste des carnets |
| `?` | Afficher l'aide |
| `q` | Quitter |

Dans l'éditeur, `Échap` enregistre et ferme, `Ctrl+Q` abandonne les modifications. Le texte est aussi enregistré toutes les cinq secondes.

## Sécurité et sauvegarde

- Sauvegardez `notes.db` **et** `notes.key`, application fermée. L'un sans l'autre est inutilisable.
- Une phrase de passe oubliée ne peut pas être retrouvée.
- Une ancienne copie de `notes.key` s'ouvre toujours avec l'ancienne phrase de passe.
- Le chiffrement cache le contenu, mais ne détecte pas un fichier modifié par un tiers.
- L'éditeur externe reçoit le texte en clair, dans `/dev/shm` si possible. Le fichier est ensuite effacé, mais certains éditeurs gardent leurs propres traces, comme l'historique d'annulation de Vim.

## Organisation du code

| Paquet | Rôle |
| --- | --- |
| `cmd/notes` | Démarrage et assemblage |
| `internal/core` | Carnets, notes, tris et événements |
| `internal/vault` | Phrase de passe et `notes.key` |
| `internal/storage` | Base SQLite chiffrée et migrations |
| `internal/tui` | Écrans et touches |

Deux points d'accroche attendent les plugins : `core.EventBus`, qui annonce chaque changement, et `actionRegistry` dans `internal/tui/actions.go`, qui relie les touches aux actions.

## Vérifier

```sh
make check
make bench
```

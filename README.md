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
| `/` | Chercher |
| `P` | Changer de phrase de passe, depuis la liste des carnets |
| `?` ou `F1` | Afficher l'aide |
| `q` | Quitter |

Dans l'éditeur, `Échap` enregistre et ferme, `Ctrl+Q` abandonne les modifications. Le texte est aussi enregistré toutes les cinq secondes.

## Chercher

`/` ouvre la recherche, dans tous les carnets depuis la liste des carnets, sinon dans le carnet ouvert. Les résultats arrivent pendant la saisie : flèches pour choisir, `Entrée` pour lire, `Échap` pour revenir.

- `Tab` bascule entre ce carnet et tous les carnets.
- `Ctrl+T` change de mode :
  - **floue** : des lettres peuvent manquer (`renion` trouve « réunion »). Tous les mots saisis doivent être dans le titre, ou sur une même ligne du contenu, dans n'importe quel ordre. Les initiales d'un titre fonctionnent aussi ;
  - **exacte** : la saisie telle quelle, même au milieu d'un mot, sans tenir compte des majuscules ni des accents ;
  - **exacte stricte** : majuscules et accents compris.

La liste montre les 100 meilleurs résultats, un par note, et indique combien de notes correspondent. Il n'y a pas d'index : les notes sont relues à chaque recherche, en 0,15 s au plus pour 10 000 notes de 1 300 caractères sur un Core i5-10600.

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
| `internal/search` | Recherche floue et exacte, classement |
| `internal/tui` | Écrans et touches |

Trois points d'accroche attendent les plugins : `core.EventBus`, qui annonce chaque changement, `core.SearchEngine`, que peut remplacer un autre moteur de recherche, et `actionRegistry` dans `internal/tui/actions.go`, qui relie les touches aux actions.

## Vérifier

```sh
make check
make bench
```

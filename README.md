# Notes

Application de prise de notes pour le terminal : des carnets, des notes, et une base chiffrée par une phrase de passe.

## Installer

Pour Linux, sur x86_64 ou aarch64. **Aucune version n'est encore publiée** : d'ici là, le script s'arrête en le disant, et il faut [compiler le programme](#compiler).

```sh
curl -fsSLO https://raw.githubusercontent.com/etic4/notes-tui/main/install.sh
less install.sh
sh install.sh
```

Lisez le script avant de le lancer : c'est un programme venu d'Internet, qui s'exécute avec vos droits. Il n'utilise jamais `sudo` et ne modifie pas les réglages de votre shell. Le programme va dans `~/.local/bin` ; si ce dossier n'est pas dans votre `PATH`, le script affiche la ligne à ajouter.

- **Mettre à jour** : relancez `sh install.sh`. Seul le programme est remplacé, et l'ancien reste en place si quelque chose échoue.
- **Choisir une version** : `sh install.sh --version v0.1.0`.
- **Installer ailleurs** : `PREFIX=/chemin sh install.sh` place le programme dans `/chemin/bin`. Redonnez le même `PREFIX` pour mettre à jour ou désinstaller.
- **Désinstaller** : `sh install.sh --uninstall`. Vos notes et vos plugins restent ; le script indique où.

Le script compare chaque archive à sa somme SHA-256. Cela détecte un téléchargement abîmé, **pas un dépôt compromis** : les sommes viennent du même endroit que les archives.

## Compiler

Il faut Go 1.27.5 ou plus récent. Aucun compilateur C n'est nécessaire.

```sh
git clone https://github.com/etic4/notes-tui
cd notes-tui
make build
./notes
```

`make install` place le programme dans `~/.local/bin`. `make` seul affiche toutes les commandes.

Pour préparer un paquet, `make install` accepte `PREFIX`, `DESTDIR` et `VERSION` : `make install DESTDIR=/tmp/paquet PREFIX=/usr VERSION=1.0`. `notes -version` affiche ce numéro. Une mise à jour ne remplace que le programme, jamais les données.

## Où sont les données

L'aide (`?`) affiche le dossier utilisé. C'est, dans l'ordre :

1. celui donné par `-dossier` ;
2. `donnees`, à côté du programme, si ce dossier existe : c'est le mode portable ;
3. `$XDG_DATA_HOME/notes`, si cette variable est définie ;
4. `~/.local/share/notes`.

## Sur une clé USB

Le mode portable existe pour Linux seulement.

```sh
make portable DEST=/media/moi/MA_CLE
```

Cette commande crée `notes/notes`, le programme, et `notes/donnees`, vide. Relancée sur la même clé, elle met à jour le programme sans toucher aux données. Les plugins se placent dans `notes/plugins`.

- **Format de la clé** : préférez exFAT. Ubuntu monte les clés FAT32 avec l'option `showexec`, qui interdit de lancer un programme sans extension `.exe`, `.com` ou `.bat` ; `make portable` le signale. ext4 convient aussi, mais les fichiers y appartiennent à un utilisateur précis : sur un autre ordinateur, ils peuvent être illisibles.
- **Emporter des notes existantes** : fermez l'application, puis copiez ensemble `notes.db` et `notes.key` dans `notes/donnees`, tant que ce dossier est vide. Les deux copies vivent ensuite séparément : rien ne les synchronise.
- **Retirer la clé** : quittez l'application, puis éjectez la clé depuis le gestionnaire de fichiers avant de la débrancher.
- **Sauvegarder** : gardez ailleurs une copie de `notes.db` et de `notes.key`. Une clé USB se perd et s'use.
- **Clé perdue** : seule la phrase de passe protège alors vos notes, et celui qui trouve la clé peut essayer autant de phrases qu'il veut. Choisissez-la longue.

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
| `Espace` | Sélectionner un carnet ou une note pour l'export |
| `x` | Exporter la sélection, sinon l'élément courant |
| `/` | Chercher |
| `:` | Commandes et réglages des plugins |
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

## Exporter en Markdown

`x` exporte la sélection faite avec `Espace`, sinon le carnet ou la note où l'on se trouve. La dernière ligne demande le dossier de destination, `~/notes-export` au départ.

**Les fichiers exportés sont en clair** : la phrase de passe ne les protège plus.

- Des notes deviennent des fichiers `.md` dans ce dossier. Un carnet devient un sous-dossier.
- Les noms viennent des titres, sans les caractères que refusent les clés USB. Deux titres identiques donnent `Titre.md` et `Titre (2).md`. Ce numéro suit l'ordre de création dans le carnet : il ne dépend pas de ce qui est exporté.
- `Tab` ajoute ou retire l'en-tête YAML : titre, carnet, priorité et dates.
- Si des fichiers existent déjà, une seule question demande s'il faut les remplacer. Les autres fichiers du dossier ne sont jamais touchés.
- `Échap` interrompt un export en cours. Les fichiers déjà écrits restent, et sont complets.

La sélection ne sert qu'à l'export : supprimer, renommer et changer la priorité n'agissent que sur l'élément courant. Elle se vide avec `Échap`, en quittant la liste, ou après un export réussi.

## Plugins

Des plugins écrits en Lua peuvent ajouter des commandes, réagir aux changements et ajouter des formats d'export. Aucun n'est installé au départ. `:` montre leurs commandes, `Tab` les plugins eux-mêmes.

Un plugin ne s'exécute qu'avec votre accord, redemandé si son code change. **Un plugin autorisé peut lire et modifier toutes vos notes**, mais n'a accès ni aux fichiers, ni au réseau.

[docs/plugins.md](docs/plugins.md) explique comment en installer et en écrire.

## Sécurité et sauvegarde

- Sauvegardez `notes.db` **et** `notes.key`, application fermée. L'un sans l'autre est inutilisable.
- Une phrase de passe oubliée ne peut pas être retrouvée.
- Une ancienne copie de `notes.key` s'ouvre toujours avec l'ancienne phrase de passe.
- Le chiffrement cache le contenu, mais ne détecte pas un fichier modifié par un tiers.
- L'éditeur externe reçoit le texte en clair, dans `/dev/shm` si possible. Le fichier est ensuite effacé, mais certains éditeurs gardent leurs propres traces, comme l'historique d'annulation de Vim.

## Organisation du code

| Paquet | Rôle |
| --- | --- |
| `cmd/notes` | Démarrage, choix du dossier des données et assemblage |
| `internal/core` | Carnets, notes, tris et événements |
| `internal/vault` | Phrase de passe et `notes.key` |
| `internal/storage` | Base SQLite chiffrée et migrations |
| `internal/search` | Recherche floue et exacte, classement |
| `internal/export` | Noms de fichiers, Markdown et écriture |
| `internal/plugins` | Plugins Lua : accord, isolation, fonctions offertes |
| `internal/tui` | Écrans et touches |

`search`, `export`, `plugins` et `tui` ne dépendent que de `core`, et ne se connaissent pas entre eux.

## Vérifier

```sh
make check
make bench
```

## Préparer une version

```sh
make release VERSION=v0.1.0
```

Cette commande crée dans `dist` une archive par architecture et `SHA256SUMS`. Elle ne publie rien. Avec la même version de Go et les mêmes outils, le même commit donne les mêmes octets. Chaque archive contient le programme, cette documentation, les exemples de plugins et les licences des bibliothèques incluses.

Le script d'installation attend ces trois fichiers dans une release GitHub dont le tag est le numéro de version. Pour l'essayer avant de publier :

```sh
NOTES_SOURCE="$PWD/dist" PREFIX=/tmp/essai sh install.sh
```

## Licence

Copyright © 2026 etica. Ce programme est distribué sous licence GPL-3.0 (`GPL-3.0-only`), sans aucune garantie : vous pouvez l'utiliser, le modifier et le redistribuer, à condition que les versions distribuées restent sous cette licence, avec leur code source. Le texte complet est dans [LICENSE](LICENSE).

Les bibliothèques incluses gardent leurs propres licences, MIT, BSD ou MIT-0, compatibles avec la GPL-3.0. Leurs textes accompagnent chaque archive, dans `licences`.

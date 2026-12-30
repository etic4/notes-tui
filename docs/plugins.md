# Écrire un plugin

Un plugin ajoute des commandes, réagit à ce qui se passe dans les notes, ou ajoute un format d'export. Il s'écrit en Lua 5.1.

Deux exemples sont dans [exemples/plugins](../exemples/plugins) : `statistiques` compte les notes et les mots d'un carnet, `journal` ouvre la note du jour.

## Installer un plugin

Chaque plugin est un dossier qui contient un fichier `main.lua`. L'application les cherche ici :

- en mode portable, dans `plugins`, à côté du programme ;
- sinon dans `$XDG_CONFIG_HOME/notes/plugins`, ou `~/.config/notes/plugins` si cette variable n'est pas définie.

```sh
mkdir -p ~/.config/notes/plugins
cp -r exemples/plugins/journal ~/.config/notes/plugins/
```

Relancez l'application, puis pressez `:`. `Tab` passe des commandes aux plugins ; `Entrée` lance une commande, autorise un plugin ou le désactive.

Le nom du dossier est celui du plugin : lettres sans accent, chiffres, `-` et `_`, 40 caractères au plus. Le changer revient à installer un autre plugin, sans accord et sans données.

## Accord

**Un plugin autorisé peut lire et modifier toutes vos notes.** Aucun ne s'exécute sans votre accord. Lisez son code avant d'accepter.

L'accord vaut pour le contenu exact de `main.lua`, reconnu par son empreinte SHA-256. Si le fichier change, l'accord est redemandé. C'est aussi vrai pour un plugin que vous êtes en train d'écrire.

Un plugin désactivé ne s'exécute plus, mais garde ses données. Les accords et les données sont dans la base chiffrée.

## Premier plugin

```lua
notes.register_command {
  name = "Saluer",
  description = "Affiche un message.",
  run = function()
    notes.message("Bonjour")
  end,
}
```

## Fonctions

Un plugin s'exécute à quatre moments, et chaque fonction n'est permise qu'à certains :

- **démarrage** : `main.lua` est lu, une fois ;
- **commande** : l'utilisateur l'a lancée ;
- **réaction** : un événement a eu lieu ;
- **export** : un format met une note en forme.

### Déclarer, au démarrage

| Fonction | Effet |
| --- | --- |
| `notes.register_command{name, description, run}` | Ajoute une commande. `run` est appelée sans argument. |
| `notes.on(événement, fonction)` | Appelle la fonction à chaque événement de ce type. |
| `notes.register_format{name, extension, render}` | Ajoute un format d'export. `render(note)` renvoie le contenu du fichier. |

### Lire, à tout moment

| Fonction | Résultat |
| --- | --- |
| `notes.notebooks()` | Liste de carnets, de A à Z : `id`, `name`, `note_count`. |
| `notes.list(id_carnet)` | Liste de notes, la plus récente d'abord, sans leur contenu : `id`, `notebook_id`, `title`, `priority`, `created_at`, `updated_at`. |
| `notes.read(id_note)` | La même table, avec `body`. `nil` si la note n'existe pas. |
| `notes.today()` | La date du jour : `"2026-12-30"`. |
| `notes.get_data(clé)` | Un texte conservé par ce plugin, ou `nil`. |

`priority` va de 0 (aucune) à 3 (haute). Les dates sont des textes, `"2026-12-30 21:15"`.

### Agir

| Fonction | Permise | Effet |
| --- | --- | --- |
| `notes.message(texte)` | partout sauf à l'export | Affiche une ligne. Dans une commande, seul le dernier message est montré, à la fin. |
| `notes.set_data(clé, valeur)` | partout sauf à l'export | Conserve un texte ou un nombre. `nil` l'efface. |
| `notes.current()` | commande | `notebook_id` et `note_id` de ce qui est à l'écran. Un champ absent vaut `nil`. |
| `notes.create(id_carnet, titre, contenu)` | commande | Crée une note et renvoie son `id`. Le contenu est facultatif. |
| `notes.save(id_note, titre, contenu)` | commande | Remplace le titre et le contenu. |
| `notes.set_priority(id_note, priorité)` | commande | Change la priorité. |
| `notes.open(id_note)` | commande | Ouvre la note quand la commande est finie. |

Un plugin ne peut supprimer ni note ni carnet, et ne peut pas créer de carnet. Aucun changement ne s'annule : `notes.save` remplace le texte précédent.

Une fonction qui échoue lève une erreur Lua, que `pcall` peut rattraper.

### Événements

`notebook.created`, `notebook.renamed`, `notebook.deleted`, `note.created`, `note.updated`, `note.deleted`, `notes.exported`.

La fonction reçoit une table avec `kind`, et selon le cas `notebook_id`, `note_id`, ou `directory` et `file_count` après un export.

```lua
notes.on("note.created", function(event)
  local count = (notes.get_data("créées") or 0) + 1
  notes.set_data("créées", count)
end)
```

- Les réactions s'exécutent après l'enregistrement, sans le ralentir. La note a pu changer ou disparaître entre-temps.
- Ce qu'un plugin modifie n'est pas annoncé aux plugins.
- Pendant la saisie, `note.updated` peut arriver toutes les cinq secondes.
- Les événements encore en attente quand l'application se ferme sont perdus.

### Formats d'export

`render` reçoit la table de `notes.read`, avec en plus `notebook`, le nom du carnet, et `has_metadata`, vrai si l'utilisateur veut un en-tête. Dans la question d'export, `Ctrl+T` change de format ; cette touche n'apparaît que s'il y en a plusieurs.

```lua
notes.register_format {
  name = "texte",
  extension = ".txt",
  render = function(note)
    return note.title .. "\n\n" .. note.body .. "\n"
  end,
}
```

L'extension est un point suivi de 1 à 10 lettres minuscules ou chiffres. Le nom a 20 caractères au plus. L'application choisit elle-même le nom des fichiers.

## Limites

Un plugin n'a accès ni aux fichiers, ni au réseau, ni aux autres programmes. Il dispose des fonctions de base de Lua et de `table`, `string` et `math`. Sont absents : `io`, `os`, `debug`, `package`, `coroutine`, `require`, `load`, `loadstring`, `loadfile`, `dofile`, `print`, `collectgarbage`, `getfenv`, `setfenv`. Un plugin tient donc dans un seul fichier.

| Limite | Valeur |
| --- | --- |
| Durée d'un appel | 2 secondes |
| Taille de `main.lua` | 256 Kio |
| Appels imbriqués | 200 |
| Texte fabriqué par `rep`, `gsub` ou `table.concat` | 16 Mio |
| Éléments d'une table utilisée comme liste | environ 1 million |
| Valeur de `set_data` | 1 Mio, avec une clé de 200 octets au plus |
| Commandes, formats | 50 et 10 par plugin |
| Événements en attente | 100, les suivants sont perdus |

- Une commande trop lente est interrompue, et le plugin reste actif. Une réaction trop lente met le plugin en erreur : elle recommencerait à chaque enregistrement. Ce qui était déjà enregistré le reste.
- Un plugin en erreur se relance en le désactivant puis en l'autorisant de nouveau, ou au prochain lancement.
- Un seul plugin s'exécute à la fois.

**La mémoire n'est pas strictement bornée.** La bibliothèque Lua utilisée ne le permet pas. L'application mesure sa mémoire toutes les 5 millisecondes et arrête un plugin qui en a pris plus de 256 Mio. Un code malveillant peut dépasser cette limite entre deux mesures, et faire fermer l'application par le système. Les notes déjà enregistrées ne risquent rien.

Un défaut de cette bibliothèque concerne les boucles : `for mot in (a .. b):gmatch("%S+")` échoue avec « nil pointer ». Rangez d'abord le texte dans une variable :

```lua
local texte = a .. b
for mot in texte:gmatch("%S+") do
  -- …
end
```

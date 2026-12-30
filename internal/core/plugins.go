package core

import "context"

// PluginStatus dit si un plugin peut s'exécuter.
type PluginStatus int

const (
	// PluginNeedsConsent : l'utilisateur ne s'est pas encore prononcé.
	PluginNeedsConsent PluginStatus = iota
	// PluginChanged : le code a changé depuis l'accord, qui ne vaut plus.
	PluginChanged
	PluginActive
	PluginDisabled
	// PluginFailed : le plugin est autorisé, mais une erreur l'a arrêté.
	PluginFailed
	// PluginInvalid : le dossier ne contient pas un plugin utilisable.
	PluginInvalid
)

// Label renvoie l'état, tel qu'il est montré à l'écran.
func (status PluginStatus) Label() string {
	switch status {
	case PluginNeedsConsent:
		return "à autoriser"
	case PluginChanged:
		return "modifié, à autoriser"
	case PluginActive:
		return "actif"
	case PluginDisabled:
		return "désactivé"
	case PluginFailed:
		return "en erreur"
	default:
		return "inutilisable"
	}
}

// AwaitsConsent indique qu'une décision de l'utilisateur est attendue.
func (status PluginStatus) AwaitsConsent() bool {
	return status == PluginNeedsConsent || status == PluginChanged
}

// PluginInfo décrit un plugin trouvé sur le disque.
type PluginInfo struct {
	Name        string
	Path        string // Le fichier exécuté.
	Fingerprint string // SHA-256 de ce fichier.
	Status      PluginStatus
	Error       string
}

// PluginCommand est une action proposée par un plugin.
type PluginCommand struct {
	Plugin      string
	Name        string
	Description string
}

// PluginPlace indique à une commande où se trouve l'utilisateur. Un
// identifiant nul signifie : aucun.
type PluginPlace struct {
	NotebookID NotebookID
	NoteID     NoteID
}

// PluginOutcome est ce qu'une commande demande à l'écran.
type PluginOutcome struct {
	Message  string
	OpenNote NoteID // Zéro : ne rien ouvrir.
}

// PluginHost exécute les plugins. L'interface n'en connaît que cela.
type PluginHost interface {
	// Location est le dossier où sont cherchés les plugins.
	Location() string
	// Start cherche les plugins et démarre ceux qui sont autorisés. Elle
	// peut durer : l'écran l'appelle en arrière-plan.
	Start(library *Library)
	// Stop interrompt tout et attend. La base peut ensuite être fermée.
	Stop()

	Plugins() []PluginInfo
	Commands() []PluginCommand
	// Authorize retient l'accord de l'utilisateur, puis démarre le plugin.
	Authorize(ctx context.Context, name string) error
	Disable(ctx context.Context, name string) error
	Run(ctx context.Context, command PluginCommand, place PluginPlace) (PluginOutcome, error)
	// Messages transmet ce que les plugins signalent hors d'une commande.
	Messages() <-chan string
}

package plugins

import (
	"context"
	"strings"

	"notes-tui/internal/core"
)

const (
	// consentOwner range les décisions de l'utilisateur dans la base chiffrée,
	// à côté des données des plugins. Aucun plugin ne peut porter ce nom.
	consentOwner = ":autorisations"

	consentDisabled         = "disabled"
	consentAuthorizedPrefix = "authorized:"
)

// readConsent renvoie l'état d'un plugin d'après la dernière décision. Un
// accord ne vaut que pour le code qui avait alors cette empreinte.
func readConsent(ctx context.Context, library *core.Library, info core.PluginInfo) (core.PluginStatus, error) {
	decision, exists, err := library.PluginData(ctx, consentOwner, info.Name)
	switch {
	case err != nil:
		return core.PluginNeedsConsent, err
	case !exists:
		return core.PluginNeedsConsent, nil
	case decision == consentDisabled:
		return core.PluginDisabled, nil
	case decision == consentAuthorizedPrefix+info.Fingerprint:
		return core.PluginActive, nil
	case strings.HasPrefix(decision, consentAuthorizedPrefix):
		return core.PluginChanged, nil
	default:
		return core.PluginNeedsConsent, nil
	}
}

func saveAuthorization(ctx context.Context, library *core.Library, info core.PluginInfo) error {
	return library.SetPluginData(ctx, consentOwner, info.Name, consentAuthorizedPrefix+info.Fingerprint)
}

func saveRefusal(ctx context.Context, library *core.Library, name string) error {
	return library.SetPluginData(ctx, consentOwner, name, consentDisabled)
}

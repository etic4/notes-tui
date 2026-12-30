package export

import (
	"errors"
	"os"
	"syscall"
)

// fileError explique en français une erreur de fichier courante.
type fileError struct {
	explanation string
	path        string
	cause       error
}

func (err *fileError) Error() string { return err.explanation + " : " + err.path }
func (err *fileError) Unwrap() error { return err.cause }

// describeFileError traduit les erreurs les plus courantes. Les autres
// restent telles quelles.
func describeFileError(path string, err error) error {
	var alreadyDescribed *fileError
	if errors.As(err, &alreadyDescribed) {
		return err
	}
	explanations := []struct {
		cause error
		text  string
	}{
		{os.ErrPermission, "accès refusé"},
		{syscall.ENOSPC, "le disque est plein"},
		{syscall.EROFS, "le disque est en lecture seule"},
		{syscall.ENOTDIR, "un élément du chemin n'est pas un dossier"},
	}
	for _, explanation := range explanations {
		if errors.Is(err, explanation.cause) {
			return &fileError{explanation: explanation.text, path: path, cause: err}
		}
	}
	return err
}

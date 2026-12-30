package core

import "errors"

// Ces erreurs sont prévues : l'interface les montre telles quelles.
var (
	ErrEmptyName          = errors.New("le nom ne peut pas être vide")
	ErrNotebookExists     = errors.New("un carnet porte déjà ce nom")
	ErrNotFound           = errors.New("cet élément n'existe plus")
	ErrInvalidPriority    = errors.New("cette priorité n'existe pas")
	ErrWrongPassphrase    = errors.New("phrase de passe incorrecte")
	ErrPassphraseTooShort = errors.New("la phrase de passe doit compter au moins 8 caractères")
)

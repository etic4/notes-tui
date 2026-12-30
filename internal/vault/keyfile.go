// Package vault protège la clé de la base avec une phrase de passe.
//
// La base est chiffrée par une clé aléatoire. Cette clé est elle-même
// chiffrée dans un petit fichier, à l'aide d'une seconde clé tirée de la
// phrase de passe. Changer de phrase ne réécrit donc que ce fichier.
package vault

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/text/unicode/norm"
)

// KeySize est la taille de la clé de la base, en octets.
const KeySize = 32

const (
	formatVersion = 1
	saltSize      = 16
)

var (
	// ErrWrongPassphrase signale une phrase incorrecte ou un fichier altéré :
	// le chiffrement ne permet pas de distinguer les deux cas.
	ErrWrongPassphrase = errors.New("phrase de passe incorrecte")
	// ErrInvalidKeyFile signale un fichier de clé illisible.
	ErrInvalidKeyFile = errors.New("le fichier de clé est illisible")
)

// derivation contient les réglages d'Argon2id. Ils sont conservés dans le
// fichier pour pouvoir les renforcer un jour sans perdre les anciens.
type derivation struct {
	Iterations uint32 `json:"iterations"`
	MemoryKiB  uint32 `json:"memory_kib"`
	Threads    uint8  `json:"threads"`
}

// defaultDerivation demande environ 150 ms et 64 Mio de mémoire : peu pour
// une ouverture, beaucoup pour qui voudrait essayer des millions de phrases.
var defaultDerivation = derivation{Iterations: 3, MemoryKiB: 64 * 1024, Threads: 4}

// isReasonable refuse des réglages trop faibles, ou si coûteux qu'ils
// bloqueraient la machine.
func (settings derivation) isReasonable() bool {
	return settings.Iterations >= 1 && settings.Iterations <= 20 &&
		settings.MemoryKiB >= 19*1024 && settings.MemoryKiB <= 1024*1024 &&
		settings.Threads >= 1 && settings.Threads <= 16
}

// keyFile est le contenu du fichier de clé.
type keyFile struct {
	Version    int        `json:"version"`
	Derivation derivation `json:"argon2id"`
	Salt       []byte     `json:"salt"`
	Nonce      []byte     `json:"nonce"`
	SealedKey  []byte     `json:"sealed_key"`
}

// Create tire une nouvelle clé au hasard et l'enregistre, protégée par la
// phrase de passe. Un fichier existant n'est jamais remplacé.
func Create(path, passphrase string) ([]byte, error) {
	databaseKey := randomBytes(KeySize)
	content, err := seal(databaseKey, passphrase)
	if err != nil {
		return nil, err
	}
	if err := writeNewFile(path, content); err != nil {
		return nil, fmt.Errorf("création du fichier de clé : %w", err)
	}
	return databaseKey, nil
}

// Open relit la clé de la base à l'aide de la phrase de passe.
func Open(path, passphrase string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("lecture du fichier de clé : %w", err)
	}
	return unseal(content, passphrase)
}

// ChangePassphrase protège la même clé avec une nouvelle phrase de passe.
// La base n'est pas modifiée.
func ChangePassphrase(path, currentPassphrase, newPassphrase string) error {
	databaseKey, err := Open(path, currentPassphrase)
	if err != nil {
		return err
	}
	content, err := seal(databaseKey, newPassphrase)
	if err != nil {
		return err
	}
	if err := replaceFile(path, content); err != nil {
		return fmt.Errorf("remplacement du fichier de clé : %w", err)
	}
	return nil
}

func seal(databaseKey []byte, passphrase string) ([]byte, error) {
	file := keyFile{
		Version:    formatVersion,
		Derivation: defaultDerivation,
		Salt:       randomBytes(saltSize),
		Nonce:      randomBytes(chacha20poly1305.NonceSizeX),
	}
	cipher, err := chacha20poly1305.NewX(deriveKey(passphrase, file.Salt, file.Derivation))
	if err != nil {
		return nil, err
	}
	file.SealedKey = cipher.Seal(nil, file.Nonce, databaseKey, file.authenticatedHeader())
	return json.MarshalIndent(file, "", "  ")
}

func unseal(content []byte, passphrase string) ([]byte, error) {
	var file keyFile
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, ErrInvalidKeyFile
	}
	isValid := file.Version == formatVersion &&
		file.Derivation.isReasonable() &&
		len(file.Salt) == saltSize &&
		len(file.Nonce) == chacha20poly1305.NonceSizeX
	if !isValid {
		return nil, ErrInvalidKeyFile
	}
	cipher, err := chacha20poly1305.NewX(deriveKey(passphrase, file.Salt, file.Derivation))
	if err != nil {
		return nil, err
	}
	databaseKey, err := cipher.Open(nil, file.Nonce, file.SealedKey, file.authenticatedHeader())
	if err != nil {
		return nil, ErrWrongPassphrase
	}
	if len(databaseKey) != KeySize {
		return nil, ErrInvalidKeyFile
	}
	return databaseKey, nil
}

// authenticatedHeader lie les réglages à la clé chiffrée : les modifier dans
// le fichier rend l'ouverture impossible.
func (file keyFile) authenticatedHeader() []byte {
	var header bytes.Buffer
	header.WriteString("notes-tui key file")
	header.WriteByte(byte(file.Version))
	header.Write(binary.BigEndian.AppendUint32(nil, file.Derivation.Iterations))
	header.Write(binary.BigEndian.AppendUint32(nil, file.Derivation.MemoryKiB))
	header.WriteByte(file.Derivation.Threads)
	header.Write(file.Salt)
	return header.Bytes()
}

// deriveKey transforme la phrase de passe en clé. La phrase est d'abord
// normalisée : « é » donne la même clé, quelle que soit la façon dont le
// clavier ou le système l'a composé.
func deriveKey(passphrase string, salt []byte, settings derivation) []byte {
	normalized := []byte(norm.NFC.String(passphrase))
	return argon2.IDKey(normalized, salt, settings.Iterations, settings.MemoryKiB, settings.Threads, chacha20poly1305.KeySize)
}

// randomBytes s'appuie sur crypto/rand, qui interrompt le programme si le
// système ne peut pas fournir d'aléa.
func randomBytes(size int) []byte {
	buffer := make([]byte, size)
	rand.Read(buffer)
	return buffer
}

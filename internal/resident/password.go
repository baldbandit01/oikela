package resident

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const passwordIterations = 600000
const passwordScheme = "pbkdf2-sha256$600000$"

var errRecoveryPassword = errors.New("the current recovery password did not match")

func recoveryHashParts(verifier string) (salt, digest []byte, valid bool) {
	encoded, ok := strings.CutPrefix(verifier, passwordScheme)
	if !ok {
		return nil, nil, false
	}
	saltText, digestText, ok := strings.Cut(encoded, "$")
	salt, saltErr := hex.DecodeString(saltText)
	digest, digestErr := hex.DecodeString(digestText)
	return salt, digest, ok && saltErr == nil && digestErr == nil && len(salt) == 16 && len(digest) == sha256.Size
}

func matchesRecoveryPassword(verifier, password string) bool {
	if len(password) > 512 {
		return false
	}
	if len(verifier) == 64 {
		digest := sha256.Sum256([]byte(password))
		return equal(hex.EncodeToString(digest[:]), verifier)
	}
	salt, digest, valid := recoveryHashParts(verifier)
	if !valid {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, sha256.Size)
	return err == nil && equal(string(got), string(digest))
}

func (a *identityAccess) localSignIn(w http.ResponseWriter, verifier, password string) error {
	lock, err := claimLock(a.controller.dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if verifier == "" {
		verifier, err = a.controller.recoveryVerifier()
		if err != nil {
			return err
		}
	}
	if !matchesRecoveryPassword(verifier, password) {
		return errRecoveryPassword
	}
	return a.signIn(w, "local recovery")
}

func (a *identityAccess) changeRecoveryPassword(current, password, confirmation string) error {
	if err := validateRecoveryPassword(password, confirmation); err != nil {
		return err
	}
	if current == password {
		return fmt.Errorf("Choose a password different from your current recovery password.")
	}
	lock, err := claimLock(a.controller.dir)
	if err != nil {
		return fmt.Errorf("Oikela could not open the recovery state.")
	}
	defer lock.Close()
	verifier, err := a.controller.recoveryVerifier()
	if err != nil {
		return fmt.Errorf("Oikela could not read the recovery state.")
	}
	if !matchesRecoveryPassword(verifier, current) {
		return errRecoveryPassword
	}
	next, err := prepareRecoveryVerifier(password)
	if err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(a.controller.dir, "recovery.sha256"), []byte(next)); err != nil {
		return fmt.Errorf("Oikela could not confirm the password change. Check which password works before closing setup.")
	}
	a.mu.Lock()
	clear(a.sessions)
	a.recoveryNotice = recoveryNotice{}
	clear(a.flows)
	a.mu.Unlock()
	return nil
}

func validateRecoveryLength(password string) error {
	length := utf8.RuneCountInString(password)
	if !utf8.ValidString(password) || length < 16 || length > 128 {
		return fmt.Errorf("Use a recovery password with 16–128 characters.")
	}
	return nil
}

func validateRecoveryPassword(password, confirmation string) error {
	if err := validateRecoveryLength(password); err != nil {
		return err
	}
	if password != confirmation {
		return fmt.Errorf("The new passwords do not match.")
	}
	return nil
}

func prepareRecoveryVerifier(password string) (string, error) {
	var salt [16]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return "", fmt.Errorf("Oikela could not prepare the new recovery password.")
	}
	digest, err := pbkdf2.Key(sha256.New, password, salt[:], passwordIterations, sha256.Size)
	if err != nil {
		return "", fmt.Errorf("Oikela could not prepare the new recovery password.")
	}
	return passwordScheme + hex.EncodeToString(salt[:]) + "$" + hex.EncodeToString(digest), nil
}

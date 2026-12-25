package zorxauth

/*
	password.go

	Password hashes of the users.

	Older versions stored the SHA-512 of the password without salt. The current
	format is bcrypt on top of that hash, so stored hashes can be upgraded without
	knowing the password. Older versions of Zoraxy cannot read the new format.
*/

import (
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

const passwordHashPrefix = "bcrypt-sha512:"

// legacyPasswordHash is the format of older versions
func legacyPasswordHash(raw string) string {
	hash := sha512.Sum512([]byte(raw))
	return hex.EncodeToString(hash[:])
}

// bcryptInput shortens a legacy hash, bcrypt accepts at most 72 bytes
func bcryptInput(legacyHash string) []byte {
	hash := sha256.Sum256([]byte(legacyHash))
	return []byte(base64.StdEncoding.EncodeToString(hash[:]))
}

func upgradeLegacyHash(legacyHash string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword(bcryptInput(legacyHash), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return passwordHashPrefix + string(hash), nil
}

func hashPassword(raw string) (string, error) {
	return upgradeLegacyHash(legacyPasswordHash(raw))
}

func isLegacyHash(stored string) bool {
	return stored != "" && !strings.HasPrefix(stored, passwordHashPrefix)
}

// dummyPasswordHash is compared for unknown users, so the response time does not tell if a user exists
var dummyPasswordHash = sync.OnceValue(func() []byte {
	hash, _ := bcrypt.GenerateFromPassword(bcryptInput("unknown user"), bcrypt.DefaultCost)
	return hash
})

func verifyPassword(stored string, raw string) bool {
	if stored == "" {
		bcrypt.CompareHashAndPassword(dummyPasswordHash(), bcryptInput(legacyPasswordHash(raw)))
		return false
	}
	if isLegacyHash(stored) {
		return subtle.ConstantTimeCompare([]byte(stored), []byte(legacyPasswordHash(raw))) == 1
	}
	hash := strings.TrimPrefix(stored, passwordHashPrefix)
	return bcrypt.CompareHashAndPassword([]byte(hash), bcryptInput(legacyPasswordHash(raw))) == nil
}

// upgradePasswordHashes replaces all hashes in the format of older versions
func (ar *AuthRouter) upgradePasswordHashes() {
	users, err := ar.listUsers()
	if err != nil {
		if ar.Logger != nil {
			ar.Logger.PrintAndLog("zorxauth", "Unable to check the password hashes", err)
		}
		return
	}
	upgraded := 0
	for _, user := range users {
		if !isLegacyHash(user.PasswordHash) {
			continue
		}
		hash, err := upgradeLegacyHash(user.PasswordHash)
		if err == nil {
			user.PasswordHash = hash
			err = ar.saveUser(user, user.Username)
		}
		if err != nil {
			if ar.Logger != nil {
				ar.Logger.PrintAndLog("zorxauth", "Unable to upgrade the password hash of "+user.Username, err)
			}
			continue
		}
		upgraded++
	}
	if upgraded > 0 && ar.Logger != nil {
		ar.Logger.PrintAndLog("zorxauth", "Upgraded the password hashes of all users to bcrypt", nil)
	}
}

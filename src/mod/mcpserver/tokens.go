package mcpserver

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/time/rate"
)

const (
	tokenPrefix      = "zmcp_" //Makes a leaked token recognizable
	maxTokens        = 20
	maxTokenNameLen  = 64
	maxTokenDays     = 3650
	lastUsedInterval = 5 * time.Minute //Limits database writes

	requestsPerSecond = 2
	requestBurst      = 30
)

var errInvalidToken = errors.New("invalid or expired token")

// Token is what is stored about an access token. The secret itself is only known to its user
type Token struct {
	ID       string
	Name     string
	Hash     string //SHA-256 of the secret. The secret is random, so no slow hash is needed
	Created  time.Time
	Expires  time.Time //Zero if it never expires
	LastUsed time.Time //Zero if it was never used
}

// TokenInfo is a Token without its hash
type TokenInfo struct {
	ID       string
	Name     string
	Created  int64
	Expires  int64 //0 if it never expires
	LastUsed int64 //0 if it was never used
	Expired  bool
}

type tokenStore struct {
	mutex    sync.Mutex
	tokens   map[string]Token //By hash
	limiters map[string]*rate.Limiter
	save     func([]Token) error
	now      func() time.Time
}

func newTokenStore(tokens []Token, save func([]Token) error) *tokenStore {
	s := &tokenStore{
		tokens:   map[string]Token{},
		limiters: map[string]*rate.Limiter{},
		save:     save,
		now:      time.Now,
	}
	for _, token := range tokens {
		s.tokens[token.Hash] = token
	}
	return s
}

func hashToken(secret string) string {
	hash := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(hash[:])
}

func (t *Token) expired(now time.Time) bool {
	return !t.Expires.IsZero() && !now.Before(t.Expires)
}

// listLocked returns the tokens, the oldest first. The mutex must be held
func (s *tokenStore) listLocked() []Token {
	tokens := make([]Token, 0, len(s.tokens))
	for _, token := range s.tokens {
		tokens = append(tokens, token)
	}
	sort.Slice(tokens, func(i, j int) bool {
		if !tokens[i].Created.Equal(tokens[j].Created) {
			return tokens[i].Created.Before(tokens[j].Created)
		}
		return tokens[i].ID < tokens[j].ID
	})
	return tokens
}

func (s *tokenStore) list() []TokenInfo {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	unix := func(t time.Time) int64 {
		if t.IsZero() {
			return 0
		}
		return t.Unix()
	}
	infos := []TokenInfo{}
	for _, token := range s.listLocked() {
		infos = append(infos, TokenInfo{
			ID:       token.ID,
			Name:     token.Name,
			Created:  unix(token.Created),
			Expires:  unix(token.Expires),
			LastUsed: unix(token.LastUsed),
			Expired:  token.expired(s.now()),
		})
	}
	return infos
}

// create returns the secret of a new token. days is the lifetime, 0 for no expiry
func (s *tokenStore) create(name string, days int) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxTokenNameLen || strings.ContainsFunc(name, unicode.IsControl) {
		return "", fmt.Errorf("token name must have 1 to %d characters", maxTokenNameLen)
	}
	if days < 0 || days > maxTokenDays {
		return "", fmt.Errorf("token lifetime must be between 0 and %d days", maxTokenDays)
	}

	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	secret := tokenPrefix + base64.RawURLEncoding.EncodeToString(random)
	hash := hashToken(secret)

	s.mutex.Lock()
	defer s.mutex.Unlock()
	if len(s.tokens) >= maxTokens {
		return "", fmt.Errorf("at most %d tokens are allowed, revoke one first", maxTokens)
	}
	token := Token{ID: hash[:12], Name: name, Hash: hash, Created: s.now()}
	if days > 0 {
		token.Expires = token.Created.AddDate(0, 0, days)
	}
	s.tokens[hash] = token
	if err := s.save(s.listLocked()); err != nil {
		delete(s.tokens, hash)
		return "", err
	}
	return secret, nil
}

// revoke removes a token and returns its name. It stops working even if saving fails
func (s *tokenStore) revoke(id string) (string, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	for hash, token := range s.tokens {
		if token.ID == id {
			delete(s.tokens, hash)
			delete(s.limiters, hash)
			if err := s.save(s.listLocked()); err != nil {
				return token.Name, fmt.Errorf("token revoked until the next restart only, saving failed: %w", err)
			}
			return token.Name, nil
		}
	}
	return "", errors.New("token not found")
}

// verify returns the token of a secret and whether its rate limit allows the request
func (s *tokenStore) verify(secret string) (token Token, allowed bool, err error) {
	//Looking up the hash does not leak how much of a guessed secret is right
	hash := hashToken(secret)
	s.mutex.Lock()
	defer s.mutex.Unlock()
	now := s.now()
	token, ok := s.tokens[hash]
	if !ok || token.expired(now) {
		return Token{}, false, errInvalidToken
	}

	limiter := s.limiters[hash]
	if limiter == nil {
		limiter = rate.NewLimiter(requestsPerSecond, requestBurst)
		s.limiters[hash] = limiter
	}
	if !limiter.AllowN(now, 1) {
		return token, false, nil
	}

	if now.Sub(token.LastUsed) >= lastUsedInterval {
		token.LastUsed = now
		s.tokens[hash] = token
		s.save(s.listLocked()) //Only informative, the request does not depend on it
	}
	return token, true, nil
}

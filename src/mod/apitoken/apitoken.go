package apitoken

/*
	apitoken.go

	Bearer tokens for the machine interfaces of Connector. Only their hashes are stored
*/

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
	maxTokens       = 20
	maxTokenNameLen = 64
	maxTokenDays    = 3650

	LastUsedInterval = 5 * time.Minute //Limits database writes
)

// ErrInvalid is returned for unknown, revoked and expired tokens
var ErrInvalid = errors.New("invalid or expired token")

// Token is what is stored about an access token. The secret itself is only known to its user
type Token struct {
	ID       string
	Name     string
	Hash     string //SHA-256 of the secret. The secret is random, so no slow hash is needed
	Created  time.Time
	Expires  time.Time //Zero if it never expires
	LastUsed time.Time //Zero if it was never used
}

// Info is a Token without its hash
type Info struct {
	ID       string
	Name     string
	Created  int64
	Expires  int64 //0 if it never expires
	LastUsed int64 //0 if it was never used
	Expired  bool
}

// Options of a Store
type Options struct {
	Prefix string     //Makes a leaked token recognizable
	Rate   rate.Limit //Requests per second of each token
	Burst  int
	Save   func([]Token) error
}

type Store struct {
	Now func() time.Time //Replaced in tests

	options  Options
	mutex    sync.Mutex
	tokens   map[string]Token //By hash
	limiters map[string]*rate.Limiter
}

// New creates a store with the tokens saved before
func New(tokens []Token, options Options) *Store {
	s := &Store{
		Now:      time.Now,
		options:  options,
		tokens:   map[string]Token{},
		limiters: map[string]*rate.Limiter{},
	}
	for _, token := range tokens {
		s.tokens[token.Hash] = token
	}
	return s
}

// Hash returns the hash under which a secret is stored
func Hash(secret string) string {
	hash := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(hash[:])
}

func (t *Token) expired(now time.Time) bool {
	return !t.Expires.IsZero() && !now.Before(t.Expires)
}

// listLocked returns the tokens, the oldest first. The mutex must be held
func (s *Store) listLocked() []Token {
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

// List returns the tokens without their hashes, the oldest first
func (s *Store) List() []Info {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	unix := func(t time.Time) int64 {
		if t.IsZero() {
			return 0
		}
		return t.Unix()
	}
	infos := []Info{}
	for _, token := range s.listLocked() {
		infos = append(infos, Info{
			ID:       token.ID,
			Name:     token.Name,
			Created:  unix(token.Created),
			Expires:  unix(token.Expires),
			LastUsed: unix(token.LastUsed),
			Expired:  token.expired(s.Now()),
		})
	}
	return infos
}

// Create returns the secret of a new token. days is the lifetime, 0 for no expiry
func (s *Store) Create(name string, days int) (string, error) {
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
	secret := s.options.Prefix + base64.RawURLEncoding.EncodeToString(random)
	hash := Hash(secret)

	s.mutex.Lock()
	defer s.mutex.Unlock()
	if len(s.tokens) >= maxTokens {
		return "", fmt.Errorf("at most %d tokens are allowed, revoke one first", maxTokens)
	}
	token := Token{ID: hash[:12], Name: name, Hash: hash, Created: s.Now()}
	if days > 0 {
		token.Expires = token.Created.AddDate(0, 0, days)
	}
	s.tokens[hash] = token
	if err := s.options.Save(s.listLocked()); err != nil {
		delete(s.tokens, hash)
		return "", err
	}
	return secret, nil
}

// Revoke removes a token and returns its name. It stops working even if saving fails
func (s *Store) Revoke(id string) (string, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	for hash, token := range s.tokens {
		if token.ID == id {
			delete(s.tokens, hash)
			delete(s.limiters, hash)
			if err := s.options.Save(s.listLocked()); err != nil {
				return token.Name, fmt.Errorf("token revoked until the next restart only, saving failed: %w", err)
			}
			return token.Name, nil
		}
	}
	return "", errors.New("token not found")
}

// Verify returns the token of a secret and whether its rate limit allows the request
func (s *Store) Verify(secret string) (token Token, allowed bool, err error) {
	//Looking up the hash does not leak how much of a guessed secret is right
	hash := Hash(secret)
	s.mutex.Lock()
	defer s.mutex.Unlock()
	now := s.Now()
	token, ok := s.tokens[hash]
	if !ok || token.expired(now) {
		return Token{}, false, ErrInvalid
	}

	limiter := s.limiters[hash]
	if limiter == nil {
		limiter = rate.NewLimiter(s.options.Rate, s.options.Burst)
		s.limiters[hash] = limiter
	}
	if !limiter.AllowN(now, 1) {
		return token, false, nil
	}

	if now.Sub(token.LastUsed) >= LastUsedInterval {
		token.LastUsed = now
		s.tokens[hash] = token
		s.options.Save(s.listLocked()) //Only informative, the request does not depend on it
	}
	return token, true, nil
}

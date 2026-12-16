package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"url-shortener/internal/storage"
)

var (
	ErrInvalidURL    = errors.New("invalid URL: use http or https")
	ErrInvalidAlias  = errors.New("invalid alias: use 1-64 letters, digits, hyphens or underscores; url is reserved")
	ErrAliasExists   = errors.New("alias already exists")
	ErrAliasNotFound = errors.New("alias not found")
)

var aliasPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// Сервису не важно, какая именно база данных используется.
type URLStorage interface {
	SaveURL(ctx context.Context, address, alias string) (int64, error)
	GetURL(ctx context.Context, alias string) (string, error)
	DeleteURL(ctx context.Context, alias string) (int64, error)
	UpdateURL(ctx context.Context, oldAlias, address, newAlias string) (int64, error)
}

type Service struct {
	storage     URLStorage
	aliasLength int
}

func New(store URLStorage, aliasLength int) *Service {
	return &Service{storage: store, aliasLength: aliasLength}
}

func (s *Service) Save(ctx context.Context, address, alias string) (string, error) {
	if !validURL(address) {
		return "", ErrInvalidURL
	}
	if alias != "" {
		if !validAlias(alias) {
			return "", ErrInvalidAlias
		}
		_, err := s.storage.SaveURL(ctx, address, alias)
		if err != nil {
			return "", serviceError(err)
		}
		return alias, nil
	}
	// При совпадении случайно сгенерированного alias пробуем ещё раз.
	for i := 0; i < 10; i++ {
		generated, err := randomAlias(s.aliasLength)
		if err != nil {
			return "", err
		}
		if !validAlias(generated) {
			continue
		}
		_, err = s.storage.SaveURL(ctx, address, generated)
		if errors.Is(err, storage.ErrURLExists) {
			continue
		}
		if err != nil {
			return "", err
		}
		return generated, nil
	}
	return "", errors.New("could not generate a unique alias")
}

func (s *Service) Redirect(ctx context.Context, alias string) (string, error) {
	if !validAlias(alias) {
		return "", ErrAliasNotFound
	}
	address, err := s.storage.GetURL(ctx, alias)
	return address, serviceError(err)
}

func (s *Service) Delete(ctx context.Context, alias string) (int64, error) {
	if !validAlias(alias) {
		return 0, ErrInvalidAlias
	}
	count, err := s.storage.DeleteURL(ctx, alias)
	if err != nil {
		return 0, serviceError(err)
	}
	if count == 0 {
		return 0, ErrAliasNotFound
	}
	return count, nil
}

func (s *Service) Update(ctx context.Context, oldAlias, address, newAlias string) (string, error) {
	if !validAlias(oldAlias) {
		return "", ErrInvalidAlias
	}
	if !validURL(address) {
		return "", ErrInvalidURL
	}
	if newAlias == "" {
		newAlias = oldAlias
	}
	if !validAlias(newAlias) {
		return "", ErrInvalidAlias
	}
	count, err := s.storage.UpdateURL(ctx, oldAlias, address, newAlias)
	if err != nil {
		return "", serviceError(err)
	}
	if count == 0 {
		return "", ErrAliasNotFound
	}
	return newAlias, nil
}

func validAlias(alias string) bool { return alias != "url" && aliasPattern.MatchString(alias) }

func validURL(address string) bool {
	if strings.IndexFunc(address, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return false
	}
	u, err := url.Parse(address)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.Opaque == ""
}

func randomAlias(length int) (string, error) {
	if length < 1 || length > 64 {
		return "", fmt.Errorf("invalid alias length: %d", length)
	}
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	result := make([]byte, length)
	max := big.NewInt(int64(len(alphabet)))
	for i := range result {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		result[i] = alphabet[n.Int64()]
	}
	return string(result), nil
}

func serviceError(err error) error {
	switch {
	case errors.Is(err, storage.ErrURLExists):
		return ErrAliasExists
	case errors.Is(err, storage.ErrURLNotFound):
		return ErrAliasNotFound
	default:
		return err
	}
}

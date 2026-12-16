package service

import (
	"context"
	"errors"
	"testing"
	"url-shortener/internal/storage"
)

type stubStorage struct {
	// Встраивание интерфейса позволяет подменить только нужный для теста метод.
	URLStorage
	calls      int
	conflicts  int
	savedAlias string
}

func (s *stubStorage) SaveURL(_ context.Context, address, alias string) (int64, error) {
	s.calls++
	if s.calls <= s.conflicts {
		return 0, storage.ErrURLExists
	}
	s.savedAlias = alias
	return 1, nil
}

func TestGeneratedAlias_RetryOnConflict(t *testing.T) {
	store := &stubStorage{conflicts: 1}
	s := New(store, 5)
	alias, err := s.Save(context.Background(), "https://example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	if store.calls != 2 || len(alias) != 5 || alias != store.savedAlias {
		t.Fatalf("alias=%q calls=%d", alias, store.calls)
	}
}

func TestGeneratedAlias_RetryLimit(t *testing.T) {
	store := &stubStorage{conflicts: 20}
	s := New(store, 5)
	_, err := s.Save(context.Background(), "https://example.com", "")
	if err == nil || store.calls != 10 {
		t.Fatalf("err=%v calls=%d", err, store.calls)
	}
}

func TestCustomAlias_Conflict(t *testing.T) {
	store := &stubStorage{conflicts: 1}
	s := New(store, 5)
	_, err := s.Save(context.Background(), "https://example.com", "taken")
	if !errors.Is(err, ErrAliasExists) || store.calls != 1 {
		t.Fatalf("err=%v calls=%d", err, store.calls)
	}
}

func TestInvalidURL_DoesNotCallStorage(t *testing.T) {
	store := &stubStorage{}
	s := New(store, 5)
	_, err := s.Save(context.Background(), "not-a-url", "test")
	if !errors.Is(err, ErrInvalidURL) || store.calls != 0 {
		t.Fatalf("err=%v calls=%d", err, store.calls)
	}
}

func TestReservedAlias_DoesNotCallStorage(t *testing.T) {
	store := &stubStorage{}
	s := New(store, 5)
	_, err := s.Save(context.Background(), "https://example.com", "url")
	if !errors.Is(err, ErrInvalidAlias) || store.calls != 0 {
		t.Fatalf("err=%v calls=%d", err, store.calls)
	}
}

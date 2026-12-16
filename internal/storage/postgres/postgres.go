package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"
	"url-shortener/internal/storage"
)

type Storage struct{ db *sql.DB }

func New(ctx context.Context, dsn string) (*Storage, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	// Для учебного проекта создаём таблицу при старте приложения.
	_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS url (
  id BIGSERIAL PRIMARY KEY,
  alias VARCHAR(64) NOT NULL UNIQUE,
  url TEXT NOT NULL
 )`)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("create table: %w", err)
	}
	return &Storage{db: db}, nil
}

func (s *Storage) Close() error { return s.db.Close() }

func (s *Storage) SaveURL(ctx context.Context, address, alias string) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, "INSERT INTO url (url, alias) VALUES ($1, $2) RETURNING id", address, alias).Scan(&id)
	return id, translateError(err)
}

func (s *Storage) GetURL(ctx context.Context, alias string) (string, error) {
	var address string
	err := s.db.QueryRowContext(ctx, "SELECT url FROM url WHERE alias = $1", alias).Scan(&address)
	return address, translateError(err)
}

func (s *Storage) DeleteURL(ctx context.Context, alias string) (int64, error) {
	result, err := s.db.ExecContext(ctx, "DELETE FROM url WHERE alias = $1", alias)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *Storage) UpdateURL(ctx context.Context, oldAlias, address, newAlias string) (int64, error) {
	result, err := s.db.ExecContext(ctx, "UPDATE url SET url = $1, alias = $2 WHERE alias = $3", address, newAlias, oldAlias)
	if err != nil {
		return 0, translateError(err)
	}
	return result.RowsAffected()
}

// PostgreSQL сам гарантирует уникальность даже при одновременных INSERT.
func translateError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return storage.ErrURLNotFound
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		return storage.ErrURLExists
	}
	return err
}

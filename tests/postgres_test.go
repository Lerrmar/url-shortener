package tests

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"url-shortener/internal/http-server/handlers"
	"url-shortener/internal/service"
	"url-shortener/internal/storage/postgres"
)

// Запуск: docker compose up -d db, затем RUN_INTEGRATION_TESTS=1 go test ./tests -run TestPostgres -v
func TestPostgres_CRUD(t *testing.T) {
	if os.Getenv("RUN_INTEGRATION_TESTS") != "1" {
		t.Skip("set RUN_INTEGRATION_TESTS=1 to test PostgreSQL")
	}
	cfg := loadConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store, err := postgres.New(ctx, cfg.DatabaseURL())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a := testAPI{handlers.NewRouter(service.New(store, cfg.AliasLength), cfg.AuthUser, cfg.AuthPassword), cfg}
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	alias := "test-" + hex.EncodeToString(suffix)
	defer func() {
		if _, err := store.DeleteURL(context.Background(), alias); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	}()
	body := fmt.Sprintf(`{"url":"https://example.com","alias":%q}`, alias)
	a.request(t, http.MethodPost, "/url", body, true, 201)
	a.request(t, http.MethodPost, "/url", body, true, 409)
	w := a.request(t, http.MethodGet, "/"+alias, "", false, 302)
	if w.Header().Get("Location") != "https://example.com" {
		t.Fatal("wrong initial URL")
	}
	a.request(t, http.MethodPut, "/url/"+alias, `{"url":"https://example.org"}`, true, 200)
	w = a.request(t, http.MethodGet, "/"+alias, "", false, 302)
	if w.Header().Get("Location") != "https://example.org" {
		t.Fatal("wrong updated URL")
	}
	a.request(t, http.MethodDelete, "/url/"+alias, "", true, 200)
	a.request(t, http.MethodGet, "/"+alias, "", false, 404)
}

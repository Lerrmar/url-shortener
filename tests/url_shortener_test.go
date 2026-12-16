package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"url-shortener/internal/config"
	"url-shortener/internal/http-server/handlers"
	"url-shortener/internal/service"
	"url-shortener/internal/storage"
)

// Простая подмена storage: тестируем настоящий HTTP-роутер и service без БД.
type memoryStorage struct {
	urls map[string]string
	err  error
}

func (m *memoryStorage) SaveURL(_ context.Context, address, alias string) (int64, error) {
	if m.err != nil {
		return 0, m.err
	}
	if _, ok := m.urls[alias]; ok {
		return 0, storage.ErrURLExists
	}
	m.urls[alias] = address
	return 1, nil
}
func (m *memoryStorage) GetURL(_ context.Context, alias string) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	address, ok := m.urls[alias]
	if !ok {
		return "", storage.ErrURLNotFound
	}
	return address, nil
}
func (m *memoryStorage) DeleteURL(_ context.Context, alias string) (int64, error) {
	if m.err != nil {
		return 0, m.err
	}
	if _, ok := m.urls[alias]; !ok {
		return 0, nil
	}
	delete(m.urls, alias)
	return 1, nil
}
func (m *memoryStorage) UpdateURL(_ context.Context, oldAlias, address, newAlias string) (int64, error) {
	if m.err != nil {
		return 0, m.err
	}
	if _, ok := m.urls[oldAlias]; !ok {
		return 0, nil
	}
	if _, ok := m.urls[newAlias]; ok && oldAlias != newAlias {
		return 0, storage.ErrURLExists
	}
	delete(m.urls, oldAlias)
	m.urls[newAlias] = address
	return 1, nil
}

type testAPI struct {
	router http.Handler
	cfg    config.Config
}

func loadConfig(t *testing.T) config.Config {
	t.Helper()
	cfg, err := config.Load("..")
	if err != nil {
		t.Fatalf("load config (copy .env.example to .env first): %v", err)
	}
	return cfg
}

func newTestAPI(t *testing.T, m *memoryStorage) testAPI {
	t.Helper()
	cfg := loadConfig(t)
	return testAPI{handlers.NewRouter(service.New(m, cfg.AliasLength), cfg.AuthUser, cfg.AuthPassword), cfg}
}

func (a testAPI) request(t *testing.T, method, path, body string, auth bool, want int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth {
		req.SetBasicAuth(a.cfg.AuthUser, a.cfg.AuthPassword)
	}
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("%s %s: got %d, want %d; body: %s", method, path, w.Code, want, w.Body.String())
	}
	return w
}

func response(t *testing.T, w *httptest.ResponseRecorder) handlers.Response {
	t.Helper()
	var resp handlers.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func checkError(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	r := response(t, w)
	if r.Status != "Error" || r.Error == "" {
		t.Fatalf("expected error response, got %+v", r)
	}
}

func TestSave_Success(t *testing.T) {
	m := &memoryStorage{urls: map[string]string{}}
	a := newTestAPI(t, m)
	w := a.request(t, http.MethodPost, "/url", `{"url":"https://example.com","alias":"test"}`, true, 201)
	if r := response(t, w); r.Status != "OK" || r.Alias != "test" {
		t.Fatalf("unexpected response: %+v", r)
	}
	if m.urls["test"] != "https://example.com" {
		t.Fatal("URL was not saved")
	}
}

func TestSave_BadRequest(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{}})
	// Реально сломанный JSON: нет закрывающей кавычки и скобки.
	checkError(t, a.request(t, http.MethodPost, "/url", `{"url":"https://example.com`, true, 400))
}

func TestSave_TrailingJSON(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{}})
	checkError(t, a.request(t, http.MethodPost, "/url", `{"url":"https://example.com"} {}`, true, 400))
}

func TestSave_Conflict(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{"test": "https://example.org"}})
	checkError(t, a.request(t, http.MethodPost, "/url", `{"url":"https://example.com","alias":"test"}`, true, 409))
}

func TestSave_InvalidURL(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{}})
	checkError(t, a.request(t, http.MethodPost, "/url", `{"url":"javascript:alert(1)"}`, true, 400))
}

func TestSave_InvalidAlias(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{}})
	checkError(t, a.request(t, http.MethodPost, "/url", `{"url":"https://example.com","alias":"a/b"}`, true, 400))
}

func TestSave_GeneratedAlias(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{}})
	w := a.request(t, http.MethodPost, "/url", `{"url":"https://example.com"}`, true, 201)
	if alias := response(t, w).Alias; len(alias) != a.cfg.AliasLength {
		t.Fatalf("unexpected alias: %q", alias)
	}
}

func TestSave_Unauthorized(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{}})
	w := a.request(t, http.MethodPost, "/url", `{"url":"https://example.com"}`, false, 401)
	checkError(t, w)
	if w.Header().Get("WWW-Authenticate") == "" {
		t.Fatal("missing auth challenge")
	}
}

func TestSave_InternalError(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{err: errors.New("database unavailable")})
	w := a.request(t, http.MethodPost, "/url", `{"url":"https://example.com","alias":"test"}`, true, 500)
	if r := response(t, w); r.Error != "internal error" {
		t.Fatalf("unexpected error: %+v", r)
	}
}

func TestRedirect_Success(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{"test": "https://example.com"}})
	w := a.request(t, http.MethodGet, "/test", "", false, 302)
	if w.Header().Get("Location") != "https://example.com" {
		t.Fatal("wrong redirect")
	}
}

func TestRedirect_NotFound(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{}})
	checkError(t, a.request(t, http.MethodGet, "/missing", "", false, 404))
}

func TestRedirect_InternalError(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{err: errors.New("database unavailable")})
	checkError(t, a.request(t, http.MethodGet, "/test", "", false, 500))
}

func TestDelete_Success(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{"test": "https://example.com"}})
	w := a.request(t, http.MethodDelete, "/url/test", "", true, 200)
	if response(t, w).CountDeleted != 1 {
		t.Fatal("expected one deleted row")
	}
	a.request(t, http.MethodGet, "/test", "", false, 404)
}

func TestDelete_NotFound(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{}})
	checkError(t, a.request(t, http.MethodDelete, "/url/missing", "", true, 404))
}

func TestDelete_Unauthorized(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{"test": "https://example.com"}})
	checkError(t, a.request(t, http.MethodDelete, "/url/test", "", false, 401))
	a.request(t, http.MethodGet, "/test", "", false, 302)
}

func TestDelete_InternalError(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{err: errors.New("database unavailable")})
	checkError(t, a.request(t, http.MethodDelete, "/url/test", "", true, 500))
}

func TestUpdate_Success(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{"test": "https://example.com"}})
	w := a.request(t, http.MethodPut, "/url/test", `{"url":"https://example.org"}`, true, 200)
	if response(t, w).Alias != "test" {
		t.Fatal("alias changed unexpectedly")
	}
	w = a.request(t, http.MethodGet, "/test", "", false, 302)
	if w.Header().Get("Location") != "https://example.org" {
		t.Fatal("URL was not updated")
	}
}

func TestUpdate_Rename(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{"test": "https://example.com"}})
	w := a.request(t, http.MethodPut, "/url/test", `{"url":"https://example.org","alias":"new"}`, true, 200)
	if response(t, w).Alias != "new" {
		t.Fatal("alias was not changed")
	}
	a.request(t, http.MethodGet, "/test", "", false, 404)
	a.request(t, http.MethodGet, "/new", "", false, 302)
}

func TestUpdate_BadRequest(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{"test": "https://example.com"}})
	checkError(t, a.request(t, http.MethodPut, "/url/test", `{"url":`, true, 400))
}

func TestUpdate_InvalidURL(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{"test": "https://example.com"}})
	checkError(t, a.request(t, http.MethodPut, "/url/test", `{"url":"bad-url"}`, true, 400))
}

func TestUpdate_Conflict(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{"test": "https://example.com", "taken": "https://example.net"}})
	checkError(t, a.request(t, http.MethodPut, "/url/test", `{"url":"https://example.org","alias":"taken"}`, true, 409))
}

func TestUpdate_NotFound(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{}})
	checkError(t, a.request(t, http.MethodPut, "/url/missing", `{"url":"https://example.org"}`, true, 404))
}

func TestUpdate_Unauthorized(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{urls: map[string]string{"test": "https://example.com"}})
	checkError(t, a.request(t, http.MethodPut, "/url/test", `{"url":"https://example.org"}`, false, 401))
}

func TestUpdate_InternalError(t *testing.T) {
	a := newTestAPI(t, &memoryStorage{err: errors.New("database unavailable")})
	checkError(t, a.request(t, http.MethodPut, "/url/test", `{"url":"https://example.org"}`, true, 500))
}

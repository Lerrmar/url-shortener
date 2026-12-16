package handlers

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/render"
	"url-shortener/internal/service"
)

type Handler struct{ service *service.Service }

type Request struct {
	URL   string `json:"url"`
	Alias string `json:"alias,omitempty"`
}

type Response struct {
	Status       string `json:"status"`
	Error        string `json:"error,omitempty"`
	Alias        string `json:"alias,omitempty"`
	CountDeleted int64  `json:"countDeleted,omitempty"`
}

func NewRouter(s *service.Service, user, password string) http.Handler {
	h := &Handler{service: s}
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Group(func(r chi.Router) {
		r.Use(basicAuth(user, password))
		r.Post("/url", h.Save)
		r.Post("/url/", h.Save)
		r.Delete("/url/{alias}", h.Delete)
		r.Put("/url/{alias}", h.Update)
	})
	r.Get("/{alias}", h.Redirect)
	return r
}

func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	req, err := decodeRequest(w, r)
	if err != nil {
		writeJSON(w, r, http.StatusBadRequest, Response{Status: "Error", Error: "invalid JSON"})
		return
	}
	alias, err := h.service.Save(r.Context(), req.URL, req.Alias)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusCreated, Response{Status: "OK", Alias: alias})
}

func (h *Handler) Redirect(w http.ResponseWriter, r *http.Request) {
	address, err := h.service.Redirect(r.Context(), chi.URLParam(r, "alias"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	http.Redirect(w, r, address, http.StatusFound)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	count, err := h.service.Delete(r.Context(), chi.URLParam(r, "alias"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, Response{Status: "OK", CountDeleted: count})
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	req, err := decodeRequest(w, r)
	if err != nil {
		writeJSON(w, r, http.StatusBadRequest, Response{Status: "Error", Error: "invalid JSON"})
		return
	}
	alias, err := h.service.Update(r.Context(), chi.URLParam(r, "alias"), req.URL, req.Alias)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, Response{Status: "OK", Alias: alias})
}

func decodeRequest(w http.ResponseWriter, r *http.Request) (Request, error) {
	var req *Request
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(&req); err != nil {
		return Request{}, err
	}
	if req == nil {
		return Request{}, errors.New("expected JSON object")
	}
	// После первого JSON-объекта допустимы только пробельные символы.
	if err := decoder.Decode(new(any)); err != io.EOF {
		return Request{}, errors.New("unexpected data after JSON")
	}
	return *req, nil
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, resp Response) {
	render.Status(r, status)
	render.JSON(w, r, resp)
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	message := "internal error"
	switch {
	case errors.Is(err, service.ErrInvalidURL), errors.Is(err, service.ErrInvalidAlias):
		status = http.StatusBadRequest
		message = err.Error()
	case errors.Is(err, service.ErrAliasExists):
		status = http.StatusConflict
		message = err.Error()
	case errors.Is(err, service.ErrAliasNotFound):
		status = http.StatusNotFound
		message = err.Error()
	default:
		slog.Error("request failed", "error", err)
	}
	writeJSON(w, r, status, Response{Status: "Error", Error: message})
}

func basicAuth(user, password string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, p, ok := r.BasicAuth()
			userOK := subtle.ConstantTimeCompare([]byte(u), []byte(user))
			passOK := subtle.ConstantTimeCompare([]byte(p), []byte(password))
			if !ok || userOK&passOK != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="url-shortener"`)
				writeJSON(w, r, http.StatusUnauthorized, Response{Status: "Error", Error: "unauthorized"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

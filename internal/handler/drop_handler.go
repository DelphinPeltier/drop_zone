package handler

import (
	"dropzone/internal/httputil"
	"dropzone/internal/middleware"
	"dropzone/internal/model"
	"dropzone/internal/service"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

type DropHandler struct {
	service *service.DropService
}

func NewDropHandler(s *service.DropService) *DropHandler {
	return &DropHandler{service: s}
}

type CreateDropRequest struct {
	Product     string    `json:"product"`
	Description string    `json:"description"`
	PriceCents  int64     `json:"price_cents"`
	Stock       int       `json:"stock"`
	OpensAt     time.Time `json:"opens_at"`
}

type UpdateDropRequest struct {
	Product     *string    `json:"product"`
	Description *string    `json:"description"`
	PriceCents  *int64     `json:"price_cents"`
	Stock       *int       `json:"stock"`
	OpensAt     *time.Time `json:"opens_at"`
}

func (h *DropHandler) List(w http.ResponseWriter, r *http.Request) {
	status := model.DropStatus(r.URL.Query().Get("status"))
	page := 1
	if p := r.URL.Query().Get("page"); p != "" {
		v, err := strconv.Atoi(p)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "page invalide")
			return
		}
		page = v
	}
	limit := 20
	if l := r.URL.Query().Get("limit"); l != "" {
		v, err := strconv.Atoi(l)
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, "limit invalide")
			return
		}
		limit = v
	}

	drops, err := h.service.List(r.Context(), status, page, limit)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, drops)
}

func (h *DropHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	dropID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "id invalide")
		return
	}

	drop, err := h.service.GetByID(r.Context(), dropID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, drop)
}

func (h *DropHandler) Create(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	var req CreateDropRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "JSON invalide")
		return
	}

	created, err := h.service.Create(r.Context(), claims.UserID, service.CreateDropInput{
		Product:     req.Product,
		Description: req.Description,
		PriceCents:  req.PriceCents,
		Stock:       req.Stock,
		OpensAt:     req.OpensAt,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/drops/%d", created.ID))
	httputil.WriteJSON(w, http.StatusCreated, created)
}

func (h *DropHandler) Update(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	dropID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "id invalide")
		return
	}

	var req UpdateDropRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "JSON invalide")
		return
	}

	updated, err := h.service.Update(r.Context(), dropID, claims.UserID, service.UpdateDropInput{
		Product:     req.Product,
		Description: req.Description,
		PriceCents:  req.PriceCents,
		Stock:       req.Stock,
		OpensAt:     req.OpensAt,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, updated)
}

func (h *DropHandler) Delete(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	dropID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "id invalide")
		return
	}

	if err := h.service.Delete(r.Context(), dropID, claims.UserID); err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusNoContent, nil)
}

func (h *DropHandler) Stats(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "non authentifié")
		return
	}

	dropID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "id invalide")
		return
	}

	stats, err := h.service.GetStats(r.Context(), dropID, claims.UserID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, stats)
}

package handler

import (
	"dropzone/internal/httputil"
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
	status := r.URL.Query().Get("status")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))

	drops, err := h.service.ListDrops(r.Context(), status, page, limit)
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

	drop, err := h.service.GetDropByID(r.Context(), dropID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, drop)
}

func (h *DropHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateDropRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "JSON invalide")
		return
	}

	drop := &model.Drop{
		Product:     req.Product,
		Description: req.Description,
		PriceCents:  req.PriceCents,
		Stock:       req.Stock,
		OpensAt:     req.OpensAt,
	}

	created, err := h.service.CreateDrop(r.Context(), drop)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/drops/%d", created.ID))
	httputil.WriteJSON(w, http.StatusCreated, created)
}

func (h *DropHandler) Update(w http.ResponseWriter, r *http.Request) {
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

	updated, err := h.service.UpdateDrop(r.Context(), dropID, req.Product, req.Description, req.PriceCents, req.Stock, req.OpensAt)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, updated)
}

func (h *DropHandler) Delete(w http.ResponseWriter, r *http.Request) {
	dropID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "id invalide")
		return
	}

	if err := h.service.DeleteDrop(r.Context(), dropID); err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusNoContent, nil)
}

func (h *DropHandler) Stats(w http.ResponseWriter, r *http.Request) {
	dropID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "id invalide")
		return
	}

	stats, err := h.service.GetDropStats(r.Context(), dropID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, stats)
}

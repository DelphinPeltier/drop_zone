package handler

// import (
// 	"dropzone/internal/httputil"
// 	"dropzone/internal/middleware"
// 	"dropzone/internal/model"
// 	"dropzone/internal/service"
// 	"encoding/json"
// 	"errors"
// 	"net/http"
// 	"strconv"
// )

// type DropHandler struct {
// 	dropService service.DropService
// }

// func NewDropHandler(
// 	dropService service.DropService,
// ) *DropHandler {
// 	return &DropHandler{
// 		dropService: dropService,
// 	}
// }

// type CreateDropRequest struct {
// 	Name        string  `json:"name"`
// 	Description string  `json:"description"`
// 	Files       []int64 `json:"files"`
// }

// func (h *DropHandler) Create(
// 	w http.ResponseWriter,
// 	r *http.Request,
// ) {
// 	user := middleware.GetUser(
// 		r.Context(),
// 	)

// 	var req CreateDropRequest

// 	if err := json.NewDecoder(r.Body).
// 		Decode(&req); err != nil {

// 		httputil.WriteError(
// 			w,
// 			http.StatusBadRequest,
// 			"invalid json",
// 		)
// 		return
// 	}

// 	drop, err := h.dropService.Create(
// 		r.Context(),
// 		user.ID,
// 		req,
// 	)

// 	if err != nil {
// 		httputil.WriteError(
// 			w,
// 			http.StatusUnprocessableEntity,
// 			err.Error(),
// 		)
// 		return
// 	}

// 	httputil.WriteJSON(
// 		w,
// 		http.StatusCreated,
// 		drop,
// 	)
// }

// func (h *DropHandler) GetByID(
// 	w http.ResponseWriter,
// 	r *http.Request,
// ) {
// 	idStr := r.PathValue("id")

// 	id, err := strconv.Atoi(idStr)
// 	if err != nil {
// 		httputil.WriteError(
// 			w,
// 			http.StatusBadRequest,
// 			"invalid id",
// 		)
// 		return
// 	}

// 	drop, err := h.dropService.GetByID(
// 		r.Context(),
// 		int64(id),
// 	)

// 	if err != nil {
// 		httputil.WriteError(
// 			w,
// 			http.StatusNotFound,
// 			"drop not found",
// 		)
// 		return
// 	}

// 	httputil.WriteJSON(
// 		w,
// 		http.StatusOK,
// 		drop,
// 	)
// }

// func (h *DropHandler) List(
// 	w http.ResponseWriter,
// 	r *http.Request,
// ) {
// 	status := r.URL.Query().Get("status")

// 	page, _ := strconv.Atoi(
// 		r.URL.Query().Get("page"),
// 	)

// 	limit, _ := strconv.Atoi(
// 		r.URL.Query().Get("limit"),
// 	)

// 	drops, err := h.dropService.List(
// 		r.Context(),
// 		status,
// 		page,
// 		limit,
// 	)

// 	if err != nil {
// 		httputil.WriteError(
// 			w,
// 			http.StatusInternalServerError,
// 			err.Error(),
// 		)
// 		return
// 	}

// 	httputil.WriteJSON(
// 		w,
// 		http.StatusOK,
// 		drops,
// 	)
// }

// type UpdateDropRequest struct {
// 	Name string `json:"name"`
// }

// func (h *DropHandler) Update(
// 	w http.ResponseWriter,
// 	r *http.Request,
// ) {
// 	user := middleware.GetUser(
// 		r.Context(),
// 	)

// 	id, _ := strconv.Atoi(
// 		r.PathValue("id"),
// 	)

// 	var req UpdateDropRequest

// 	json.NewDecoder(r.Body).
// 		Decode(&req)

// 	err := h.dropService.Update(
// 		r.Context(),
// 		int64(id),
// 		user.ID,
// 		req,
// 	)

// 	if err != nil {

// 		switch {
// 		case errors.Is(err, model.ErrForbidden):
// 			httputil.WriteError(
// 				w,
// 				http.StatusForbidden,
// 				err.Error(),
// 			)

// 		case errors.Is(err, model.ErrAlreadyOpened):
// 			httputil.WriteError(
// 				w,
// 				http.StatusConflict,
// 				err.Error(),
// 			)

// 		default:
// 			httputil.WriteError(
// 				w,
// 				http.StatusBadRequest,
// 				err.Error(),
// 			)
// 		}

// 		return
// 	}

// 	w.WriteHeader(http.StatusOK)
// }

// func (h *DropHandler) Delete(
// 	w http.ResponseWriter,
// 	r *http.Request,
// ) {
// 	user := middleware.GetUser(
// 		r.Context(),
// 	)

// 	id, _ := strconv.Atoi(
// 		r.PathValue("id"),
// 	)

// 	err := h.dropService.Delete(
// 		r.Context(),
// 		int64(id),
// 		user.ID,
// 	)

// 	if err != nil {
// 		httputil.WriteError(
// 			w,
// 			http.StatusForbidden,
// 			err.Error(),
// 		)
// 		return
// 	}

// 	w.WriteHeader(
// 		http.StatusNoContent,
// 	)
// }

// func (h *DropHandler) Stats(
// 	w http.ResponseWriter,
// 	r *http.Request,
// ) {
// 	// Récupère l'utilisateur connecté
// 	user := middleware.GetUser(r.Context())

// 	// Récupère l'id du drop dans l'URL
// 	idStr := r.PathValue("id")

// 	dropID, err := strconv.ParseInt(idStr, 10, 64)
// 	if err != nil {
// 		httputil.WriteError(
// 			w,
// 			http.StatusBadRequest,
// 			"invalid drop id",
// 		)
// 		return
// 	}

// 	// Appel du service
// 	stats, err := h.dropService.GetStats(
// 		r.Context(),
// 		dropID,
// 		user.ID,
// 	)

// 	if err != nil {
// 		httputil.WriteError(
// 			w,
// 			http.StatusForbidden,
// 			err.Error(),
// 		)
// 		return
// 	}

// 	// Retour JSON
// 	httputil.WriteJSON(
// 		w,
// 		http.StatusOK,
// 		stats,
// 	)
// }
package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"dropzone/internal/httputil"
	"dropzone/internal/model"
	"dropzone/internal/service"
)

type AuthHandler struct {
	authService *service.AuthService
}

func NewAuthHandler(authService *service.AuthService) *AuthHandler {
	return &AuthHandler{authService: authService}
}

type RegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// POST /auth/register → 201 (400 JSON illisible, 409 email pris, 422 données invalides)
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "json invalide")
		return
	}

	user, err := h.authService.Register(r.Context(), req.Email, req.Password, model.Role(req.Role))
	if err != nil {
		switch {
		case errors.Is(err, model.ErrInvalidInput):
			httputil.WriteError(w, http.StatusUnprocessableEntity, "données invalides")
		case errors.Is(err, model.ErrEmailTaken):
			httputil.WriteError(w, http.StatusConflict, "email déjà utilisé")
		default:
			log.Printf("register: %v", err) // détail pour nous, pas pour le client
			httputil.WriteError(w, http.StatusInternalServerError, "erreur interne")
		}
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, user)
}

// POST /auth/login → 200 + token (400 JSON illisible, 401 identifiants invalides)
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "json invalide")
		return
	}

	token, err := h.authService.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, model.ErrInvalidCredentials) || errors.Is(err, model.ErrInvalidInput) {
			httputil.WriteError(w, http.StatusUnauthorized, "identifiants invalides")
			return
		}
		log.Printf("login: %v", err)
		httputil.WriteError(w, http.StatusInternalServerError, "erreur interne")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{"token": token})
}

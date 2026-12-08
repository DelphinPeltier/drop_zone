package handler

// import (
// 	"dropzone/internal/httputil"
// 	"dropzone/internal/service"
// 	"encoding/json"
// 	"net/http"
// )

// type AuthHandler struct {
// 	authService service.AuthService
// }

// func NewAuthHandler(authService service.AuthService) *AuthHandler {
// 	return &AuthHandler{
// 		authService: authService,
// 	}
// }

// type RegisterRequest struct {
// 	Email    string `json:"email"`
// 	Password string `json:"password"`
// 	Role     string `json:"role"`
// }

// func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
// 	var req RegisterRequest

// 	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
// 		httputil.WriteError(
// 			w,
// 			http.StatusBadRequest,
// 			"invalid json",
// 		)
// 		return
// 	}

// 	user, err := h.authService.Register(
// 		r.Context(),
// 		req.Email,
// 		req.Password,
// 		req.Role,
// 	)

// 	if err != nil {
// 		httputil.WriteError(
// 			w,
// 			http.StatusConflict,
// 			err.Error(),
// 		)
// 		return
// 	}

// 	httputil.WriteJSON(
// 		w,
// 		http.StatusCreated,
// 		user,
// 	)
// }

// type Login struct {
// 	Email    string `json:"email"`
// 	Password string `json:"password"`
// }

// func (h *AuthHandler) Login(
// 	w http.ResponseWriter,
// 	r *http.Request,
// ) {
// 	var req Login

// 	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
// 		httputil.WriteError(
// 			w,
// 			http.StatusBadRequest,
// 			"invalid json",
// 		)
// 		return
// 	}

// 	token, err := h.authService.Login(
// 		r.Context(),
// 		req.Email,
// 		req.Password,
// 	)

// 	if err != nil {
// 		httputil.WriteError(
// 			w,
// 			http.StatusUnauthorized,
// 			"invalid credentials",
// 		)
// 		return
// 	}

// 	httputil.WriteJSON(
// 		w,
// 		http.StatusOK,
// 		map[string]string{
// 			"token": token,
// 		},
// 	)
// }
package handler

import (
	"dropzone/internal/middleware"
	"dropzone/internal/model"
	"net/http"
)

func NewRouter(auth *AuthHandler, order *OrderHandler, parser middleware.TokenParser) *http.ServeMux {
	mux := http.NewServeMux()
	authMW := middleware.RequireAuth(parser)
	buyerOnly := middleware.RequireRole(model.RoleBuyer)
	// sellerOnly := middleware.RequireRole(model.RoleSeller)

	// Health - dede
	mux.HandleFunc("GET /health", Health)

	// Ayman — Auth routes (publiques)
	if auth != nil {
		mux.HandleFunc("POST /auth/register", auth.Register)
		mux.HandleFunc("POST /auth/login", auth.Login)
	}

	// TODO Ayman — Drop routes
	// mux.HandleFunc("GET /drops", drop.List)
	// mux.HandleFunc("GET /drops/{id}", drop.GetByID)
	// mux.Handle("POST /drops", authMW(sellerOnly(http.HandlerFunc(drop.Create))))
	// mux.Handle("PATCH /drops/{id}", authMW(sellerOnly(http.HandlerFunc(drop.Update))))
	// mux.Handle("DELETE /drops/{id}", authMW(sellerOnly(http.HandlerFunc(drop.Delete))))
	// mux.Handle("GET /drops/{id}/stats", authMW(sellerOnly(http.HandlerFunc(drop.Stats))))

	// Delphin — Order routes
	if order != nil {
		mux.Handle("POST /drops/{id}/orders", authMW(buyerOnly(http.HandlerFunc(order.Create))))
		mux.Handle("GET /orders/{id}", authMW(buyerOnly(http.HandlerFunc(order.GetByID))))
		mux.Handle("GET /me/orders", authMW(http.HandlerFunc(order.ListMine)))
		mux.Handle("POST /orders/{id}/pay", authMW(buyerOnly(http.HandlerFunc(order.Pay))))
		mux.Handle("POST /orders/{id}/cancel", authMW(buyerOnly(http.HandlerFunc(order.Cancel))))
	}

	return mux
}

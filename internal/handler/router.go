package handler

import "net/http"

func NewRouter(auth *AuthHandler, order *OrderHandler) *http.ServeMux {
	mux := http.NewServeMux()

	// Health - dede
	mux.HandleFunc("GET /health", Health)

	// Ayman — Auth routes (publiques)
	mux.HandleFunc("POST /auth/register", auth.Register)
	mux.HandleFunc("POST /auth/login", auth.Login)

	// // TODO Ayman — Drop routes
	// mux.HandleFunc("GET /drops", drop.List)
	// mux.HandleFunc("GET /drops/{id}", drop.GetByID)
	// mux.HandleFunc("POST /drops", drop.Create)
	// mux.HandleFunc("PATCH /drops/{id}", drop.Update)
	// mux.HandleFunc("DELETE /drops/{id}", drop.Delete)
	// mux.HandleFunc("GET /drops/{id}/stats", drop.Stats)

	// // Delphin — Order routes
	mux.HandleFunc("POST /drops/{id}/orders", order.Create)
	mux.HandleFunc("GET /orders/{id}", order.GetById)
	mux.HandleFunc("GET /me/orders", order.ListMine)
	mux.HandleFunc("POST /orders/{id}/pay", order.Pay)
	mux.HandleFunc("POST /orders/{id}/cancel", order.Cancel)

	return mux
}

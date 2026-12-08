package handler
	
	import (
        "dropzone/internal/httputil"
        "net/http"
    )

type OrderHandler struct {
	
}

func NewOrderHandler() *OrderHandler {
	return &OrderHandler{}
}
func (o *OrderHandler) GetById(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSON(w, http.StatusNotImplemented, "not implemented")
}

func (o *OrderHandler) ListMine(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSON(w, http.StatusNotImplemented, "not implemented")
}
func (o *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSON(w, http.StatusNotImplemented, "not implemented")
}
func (o *OrderHandler) Pay(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSON(w, http.StatusNotImplemented, "not implemented")
}
func (o *OrderHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSON(w, http.StatusNotImplemented, "not implemented")
}

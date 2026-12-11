package handler
	
import (
	"dropzone/internal/httputil"		
	"dropzone/internal/service"
	"strconv"
	"net/http"
	"errors"
	"dropzone/internal/model"
)

type OrderHandler struct {
	service *service.OrderService
}

func NewOrderHandler(s *service.OrderService) *OrderHandler {
	return &OrderHandler{service:s}
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
		case errors.Is(err, model.ErrNotFound):
			httputil.WriteError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, model.ErrForbidden):
			httputil.WriteError(w, http.StatusForbidden, err.Error())
		case errors.Is(err, model.ErrOutOfStock),
			errors.Is(err, model.ErrDropNotOpen),
			errors.Is(err, model.ErrAlreadyOrdered),
			errors.Is(err, model.ErrInvalidStatus):
			httputil.WriteError(w, http.StatusConflict, err.Error())
		default:
			httputil.WriteError(w, http.StatusInternalServerError, "erreur interne")
	}
}


func getBuyerID(r *http.Request) int64 {
        if id, err := strconv.ParseInt(r.Header.Get("X-Buyer-ID"), 10, 64); err == nil && id > 0 {
            return id
        }
        return 1
    }



func (o *OrderHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	orderID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "id invalide")
		return 
	}
	buyerID := getBuyerID(r)
	order, err := o.service.GetByID(r.Context(), orderID,buyerID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, order)
}

func (o *OrderHandler) ListMine(w http.ResponseWriter, r *http.Request) {
	buyerID := getBuyerID(r)
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	orders, err := o.service.ListByBuyer(r.Context(), buyerID, page, limit)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, orders)
}


func (o *OrderHandler) Create(w http.ResponseWriter, r *http.Request) {
	dropID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "id invalide")
		return 
	}
	buyerID := getBuyerID(r)
	order, err := o.service.Reserve(r.Context(), dropID, buyerID ) 
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, order)
}


func (o *OrderHandler) Pay(w http.ResponseWriter, r *http.Request) {
	orderID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "id invalide")
		return 
	}
	buyerID := getBuyerID(r)
	order, err := o.service.Pay(r.Context(), orderID,buyerID ) 
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusAccepted , order)
}


func (o *OrderHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	orderID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "id invalide")
		return 
	}
	buyerID := getBuyerID(r)
	order, err := o.service.Cancel(r.Context(), orderID,buyerID ) 
	if err != nil {
		writeServiceError(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK , order)
}

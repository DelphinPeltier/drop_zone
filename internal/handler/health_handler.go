package handler

import (
	"dropzone/internal/httputil"
	"net/http"
)

func Health(w http.ResponseWriter, r *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, "OK")
}
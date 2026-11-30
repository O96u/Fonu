package api

import "net/http"

func writeServiceError(r *http.Request, w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	msg := err.Error()
	if msg == "规则不存在" {
		writeError(r, w, http.StatusNotFound, msg, err)
		return
	}
	writeError(r, w, http.StatusBadRequest, msg, err)
}

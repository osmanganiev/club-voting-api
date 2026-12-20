package handler

import (
	"net/http"
	"time"

	"clubvoting/internal/dto"
)

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (h *Handler) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		h.logger.Info("request", "method", r.Method, "path", r.URL.Path,
			"status", sw.status, "duration", time.Since(start).String())
	})
}

// recoverer превращает панику в ответ 500 в едином формате ошибок.
func (h *Handler) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				h.logger.Error("panic", "recovered", rec, "path", r.URL.Path)
				writeJSON(w, http.StatusInternalServerError, dto.ErrorResponse{
					Error: dto.ErrorBody{Code: "internal_error", Message: "internal server error"}})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

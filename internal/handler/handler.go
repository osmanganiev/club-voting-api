// Package handler — HTTP-слой: разбор запросов, вызов сервиса, формирование ответов.
// В хендлерах нет SQL и бизнес-правил.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"clubvoting/api"
	"clubvoting/internal/apperr"
	"clubvoting/internal/dto"
)

// Service — то, что хендлерам нужно от бизнес-логики.
type Service interface {
	CreateVoting(ctx context.Context, req dto.VotingRequest) (dto.VotingResponse, error)
	ListVotings(ctx context.Context) ([]dto.VotingResponse, error)
	GetVoting(ctx context.Context, id int64) (dto.VotingResponse, error)
	UpdateVoting(ctx context.Context, id int64, req dto.VotingRequest) (dto.VotingResponse, error)
	DeleteVoting(ctx context.Context, id int64) error

	CreateOption(ctx context.Context, votingID int64, req dto.OptionRequest) (dto.OptionResponse, error)
	ListOptions(ctx context.Context, votingID int64) ([]dto.OptionResponse, error)
	UpdateOption(ctx context.Context, votingID, id int64, req dto.OptionRequest) (dto.OptionResponse, error)
	DeleteOption(ctx context.Context, votingID, id int64) error

	Vote(ctx context.Context, votingID int64, req dto.VoteRequest) (dto.VoteResponse, error)
	Results(ctx context.Context, votingID int64) (dto.ResultsResponse, error)
}

type Handler struct {
	svc    Service
	logger *slog.Logger
}

func New(svc Service, logger *slog.Logger) *Handler { return &Handler{svc: svc, logger: logger} }

type appHandler func(w http.ResponseWriter, r *http.Request) error

// Routes регистрирует маршруты и подключает middleware.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/votings", h.wrap(h.createVoting))
	mux.HandleFunc("GET /api/votings", h.wrap(h.listVotings))
	mux.HandleFunc("GET /api/votings/{id}", h.wrap(h.getVoting))
	mux.HandleFunc("PUT /api/votings/{id}", h.wrap(h.updateVoting))
	mux.HandleFunc("DELETE /api/votings/{id}", h.wrap(h.deleteVoting))

	mux.HandleFunc("POST /api/votings/{id}/options", h.wrap(h.createOption))
	mux.HandleFunc("GET /api/votings/{id}/options", h.wrap(h.listOptions))
	mux.HandleFunc("PUT /api/votings/{id}/options/{optionId}", h.wrap(h.updateOption))
	mux.HandleFunc("DELETE /api/votings/{id}/options/{optionId}", h.wrap(h.deleteOption))

	mux.HandleFunc("POST /api/votings/{id}/votes", h.wrap(h.vote))
	mux.HandleFunc("GET /api/votings/{id}/results", h.wrap(h.results))

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(api.Spec)
	})
	mux.HandleFunc("GET /swagger", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(swaggerPage))
	})
	return h.recoverer(h.logging(mux))
}

// wrap — централизованная обработка ошибок: хендлеры просто возвращают error.
func (h *Handler) wrap(fn appHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			h.writeError(w, r, err)
		}
	}
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, code, msg := http.StatusInternalServerError, "internal_error", "internal server error"
	var ae *apperr.Error
	if errors.As(err, &ae) {
		msg = ae.Message
		switch ae.Kind {
		case apperr.KindValidation:
			status, code = http.StatusBadRequest, "validation_error"
		case apperr.KindNotFound:
			status, code = http.StatusNotFound, "not_found"
		case apperr.KindConflict:
			status, code = http.StatusConflict, "conflict"
		}
	} else {
		h.logger.Error("unhandled error", "method", r.Method, "path", r.URL.Path, "err", err)
	}
	writeJSON(w, status, dto.ErrorResponse{Error: dto.ErrorBody{Code: code, Message: msg}})
}

// ---------- votings ----------

func (h *Handler) createVoting(w http.ResponseWriter, r *http.Request) error {
	var req dto.VotingRequest
	if err := decode(r, &req); err != nil {
		return err
	}
	res, err := h.svc.CreateVoting(r.Context(), req)
	if err != nil {
		return err
	}
	w.Header().Set("Location", fmt.Sprintf("/api/votings/%d", res.ID))
	writeJSON(w, http.StatusCreated, res)
	return nil
}

func (h *Handler) listVotings(w http.ResponseWriter, r *http.Request) error {
	res, err := h.svc.ListVotings(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (h *Handler) getVoting(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	res, err := h.svc.GetVoting(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (h *Handler) updateVoting(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req dto.VotingRequest
	if err := decode(r, &req); err != nil {
		return err
	}
	res, err := h.svc.UpdateVoting(r.Context(), id, req)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (h *Handler) deleteVoting(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := h.svc.DeleteVoting(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------- options ----------

func (h *Handler) createOption(w http.ResponseWriter, r *http.Request) error {
	votingID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req dto.OptionRequest
	if err := decode(r, &req); err != nil {
		return err
	}
	res, err := h.svc.CreateOption(r.Context(), votingID, req)
	if err != nil {
		return err
	}
	w.Header().Set("Location", fmt.Sprintf("/api/votings/%d/options/%d", votingID, res.ID))
	writeJSON(w, http.StatusCreated, res)
	return nil
}

func (h *Handler) listOptions(w http.ResponseWriter, r *http.Request) error {
	votingID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	res, err := h.svc.ListOptions(r.Context(), votingID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (h *Handler) updateOption(w http.ResponseWriter, r *http.Request) error {
	votingID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	optionID, err := pathID(r, "optionId")
	if err != nil {
		return err
	}
	var req dto.OptionRequest
	if err := decode(r, &req); err != nil {
		return err
	}
	res, err := h.svc.UpdateOption(r.Context(), votingID, optionID, req)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (h *Handler) deleteOption(w http.ResponseWriter, r *http.Request) error {
	votingID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	optionID, err := pathID(r, "optionId")
	if err != nil {
		return err
	}
	if err := h.svc.DeleteOption(r.Context(), votingID, optionID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------- votes ----------

func (h *Handler) vote(w http.ResponseWriter, r *http.Request) error {
	votingID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var req dto.VoteRequest
	if err := decode(r, &req); err != nil {
		return err
	}
	res, err := h.svc.Vote(r.Context(), votingID, req)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, res)
	return nil
}

func (h *Handler) results(w http.ResponseWriter, r *http.Request) error {
	votingID, err := pathID(r, "id")
	if err != nil {
		return err
	}
	res, err := h.svc.Results(r.Context(), votingID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}

// ---------- helpers ----------

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation(name + " must be a positive integer")
	}
	return id, nil
}

func decode(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return apperr.Validation("invalid JSON body: " + err.Error())
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

const swaggerPage = `<!doctype html>
<html><head><meta charset="utf-8"><title>Club Voting API</title>
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui.css"></head>
<body><div id="ui"></div>
<script src="https://cdn.jsdelivr.net/npm/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
<script>SwaggerUIBundle({url: "/openapi.yaml", dom_id: "#ui"});</script>
</body></html>`

package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"kiln-service/internal/kiln"
)

type errorResponse struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, errorResponse{Error: err.Error()})
}

func methodNotAllowed(w http.ResponseWriter) {
	writeError(w, http.StatusMethodNotAllowed, errors.New("方法不允许"))
}

func notFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, errors.New("资源不存在"))
}

func handleCreateKiln(w http.ResponseWriter, r *http.Request, repo *kiln.Repository) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("请求体解析失败"))
		return
	}
	kilnObj, err := repo.CreateKiln(req.Name)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, kilnObj)
}

func handleCreateBatch(w http.ResponseWriter, r *http.Request, repo *kiln.Repository, kilnID string) {
	var req struct {
		SetpointLimit float64 `json:"setpoint_limit"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("请求体解析失败"))
		return
	}
	batch, err := repo.CreateBatch(kilnID, req.SetpointLimit)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, kiln.ErrKilnNotFound) {
			status = http.StatusNotFound
		} else if errors.Is(err, kiln.ErrKilnHasRunningBatch) {
			status = http.StatusConflict
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusCreated, batch)
}

func handleAddReading(w http.ResponseWriter, r *http.Request, repo *kiln.Repository, batchID string) {
	var req kiln.Reading
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("请求体解析失败"))
		return
	}
	err := repo.AddReading(batchID, req)
	if err != nil {
		status := http.StatusBadRequest
		switch {
		case errors.Is(err, kiln.ErrBatchNotFound):
			status = http.StatusNotFound
		case errors.Is(err, kiln.ErrBatchAlreadyClosed):
			status = http.StatusConflict
		case errors.Is(err, kiln.ErrReadingTimeBeforeStart), errors.Is(err, kiln.ErrReadingTimeNotIncreasing):
			status = http.StatusBadRequest
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusNoContent, nil)
}

func handleEndBatch(w http.ResponseWriter, r *http.Request, repo *kiln.Repository, batchID string) {
	summary, err := repo.EndBatch(batchID)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, kiln.ErrBatchNotFound) {
			status = http.StatusNotFound
		} else if errors.Is(err, kiln.ErrBatchFinished) {
			status = http.StatusConflict
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func handleGetSummary(w http.ResponseWriter, r *http.Request, repo *kiln.Repository, batchID string) {
	summary, err := repo.GetBatchSummary(batchID)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, kiln.ErrBatchNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

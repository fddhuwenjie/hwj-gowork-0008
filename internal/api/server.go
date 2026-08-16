package api

import (
	"net/http"

	"kiln-service/internal/kiln"
)

// NewHandler 创建 HTTP 处理器
func NewHandler(repo *kiln.Repository) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/kilns", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleCreateKiln(w, r, repo)
		} else {
			methodNotAllowed(w)
		}
	})

	mux.HandleFunc("/kilns/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && len(r.URL.Path) > len("/kilns/") {
			kilnID := r.URL.Path[len("/kilns/"):]
			// 检查是否为批次创建路径 /kilns/{kilnID}/batches
			if len(kilnID) > 0 && len(kilnID) >= 8 && kilnID[len(kilnID)-8:] == "/batches" {
				actualKilnID := kilnID[:len(kilnID)-8]
				handleCreateBatch(w, r, repo, actualKilnID)
			} else {
				notFound(w)
			}
		} else {
			notFound(w)
		}
	})

	mux.HandleFunc("/batches/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case r.Method == http.MethodPost && len(path) > len("/batches/") && path[len(path)-9:] == "/readings":
			batchID := path[len("/batches/") : len(path)-9]
			handleAddReading(w, r, repo, batchID)
		case r.Method == http.MethodPost && len(path) > len("/batches/") && path[len(path)-4:] == "/end":
			batchID := path[len("/batches/") : len(path)-4]
			handleEndBatch(w, r, repo, batchID)
		case r.Method == http.MethodGet && len(path) > len("/batches/") && path[len(path)-8:] == "/summary":
			batchID := path[len("/batches/") : len(path)-8]
			handleGetSummary(w, r, repo, batchID)
		default:
			notFound(w)
		}
	})

	return mux
}

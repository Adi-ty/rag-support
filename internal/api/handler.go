package api

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/Adi-ty/rag-support/internal/vector"
)

type Handler struct {
	vector vector.Vector
	logger *log.Logger
}

func NewHandler(vector vector.Vector, logger *log.Logger) *Handler {
	return &Handler{
		vector: vector,
		logger: logger,
	}
}

func (h *Handler) HandleAskQuestion(w http.ResponseWriter, r *http.Request) {
	var req vector.Question
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		h.logger.Printf("Failed to decode request body: %v", err)
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Question) == "" {
		h.logger.Printf("Question is required")
		http.Error(w, "Question is required", http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.GeminiKey) == "" {
		h.logger.Printf("Gemini API key is required")
		http.Error(w, "Gemini API key is required", http.StatusBadRequest)
		return
	}

	answer, err := h.vector.AskQuestion(r.Context(), &req)
	if err != nil {
		h.logger.Printf("Failed to get answer: %v", err)
		http.Error(w, "Failed to get answer", http.StatusInternalServerError)
		return
	}

	resp := map[string]string{"answer": answer}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}


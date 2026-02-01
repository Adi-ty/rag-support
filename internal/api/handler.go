package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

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


func (h *Handler) HandleQuickResponse(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()

    var req vector.QuickResponseRequest
    err := json.NewDecoder(r.Body).Decode(&req)
    if err != nil {
        h.logger.Printf("Failed to decode request body: %v", err)
        http.Error(w, "Invalid request body", http.StatusBadRequest)
        return
    }

    if strings.TrimSpace(req.CustomerMessage) == "" {
        h.logger.Printf("Customer message is required")
        http.Error(w, "Customer message is required", http.StatusBadRequest)
        return
    }

    if strings.TrimSpace(req.GeminiKey) == "" {
        h.logger.Printf("Gemini API key is required")
        http.Error(w, "Gemini API key is required", http.StatusBadRequest)
        return
    }

    result, err := h.vector.GenerateQuickResponse(ctx, &req)
    if err != nil {
        h.logger.Printf("Failed to generate quick response: %v", err)
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			http.Error(w, "Request timed out", http.StatusGatewayTimeout)
		case errors.Is(err, context.Canceled):
			http.Error(w, "Request cancelled", http.StatusBadRequest)
		default:
			http.Error(w, "Failed to generate quick response", http.StatusInternalServerError)
		}
        return
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(result)
}
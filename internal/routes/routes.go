package routes

import (
	"fmt"
	"net/http"

	"github.com/Adi-ty/rag-support/internal/app"
	"github.com/go-chi/chi/v5"
)

func SetUpNewRoutes(app *app.Application) *chi.Mux {
	r := chi.NewRouter()

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "OK\n")
	})

	r.Post("/ask", app.Handler.HandleAskQuestion)

	return r
}


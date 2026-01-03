package main

import (
	"net/http"
	"time"

	"github.com/Adi-ty/rag-support/internal/app"
	"github.com/Adi-ty/rag-support/internal/routes"
)

func main() {
	app, err := app.NewApplication(
		app.Options{RunUpsert: false},
	)
	if err != nil {
		panic(err)
	}
	defer app.PineconeIndex.Close()

	app.Logger.Println("API server started successfully")

	r := routes.SetUpNewRoutes(app)

	server := &http.Server{
		Addr:         ":8080",
		Handler:      r,
		IdleTimeout:  time.Minute,
		ReadTimeout:  time.Second * 10,
		WriteTimeout: time.Second * 30,
	}

	if err := server.ListenAndServe(); err != nil {
		app.Logger.Fatalf("Could not start server: %v\n", err)
	}
}


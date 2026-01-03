package main

import (
	"github.com/Adi-ty/rag-support/internal/app"
)

func main() {
	app, err := app.NewApplication(app.Options{RunUpsert: true})
	if err != nil {
		panic(err)
	}
	defer app.PineconeIndex.Close()

	app.Logger.Println("Upsert process completed successfully")
}

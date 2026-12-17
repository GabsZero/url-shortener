package main

import (
	"log"

	routes "github.com/gabszero/url-shortener/pkg/Application/Routes"
	repositories "github.com/gabszero/url-shortener/pkg/Infrastructure/Repositories"
)

func main() {
	databaseRepo := repositories.Repository{}
	if err := databaseRepo.StartDatabase(); err != nil {
		log.Fatalf("could not start the databases: %v", err)
	}

	router := routes.Router{}
	log.Fatal(router.StartRoutes())
}

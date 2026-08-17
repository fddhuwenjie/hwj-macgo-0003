package main

import (
	"log"
	"net/http"

	"coral-nursery/internal/domain"
	"coral-nursery/internal/httpapi"
	"coral-nursery/internal/service"
	"coral-nursery/internal/storage"
)

func main() {
	store := storage.NewMemoryStore()
	clock := domain.RealClock{}
	svc := service.NewCoralService(store, clock)
	server := httpapi.NewServer(svc)

	mux := http.NewServeMux()
	server.RegisterRoutes(mux)

	log.Println("服务器启动在 :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal(err)
	}
}

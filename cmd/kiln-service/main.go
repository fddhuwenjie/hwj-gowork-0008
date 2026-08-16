package main

import (
	"log"
	"net/http"

	"kiln-service/internal/api"
	"kiln-service/internal/kiln"
)

func main() {
	repo := kiln.NewRepository(kiln.RealClock{})
	handler := api.NewHandler(repo)

	addr := ":8080"
	log.Printf("窑炉服务启动，监听 %s", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}

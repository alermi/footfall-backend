package main

import (
	"go-listen/internal/udpserver"
	"log"
	"os"

	"github.com/joho/godotenv"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	address := os.Getenv("UDP_SERVER_ADDRESS")
	if address == "" {
		log.Fatal("UDP_SERVER_ADDRESS environment variable is not set")
	}

	udpserver.StartServer(address)
}

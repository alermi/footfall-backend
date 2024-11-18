package main

import (
	"go-listen/internal/udpserver"
	"log"
	"os"
)

func main() {

	address := os.Getenv("UDP_SERVER_ADDRESS")
	if address == "" {
		log.Fatal("UDP_SERVER_ADDRESS environment variable is not set")
	}

	udpserver.StartServer(address)
}

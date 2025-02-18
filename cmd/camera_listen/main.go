package main

import (
	"go-listen/internal/devicehandler"
	"log"
	"os"
)

func main() {
	// TODO: Remove
	id, _ := os.LookupEnv("TEST_P2P_ID")
	username, _ := os.LookupEnv("TEST_USERNAME")
	password, _ := os.LookupEnv("TEST_PASSWORD")

	if err := devicehandler.Init(); err != nil {
		//TODO: Handle this panic
		log.Panicf("Error on init SDK. Code: %v", err)
	}

	if err := devicehandler.FetchDeviceData(id, 80, username, password); err != nil {
		log.Printf("Error on fetch device data. Code: %v, id:%s", err, id)
	}

	// TODO: Find out how to defer this until all the fetch calls are complete
	if err := devicehandler.Uninit(); err != nil {
		log.Panicf("Error on uninit SDK. Code: %v", err)
	}
}

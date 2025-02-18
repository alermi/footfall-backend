package main

import (
	"go-listen/internal/devicehandler"
	"log"
	"os"
)

func main() {
	// TODO: Remove
	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
	username1, _ := os.LookupEnv("TEST_USERNAME_1")
	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
	id2, _ := os.LookupEnv("TEST_P2P_ID_2")
	username2, _ := os.LookupEnv("TEST_USERNAME_2")
	password2, _ := os.LookupEnv("TEST_PASSWORD_2")

	if err := devicehandler.Init(); err != nil {
		//TODO: Handle this panic
		log.Panicf("Error on init SDK. Code: %v", err)
	}

	if err := devicehandler.FetchDeviceData(id1, 80, username1, password1); err != nil {
		log.Printf("Error on fetch device data. Code: %v, id:%s", err, id1)
	}

	if err := devicehandler.FetchDeviceData(id2, 80, username2, password2); err != nil {
		log.Printf("Error on fetch device data. Code: %v, id:%s", err, id2)
	}

	// TODO: Find out how to defer this until all the fetch calls are complete
	if err := devicehandler.Uninit(); err != nil {
		log.Panicf("Error on uninit SDK. Code: %v", err)
	}
}

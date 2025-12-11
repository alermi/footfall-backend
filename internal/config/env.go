package config

import (
	"fmt"
	"os"
)

func getEnv(key string) (string, error) {
	val, ok := os.LookupEnv(key)
	if !ok {
		return "", fmt.Errorf("%s not found", key)
	}
	return val, nil
}


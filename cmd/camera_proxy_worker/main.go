package main

import (
	"context"
	"encoding/json"
	"fmt"
	"go-listen/internal/cameraclient"
	"go-listen/internal/cameraproxy"
	"go-listen/internal/models"
	"go-listen/internal/rssdkwrapper"
	"log/slog"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: camera_proxy_worker <command> [args]\ncommands: fetch <output-file>, check-connection\n")
		os.Exit(1)
	}

	command := os.Args[1]
	switch command {
	case "fetch":
		runFetch()
	case "check-connection":
		runCheckConnection()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", command)
		os.Exit(1)
	}
}

func initSDK() (*rssdkwrapper.SDKAdapter, func()) {
	deviceCommunicator := &rssdkwrapper.SDKAdapter{}
	if err := deviceCommunicator.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "error on init SDK: %v\n", err)
		os.Exit(1)
	}
	return deviceCommunicator, func() {
		if err := deviceCommunicator.Uninit(); err != nil {
			slog.Error("error on uninit SDK", "error", err)
		}
	}
}

func newActivityFetcher(deviceCommunicator *rssdkwrapper.SDKAdapter) *cameraproxy.ActivityFetcher {
	return cameraproxy.NewActivityFetcher(func(ctx context.Context, config models.CameraConnectionConfig) (cameraproxy.CameraActivityClient, error) {
		return cameraclient.NewCameraClient(ctx, deviceCommunicator, config)
	})
}

func runFetch() {
	if len(os.Args) < 3 {
		fmt.Fprintf(os.Stderr, "usage: camera_proxy_worker fetch <output-file>\n")
		os.Exit(1)
	}
	outputPath := os.Args[2]

	//TODO: Validate input fetchParams
	var fetchParams cameraproxy.FetchParams
	if err := json.NewDecoder(os.Stdin).Decode(&fetchParams); err != nil {
		fmt.Fprintf(os.Stderr, "failed to decode input: %v\n", err)
		os.Exit(1)
	}

	deviceCommunicator, cleanup := initSDK()
	defer cleanup()

	af := newActivityFetcher(deviceCommunicator)

	ctx := context.Background()
	results, err := af.FetchActivityData(ctx, fetchParams)
	if err != nil {
		if len(results) == 0 {
			fmt.Fprintf(os.Stderr, "error on fetching data: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "partial error on fetching data: %v\n", err)
	}

	outFile, err := os.Create(outputPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error creating output file: %v\n", err)
		os.Exit(1)
	}
	defer outFile.Close()

	if err := json.NewEncoder(outFile).Encode(results); err != nil {
		fmt.Fprintf(os.Stderr, "error encoding results: %v\n", err)
		os.Exit(1)
	}

	slog.Info("Successful camera_proxy_worker fetch command ran")
}

func runCheckConnection() {
	var params cameraproxy.CheckConnectionParams
	if err := json.NewDecoder(os.Stdin).Decode(&params); err != nil {
		fmt.Fprintf(os.Stderr, "failed to decode check-connection input: %v\n", err)
		os.Exit(1)
	}

	deviceCommunicator, cleanup := initSDK()
	defer cleanup()

	af := newActivityFetcher(deviceCommunicator)

	ctx := context.Background()
	if err := af.CheckCameraConnection(ctx, params.Credentials, params.ConnectionConfig); err != nil {
		fmt.Fprintf(os.Stderr, "camera connection check failed for p2p_id=%s\n", params.ConnectionConfig.P2pId)
		os.Exit(1)
	}

	slog.Info("Successful camera_proxy_worker check-connection command ran")
}

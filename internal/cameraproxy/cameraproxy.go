package cameraproxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go-listen/internal/models"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"time"

	"cloud.google.com/go/civil"
)

const workerBinaryPath = "/app/camera_proxy_worker"

type SubprocessFetcher struct{}

type CheckConnectionParams struct {
	Credentials      models.CameraCredentials      `json:"credentials"`
	ConnectionConfig models.CameraConnectionConfig `json:"connection_config"`
}

func (sf *SubprocessFetcher) FetchActivityData(ctx context.Context, fetchParams FetchParams) ([]ActivityFetchResult, error) {
	inputJSON, err := json.Marshal(fetchParams)
	if err != nil {
		return nil, fmt.Errorf("marshal fetch params: %w", err)
	}

	outFile, err := os.CreateTemp("", "fetcher-output-*.json")
	if err != nil {
		return nil, fmt.Errorf("create temp output file: %w", err)
	}
	outPath := outFile.Name()
	outFile.Close()
	defer os.Remove(outPath)

	cmd := exec.CommandContext(ctx, workerBinaryPath, "fetch", outPath)
	cmd.Stdin = bytes.NewReader(inputJSON)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("fetcher process failed: %w", err)
	}

	resultJSON, err := os.ReadFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("read fetcher output file: %w", err)
	}

	var output []ActivityFetchResult
	if err := json.Unmarshal(resultJSON, &output); err != nil {
		return nil, fmt.Errorf("decode fetcher output: %w", err)
	}

	slog.Info("Successful FetchActivityData")
	return output, nil
}

func (sf *SubprocessFetcher) CheckCameraConnection(ctx context.Context, credentials models.CameraCredentials, config models.CameraConnectionConfig) error {
	inputJSON, err := json.Marshal(CheckConnectionParams{
		Credentials:      credentials,
		ConnectionConfig: config,
	})
	if err != nil {
		return fmt.Errorf("marshal check-connection params: %w", err)
	}

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, workerBinaryPath, "check-connection")
	cmd.Stdin = bytes.NewReader(inputJSON)
	cmd.Stdout = os.Stderr
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		slog.Error("check-connection subprocess failed", "p2p_id", config.P2pId, "stderr", stderr.String())
		return fmt.Errorf("camera connection check failed for p2p_id=%s: %w", config.P2pId, err)
	}

	slog.Info("Successful CheckCameraConnection", "p2p_id", config.P2pId)
	return nil
}

type CameraActivityClient interface {
	DestroyDevice(ctx context.Context) error
	GetCameraConnectionConfig() models.CameraConnectionConfig
	Connect(ctx context.Context, username string, password string) error
	Disconnect(ctx context.Context) error
	FetchCrossCountingDailyStat(ctx context.Context, date civil.Date, detectionType models.DetectionType, crossType models.CrossType, timeout time.Duration) ([]int32, error)
}

type CameraClientProvider func(ctx context.Context, config models.CameraConnectionConfig) (CameraActivityClient, error)

type FetchGroup struct {
	Dates         []civil.Date
	DetectionType models.DetectionType
	CrossType     models.CrossType
}

type CameraFetchGroup struct {
	CameraID         uint
	Username         string
	Password         string
	ConnectionConfig models.CameraConnectionConfig
	FetchGroups      []FetchGroup
}
type FetchParams struct {
	CameraFetchGroups             []CameraFetchGroup
	NumConcurrentConnectedCameras int
	NumConcurrentFetchesPerCamera int
	NumTriesPerFetch              int
	TimeoutPerFetch               time.Duration
}

type ActivityFetchResult struct {
	models.CameraDailyCrossCountKey
	HourlyData []int32
}

type activityFetchResponse struct {
	result ActivityFetchResult
	err    error
}

type ActivityFetcher struct {
	newCameraClient CameraClientProvider
}

func NewActivityFetcher(newCameraClient CameraClientProvider) *ActivityFetcher {
	return &ActivityFetcher{newCameraClient: newCameraClient}
}

func (af *ActivityFetcher) CheckCameraConnection(ctx context.Context, credentials models.CameraCredentials, config models.CameraConnectionConfig) error {
	cameraClient, err := af.newCameraClient(ctx, config)
	if err != nil {
		return fmt.Errorf("error while creating a new camera client: %w", err)
	}
	defer func() {
		if err := cameraClient.DestroyDevice(ctx); err != nil {
			slog.Error("Error on camera destroy", "error", err)
		}
	}()
	err = cameraClient.Connect(ctx, credentials.Username, credentials.Password)
	if err != nil {
		slog.Error("Error on camera connect", "error", err)
		return err
	}
	defer func() {
		if err := cameraClient.Disconnect(ctx); err != nil {
			slog.Error("Error on camera disconnect", "error", err)
		}
	}()
	slog.Info("Camera connection successful")
	return nil
}

// FetchActivityData orchestrates fetching activity data from multiple cameras.
func (af *ActivityFetcher) FetchActivityData(ctx context.Context, fetchParams FetchParams) ([]ActivityFetchResult, error) {
	//TODO: Validate other parameters
	if fetchParams.NumConcurrentConnectedCameras < 1 {
		return nil, errors.New("number of concurrent fetches must not be less than 1")
	}
	if fetchParams.NumTriesPerFetch < 1 {
		return nil, errors.New("number of tries per fetch must not be less than 1")
	}
	if fetchParams.NumConcurrentFetchesPerCamera < 1 {
		return nil, errors.New("number of concurrent fetches per camera must not be less than 1")
	}

	if len(fetchParams.CameraFetchGroups) == 0 {
		return []ActivityFetchResult{}, nil
	}

	totalFetchNum := 0
	for _, cameraFetchGroup := range fetchParams.CameraFetchGroups {
		for _, fetchGroup := range cameraFetchGroup.FetchGroups {
			totalFetchNum += len(fetchGroup.Dates)
		}
	}

	responseChan := make(chan activityFetchResponse, fetchParams.NumConcurrentConnectedCameras)

	rateLimiterSemaphore := make(chan struct{}, fetchParams.NumConcurrentConnectedCameras)
	var wg sync.WaitGroup
	startTime := time.Now()

	go func() {
		for _, currCameraFetchGroup := range fetchParams.CameraFetchGroups {
			wg.Add(1)
			rateLimiterSemaphore <- struct{}{}
			go func(cameraFetchGroup CameraFetchGroup) {
				defer wg.Done()
				defer func() { <-rateLimiterSemaphore }()
				af.fetchSingleCameraActivityData(ctx, cameraFetchGroup, fetchParams.NumConcurrentFetchesPerCamera, fetchParams.NumTriesPerFetch, fetchParams.TimeoutPerFetch, responseChan)
			}(currCameraFetchGroup)

		}
		wg.Wait()
		close(responseChan)
	}()
	var fetchErrors []error
	fetchResults := make([]ActivityFetchResult, 0, totalFetchNum)
	for res := range responseChan {
		if res.err != nil {
			fetchErrors = append(fetchErrors, res.err)
			continue
		}
		fetchResults = append(fetchResults, res.result)
	}
	endTime := time.Now()
	slog.Debug("Time taken to fetch data", "duration_seconds", endTime.Sub(startTime).Seconds())

	return fetchResults, errors.Join(fetchErrors...)
}

func (af *ActivityFetcher) fetchSingleCameraActivityData(ctx context.Context,
	cameraFetchGroup CameraFetchGroup,
	NumConcurrentFetchesPerCamera int,
	numTriesPerFetch int,
	timeoutPerFetch time.Duration,
	responseChan chan activityFetchResponse) {

	//TODO: Maybe reuse the same created device between different cameras instead of creating a new one each time
	cameraClient, err := af.newCameraClient(ctx, cameraFetchGroup.ConnectionConfig)
	if err != nil {
		responseChan <- activityFetchResponse{err: err}
		return
	}
	defer func() {
		if err := cameraClient.DestroyDevice(ctx); err != nil {
			slog.Error("Error on camera destroy", "error", err)
		}
	}()

	if err := cameraClient.Connect(ctx, cameraFetchGroup.Username, cameraFetchGroup.Password); err != nil {
		slog.Error("Error on camera connect", "error", err, "camera_id", cameraFetchGroup.CameraID, "camera_p2p_id", cameraFetchGroup.ConnectionConfig.P2pId)
		//TODO: Handle
		//TODO: Separate destroy device from disconnect and call destroy. Or else, we will never destroy devices that fail to connect
		cameraClient.Disconnect(ctx)
		responseChan <- activityFetchResponse{err: err}
		return
	}
	defer cameraClient.Disconnect(ctx)

	rateLimiterSemaphore := make(chan struct{}, NumConcurrentFetchesPerCamera)
	var wg sync.WaitGroup

	for _, fetchGroup := range cameraFetchGroup.FetchGroups {
		for _, date := range fetchGroup.Dates {
			wg.Add(1)
			rateLimiterSemaphore <- struct{}{}
			go func(cameraID uint, date civil.Date, detectionType models.DetectionType, crossType models.CrossType, cameraClient CameraActivityClient) {
				defer wg.Done()
				defer func() { <-rateLimiterSemaphore }()
				val, err := fetchWithRetry(ctx, cameraClient, date, detectionType, crossType, numTriesPerFetch, timeoutPerFetch)
				if err != nil {
					responseChan <- activityFetchResponse{err: err}
					return
				}
				//TODO: Validate the inputs including the array length
				responseChan <- activityFetchResponse{
					result: ActivityFetchResult{
						CameraDailyCrossCountKey: models.CameraDailyCrossCountKey{
							CameraId:      cameraID,
							Date:          date,
							CrossType:     crossType,
							DetectionType: detectionType,
						},
						HourlyData: val,
					},
					err: nil,
				}

			}(cameraFetchGroup.CameraID, date, fetchGroup.DetectionType, fetchGroup.CrossType, cameraClient)
		}
	}
	wg.Wait()
	return
}

func fetchWithRetry(
	ctx context.Context,
	cameraActivityClient CameraActivityClient,
	date civil.Date,
	detectionType models.DetectionType,
	crossType models.CrossType,
	numTries int,
	timeout time.Duration,
) ([]int32, error) {
	var errs []error
	for i := 0; i < numTries; i++ {
		val, err := cameraActivityClient.FetchCrossCountingDailyStat(ctx, date, detectionType, crossType, timeout)
		if err == nil {
			return val, nil
		}
		errs = append(errs, err)
	}
	return nil, fmt.Errorf("fetching CC stats failed after %d attempts for date=%v detectionType=%v crossType=%v: %w", numTries, date, detectionType, crossType, errors.Join(errs...))
}

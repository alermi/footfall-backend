package cameraproxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/models"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"time"

	"cloud.google.com/go/civil"
)

const workerBinaryPath = "/app/camera_proxy_worker"

type CameraSubprocessProxy struct{}

type CheckConnectionParams struct {
	Credentials      models.CameraCredentials      `json:"credentials"`
	ConnectionConfig models.CameraConnectionConfig `json:"connection_config"`
}

func (sf *CameraSubprocessProxy) FetchActivityData(ctx context.Context, fetchParams FetchParams) (FetchOutput, error) {
	inputJSON, err := json.Marshal(fetchParams)
	if err != nil {
		return FetchOutput{}, fmt.Errorf("marshal fetch params: %w", err)
	}

	outFile, err := os.CreateTemp("", "fetcher-output-*.json")
	if err != nil {
		return FetchOutput{}, fmt.Errorf("create temp output file: %w", err)
	}
	outPath := outFile.Name()
	outFile.Close()
	defer os.Remove(outPath)

	cmd := exec.CommandContext(ctx, workerBinaryPath, "fetch", outPath)
	cmd.Stdin = bytes.NewReader(inputJSON)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return FetchOutput{}, fmt.Errorf("fetcher process failed: %w", err)
	}

	resultJSON, err := os.ReadFile(outPath)
	if err != nil {
		return FetchOutput{}, fmt.Errorf("read fetcher output file: %w", err)
	}

	var output FetchOutput
	if err := json.Unmarshal(resultJSON, &output); err != nil {
		return FetchOutput{}, fmt.Errorf("decode fetcher output: %w", err)
	}

	slog.Info("Successful FetchActivityData")
	return output, nil
}

func (sf *CameraSubprocessProxy) CheckCameraConnection(ctx context.Context, credentials models.CameraCredentials, config models.CameraConnectionConfig) error {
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

type FetchOutput struct {
	ActivityFetchResults []ActivityFetchResult
	CameraSummaries      []CameraSummary
}

type CameraSummary struct {
	CameraID          uint
	P2pID             string
	ConnectionError   string
	FetchErrors       []string
	SuccessfulFetches int
}
type ActivityFetchResult struct {
	models.CameraDailyCrossCountKey
	HourlyData []int32
}

type fetchedActivity struct {
	date          civil.Date
	crossType     models.CrossType
	detectionType models.DetectionType
	hourlyData    []int32
}
type cameraFetchResult struct {
	cameraID        uint
	p2pID           string
	results         []fetchedActivity
	connectionError error
	fetchErrors     []error
}

type CameraProxy struct {
	newCameraClient CameraClientProvider
}

func NewActivityFetcher(newCameraClient CameraClientProvider) *CameraProxy {
	return &CameraProxy{newCameraClient: newCameraClient}
}

func (af *CameraProxy) CheckCameraConnection(ctx context.Context, credentials models.CameraCredentials, config models.CameraConnectionConfig) error {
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
func (af *CameraProxy) FetchActivityData(ctx context.Context, fetchParams FetchParams) (FetchOutput, error) {
	//TODO: Validate other parameters
	if fetchParams.NumConcurrentConnectedCameras < 1 {
		return FetchOutput{}, errors.New("number of concurrent fetches must not be less than 1")
	}
	if fetchParams.NumTriesPerFetch < 1 {
		return FetchOutput{}, errors.New("number of tries per fetch must not be less than 1")
	}
	if fetchParams.NumConcurrentFetchesPerCamera < 1 {
		return FetchOutput{}, errors.New("number of concurrent fetches per camera must not be less than 1")
	}

	numCameras := len(fetchParams.CameraFetchGroups)
	if numCameras == 0 {
		return FetchOutput{}, nil
	}

	totalFetchNum := 0
	for _, cameraFetchGroup := range fetchParams.CameraFetchGroups {
		for _, fetchGroup := range cameraFetchGroup.FetchGroups {
			totalFetchNum += len(fetchGroup.Dates)
		}
	}

	// responseChan := make(chan cameraFetchResult, numCameras)
	fetchResults := make([]cameraFetchResult, numCameras)
	rateLimiterSemaphore := make(chan struct{}, fetchParams.NumConcurrentConnectedCameras)
	var wg sync.WaitGroup
	startTime := time.Now()

	for i, currCameraFetchGroup := range fetchParams.CameraFetchGroups {
		wg.Add(1)
		rateLimiterSemaphore <- struct{}{}
		go func(cameraFetchGroup CameraFetchGroup, i int) {
			defer wg.Done()
			defer func() { <-rateLimiterSemaphore }()
			fetchResults[i] = af.fetchSingleCameraActivityData(ctx,
				cameraFetchGroup,
				fetchParams.NumConcurrentFetchesPerCamera,
				fetchParams.NumTriesPerFetch,
				fetchParams.TimeoutPerFetch)
		}(currCameraFetchGroup, i)

	}
	wg.Wait()

	transformedResults := make([]ActivityFetchResult, 0, totalFetchNum)
	cameraSummaries := make([]CameraSummary, 0, numCameras)

	for _, res := range fetchResults {
		var connErrStr string
		if res.connectionError != nil {
			connErrStr = res.connectionError.Error()
		}

		var fetchErrStrs []string
		if len(res.fetchErrors) > 0 {
			fetchErrStrs = make([]string, len(res.fetchErrors))
			for i, err := range res.fetchErrors {
				fetchErrStrs[i] = err.Error()
			}
		}

		cameraSummaries = append(cameraSummaries, CameraSummary{
			CameraID:          res.cameraID,
			P2pID:             res.p2pID,
			ConnectionError:   connErrStr,
			FetchErrors:       fetchErrStrs,
			SuccessfulFetches: len(res.results),
		})
		for _, result := range res.results {
			transformedResults = append(transformedResults, ActivityFetchResult{
				CameraDailyCrossCountKey: models.CameraDailyCrossCountKey{
					CameraId:      res.cameraID,
					Date:          result.date,
					DetectionType: result.detectionType,
					CrossType:     result.crossType,
				},
				HourlyData: result.hourlyData,
			})
		}
	}
	endTime := time.Now()
	slog.Debug("Time taken to fetch data", "duration_seconds", endTime.Sub(startTime).Seconds())

	return FetchOutput{
		ActivityFetchResults: transformedResults,
		CameraSummaries:      cameraSummaries,
	}, nil
}

func (af *CameraProxy) fetchSingleCameraActivityData(ctx context.Context,
	cameraFetchGroup CameraFetchGroup,
	NumConcurrentFetchesPerCamera int,
	numTriesPerFetch int,
	timeoutPerFetch time.Duration,
) cameraFetchResult {

	//TODO: Maybe reuse the same created device between different cameras instead of creating a new one each time
	cameraClient, err := af.newCameraClient(ctx, cameraFetchGroup.ConnectionConfig)
	if err != nil {
		return cameraFetchResult{
			cameraID:        cameraFetchGroup.CameraID,
			connectionError: err,
		}
	}
	defer func() {
		if err := cameraClient.DestroyDevice(ctx); err != nil {
			slog.Error("Error on camera destroy", "error", err)
		}
	}()

	if err := cameraClient.Connect(ctx, cameraFetchGroup.Username, cameraFetchGroup.Password); err != nil {
		slog.Error("Error on camera connect", "error", err, "camera_id", cameraFetchGroup.CameraID, "camera_p2p_id", cameraFetchGroup.ConnectionConfig.P2pId)
		return cameraFetchResult{
			cameraID:        cameraFetchGroup.CameraID,
			connectionError: err,
		}
	}
	defer cameraClient.Disconnect(ctx)

	numFetch := 0
	for _, fetchGroup := range cameraFetchGroup.FetchGroups {
		numFetch += len(fetchGroup.Dates)
	}

	rateLimiterSemaphore := make(chan struct{}, NumConcurrentFetchesPerCamera)
	var wg sync.WaitGroup
	activities := make([]fetchedActivity, 0, numFetch)
	fetchResponsesMutex := sync.Mutex{}
	var fetchErrors []error
	fetchErrorMutex := sync.Mutex{}
	for _, fetchGroup := range cameraFetchGroup.FetchGroups {
		for _, date := range fetchGroup.Dates {
			wg.Add(1)
			rateLimiterSemaphore <- struct{}{}
			go func(date civil.Date, detectionType models.DetectionType, crossType models.CrossType, cameraClient CameraActivityClient) {
				defer wg.Done()
				defer func() { <-rateLimiterSemaphore }()
				val, err := fetchWithRetry(ctx, cameraClient, date, detectionType, crossType, numTriesPerFetch, timeoutPerFetch)
				if err != nil {
					fetchErrorMutex.Lock()
					fetchErrors = append(fetchErrors, err)
					fetchErrorMutex.Unlock()
					return
				}
				// TODO: Validate the inputs including the array length
				fetchResponsesMutex.Lock()
				activities = append(activities,
					fetchedActivity{
						date:          date,
						detectionType: detectionType,
						crossType:     crossType,
						hourlyData:    val,
					},
				)
				fetchResponsesMutex.Unlock()

			}(date, fetchGroup.DetectionType, fetchGroup.CrossType, cameraClient)
		}
	}
	wg.Wait()

	return cameraFetchResult{
		cameraID:    cameraFetchGroup.CameraID,
		p2pID:       cameraFetchGroup.ConnectionConfig.P2pId,
		results:     activities,
		fetchErrors: fetchErrors,
	}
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

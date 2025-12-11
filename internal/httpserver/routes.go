package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"go-listen/internal/activitymanager"
	"go-listen/internal/auth"
	"go-listen/internal/cameraactivity"
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log/slog"
	"net/http"

	"cloud.google.com/go/civil"
)

// Route paths
const (
	ROUTE_HEALTH                    = "/health"
	ROUTE_DAILY_CROSS_COUNTS        = "/daily_cross_counts"
	ROUTE_TENANTS_BY_CLERK_ORG      = "/tenants/by-clerk-org"
	ROUTE_CAMERAS                   = "/cameras"
	ROUTE_CAMERA_GROUPINGS          = "/camera-groupings"
	ROUTE_TENANTS                   = "/tenants"
	ROUTE_FETCH_MISSING_CC_ACTIVITY = "/fetch_missing_cc_activity"
)

// TODO: Set timeout to the routes
// TODO: Add versioning to the routes
func addRoutes(mux *http.ServeMux, deviceCommunicator cameraactivity.DeviceCommunicator, authService auth.AuthService, tenantManager *storage.TenantManager) {
	systemAdminMiddleware := WithSystemAdminAuthorization()
	tenantIDMiddleware := WithTenantID(authService, tenantManager.Tenants)

	mux.HandleFunc(http.MethodGet+" "+ROUTE_HEALTH, healthCheckHandler)

	// Tenant specific routes
	mux.Handle(http.MethodGet+" "+ROUTE_DAILY_CROSS_COUNTS, tenantIDMiddleware(getActivityDataHandler(tenantManager, authService)))
	mux.Handle(http.MethodPost+" "+ROUTE_CAMERAS, tenantIDMiddleware(addCameraHandler(tenantManager, deviceCommunicator, authService)))
	mux.Handle(http.MethodGet+" "+ROUTE_CAMERA_GROUPINGS, tenantIDMiddleware(getCameraGroupingsHandler(tenantManager, authService)))
	mux.Handle(http.MethodPost+" "+ROUTE_CAMERA_GROUPINGS, tenantIDMiddleware(addCameraGroupingHandler(tenantManager, authService)))
	mux.Handle(http.MethodPost+" "+ROUTE_FETCH_MISSING_CC_ACTIVITY, tenantIDMiddleware(fetchMissingCameraCCActivityHandler(tenantManager, deviceCommunicator, authService)))

	// Non-tenant specific routes
	mux.Handle(http.MethodGet+" "+ROUTE_TENANTS_BY_CLERK_ORG, getTenantByClerkIdHandler(tenantManager.Tenants, authService))
	mux.Handle(http.MethodGet+" "+ROUTE_TENANTS, systemAdminMiddleware(getAllTenantsHandler(tenantManager.Tenants)))
	mux.Handle(http.MethodPost+" "+ROUTE_TENANTS, systemAdminMiddleware(createTenantHandler(tenantManager)))
}

func getActivityDataHandler(tenantManager *storage.TenantManager, authService auth.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantId := GetTenantIDFromRequestContext(r)

		tenantClient, err := tenantManager.GetTenantConnection(tenantId)
		if err != nil {
			slog.Error("Error fetching organization connection", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "Error fetching data")
			return
		}

		startDateStr := r.URL.Query().Get("start_date")
		endDateStr := r.URL.Query().Get("end_date")

		queryStartDate, err := civil.ParseDate(startDateStr)
		if err != nil {
			slog.Warn("Error parsing start_date", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "Invalid start_date format. Use YYYY-MM-DD")
			return
		}

		queryEndDate, err := civil.ParseDate(endDateStr)
		if err != nil {
			slog.Warn("Error parsing end_date", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "Invalid end_date format. Use YYYY-MM-DD")
			return
		}
		//TODO: Set a reasonable limit on the date range

		dailyCrossCounts, err := tenantClient.TenantDB.GetAllCameraDailyCrossCountsInRange(queryStartDate, queryEndDate)
		if err != nil {
			slog.Error("Error fetching daily cross counts", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "error fetching daily cross counts")
			return
		}

		type SimpleActivity struct {
			Date              civil.Date `json:"date"`
			DailyCrossCountId uint       `json:"activity_id"`
			HourlyData        []int32    `json:"hourly_data"`
			CrossType         string     `json:"cross_type"`
			DetectionType     string     `json:"detection_type"`
			CameraId          uint       `json:"camera_id"`
			CameraGroupingId  uint       `json:"camera_grouping_id"`
		}

		simplifiedDailyCrossCounts := make([]SimpleActivity, len(dailyCrossCounts))
		//TODO: Do not loop through all these if possible
		for i, dailyCrossCount := range dailyCrossCounts {
			simplifiedDailyCrossCounts[i] = SimpleActivity{
				Date:              dailyCrossCount.Date,
				HourlyData:        dailyCrossCount.HourlyData,
				DailyCrossCountId: dailyCrossCount.ID,
				CameraId:          dailyCrossCount.CameraId,
				CameraGroupingId:  dailyCrossCount.Camera.CameraGroupingId,
				CrossType:         string(dailyCrossCount.CrossType),
				DetectionType:     string(dailyCrossCount.DetectionType),
			}
		}
		slog.Info("Found daily counts", "count", len(simplifiedDailyCrossCounts))
		w.Header().Set("Content-Type", "application/json")
		jsonEncoder := json.NewEncoder(w)
		if err := jsonEncoder.Encode(simplifiedDailyCrossCounts); err != nil {
			slog.Error("Error encoding JSON response", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "Error encoding JSON response")
			return
		}
	}
}

func getTenantByClerkIdHandler(tenantManagementDB *storage.Tenants, authService auth.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		clerkOrgID := r.URL.Query().Get("clerk_org_id")
		if clerkOrgID == "" {
			slog.Warn("Missing clerk_org_id parameter")
			WriteHTTPError(w, http.StatusBadRequest, "Missing clerk_org_id parameter")
			return
		}

		userHasAccess, err := CheckUserAccessToClerkOrganization(r, clerkOrgID)
		if err != nil {
			slog.Error("Error checking user access to tenant", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "Error checking user access")
			return
		}
		if !userHasAccess {
			slog.Warn("User does not have access to organization", "clerk_org_id", clerkOrgID)
			WriteHTTPForbiddenError(w)
			return
		}

		tenant, err := tenantManagementDB.GetTenantByClerkOrgID(clerkOrgID)
		if err != nil {
			slog.Warn("Error fetching tenant ID", "error", err)
			WriteHTTPError(w, http.StatusNotFound, "could not find tenant for the organization")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		jsonEncoder := json.NewEncoder(w)
		if err := jsonEncoder.Encode(tenant); err != nil {
			slog.Error("Error encoding JSON response", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "error encoding JSON response")
			return
		}
	}
}

func getCameraGroupingsHandler(tenantManager *storage.TenantManager, authService auth.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantId := GetTenantIDFromRequestContext(r)

		tenantClient, err := tenantManager.GetTenantConnection(tenantId)
		if err != nil {
			slog.Error("Error fetching tenant connection", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not access tenant database")
			return
		}
		cameraGroupings, err := tenantClient.TenantDB.GetAllCameraGroups()
		if err != nil {
			slog.Error("Error fetching camera groups", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not fetch camera groups")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		jsonEncoder := json.NewEncoder(w)
		if err := jsonEncoder.Encode(cameraGroupings); err != nil {
			slog.Error("Error encoding JSON response", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "error encoding JSON response")
			return
		}
	}
}

func addCameraGroupingHandler(tenantManager *storage.TenantManager, authService auth.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		type AddCameraGroupingRequest struct {
			Name string `json:"name"`
		}

		var cameraGroupingReq AddCameraGroupingRequest
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&cameraGroupingReq); err != nil {
			slog.Warn("Error parsing request body", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		tenantId := GetTenantIDFromRequestContext(r)
		if cameraGroupingReq.Name == "" {
			slog.Warn("Missing name parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing name parameter")
			return
		}

		tenantClient, err := tenantManager.GetTenantConnection(tenantId)
		if err != nil {
			slog.Error("Error fetching tenant connection", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not access tenant database")
			return
		}

		err = tenantClient.TenantDB.InsertCameraGrouping(&models.CameraGrouping{
			Name: cameraGroupingReq.Name,
		})
		if err != nil {
			slog.Error("Error inserting camera grouping", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not insert camera grouping")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message": "Camera grouping added successfully"}`))
		slog.Info("Camera grouping added successfully", "name", cameraGroupingReq.Name, "tenant_id", tenantId)

	}
}

// TODO: Change this. This will definitely cause issues if the scheduled task starts running between this and the initialize call or another call gets made
func checkCameraConnection(ctx context.Context, deviceCommunicator cameraactivity.DeviceCommunicator, camera *models.Camera, username string, password string) error {
	//TODO: Test what happens when this is called as the communicator is being used or two requets at the same time

	cameraHandler, err := cameraactivity.NewCameraActivityClient(ctx, camera, deviceCommunicator)
	if err != nil {
		return fmt.Errorf("error while creating a new camera activity client: %w", err)
	}
	defer cameraHandler.DestroyDevice(ctx)
	err = cameraHandler.Connect(ctx, username, password)
	if err != nil {
		slog.Error("Error on camera connect", "error", err)
		return err
	}
	defer cameraHandler.Disconnect(ctx)
	slog.Info("Camera connection successful")
	return nil

}
func addCameraHandler(tenantManager *storage.TenantManager, deviceCommunicator cameraactivity.DeviceCommunicator, authService auth.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Parse JSON request body
		type AddCameraRequest struct {
			P2PID            string `json:"p2p_id"`
			Port             int    `json:"port"`
			CameraGroupingID uint   `json:"camera_grouping_id"`
			DdnsIDServerAddr string `json:"ddns_id_server_addr"`
			P2PType          string `json:"p2p_type"`
			OemType          string `json:"oem_type"`
			Protocol         string `json:"protocol"`
			Username         string `json:"username"`
			Password         string `json:"password"`
		}

		var cameraReq AddCameraRequest
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&cameraReq); err != nil {
			slog.Warn("Error parsing request body", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		// Validate required fields
		if cameraReq.P2PID == "" {
			slog.Warn("Missing p2p_id parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing p2p_id parameter")
			return
		}

		if cameraReq.Port == 0 {
			slog.Warn("Missing port parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing port parameter")
			return
		}

		if cameraReq.CameraGroupingID == 0 {
			slog.Warn("Missing camera_grouping_id parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing camera_grouping_id parameter")
			return
		}

		// if cameraReq.DdnsIDServerAddr == "" {
		// 	http.Error(w, `{"error": "missing ddns_id_server_addr parameter"}`, http.StatusBadRequest)
		// 	return
		// }

		if cameraReq.P2PType == "" {
			slog.Warn("Missing p2p_type parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing p2p_type parameter")
			return
		}

		if cameraReq.OemType == "" {
			slog.Warn("Missing oem_type parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing oem_type parameter")
			return
		}

		if cameraReq.Protocol == "" {
			slog.Warn("Missing protocol parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing protocol parameter")
			return
		}

		if cameraReq.Username == "" {
			slog.Warn("Missing username parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing username parameter")
			return
		}

		if cameraReq.Password == "" {
			slog.Warn("Missing password parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing password parameter")
			return
		}
		tenantId := GetTenantIDFromRequestContext(r)
		tenantClient, err := tenantManager.GetTenantConnection(tenantId)
		if err != nil {
			slog.Error("Error fetching tenant connection", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not access tenant database")
			return
		}

		camera := &models.Camera{
			P2pId:            cameraReq.P2PID,
			Port:             cameraReq.Port,
			CameraGroupingId: cameraReq.CameraGroupingID,
			DdnsIdServerAddr: cameraReq.DdnsIDServerAddr,
			P2pType:          cameraReq.P2PType,
			OemType:          cameraReq.OemType,
			Protocol:         cameraReq.Protocol,
		}

		err = checkCameraConnection(r.Context(), deviceCommunicator, camera, cameraReq.Username, cameraReq.Password)

		if err != nil {
			slog.Error("Error connecting to camera", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not connect to camera")
			return
		}
		slog.Info("Camera connection successful, storing camera...")

		err = tenantClient.TenantDB.InsertCamera(camera)

		if err != nil {
			slog.Error("Error inserting camera", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not insert camera")
			return
		}

		//TODO: Probably insert or OVERWRITE the credentials if it already exists
		err = tenantClient.TenantSecrets.StoreCameraCredentials(cameraReq.P2PID, cameraReq.Username, cameraReq.Password)
		if err != nil {
			//TODO: Roll back camera insertion if this fails
			//TODO: Make sure we are separating tenants in secrets storage so that they cannot
			// overwrite each other's credentials
			slog.Error("Error storing camera credentials", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not store camera credentials")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message": "Camera parameters and credentials stored successfully"}`))
		slog.Info("Camera added successfully", "p2p_id", cameraReq.P2PID, "tenant_id", tenantId)
	}
}

func getAllTenantsHandler(tenantManagementDB *storage.Tenants) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenants, err := tenantManagementDB.GetAllTenants()
		if err != nil {
			slog.Error("Error fetching all tenants", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not fetch tenants")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		jsonEncoder := json.NewEncoder(w)
		if err := jsonEncoder.Encode(tenants); err != nil {
			slog.Error("Error encoding JSON response", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "error encoding JSON response")
			return
		}
	}
}

func createTenantHandler(tenantManager *storage.TenantManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slog.Info("Creating tenant...")
		// Admin check is now handled by middleware

		// Parse JSON request body
		type TenantRequest struct {
			Name string `json:"tenant_name"`
		}

		var tenantReq TenantRequest
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&tenantReq); err != nil {
			slog.Warn("Error parsing request body", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		if tenantReq.Name == "" {
			slog.Warn("Missing tenant_name parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing tenant_name parameter")
			return
		}

		//TODO: Decouple storage and secrets storage
		tenant, err := tenantManager.InitializeTenant(tenantReq.Name)
		if err != nil {
			slog.Error("Error creating tenant", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not create tenant")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		jsonEncoder := json.NewEncoder(w)
		if err := jsonEncoder.Encode(tenant); err != nil {
			slog.Error("Error encoding JSON response", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "error encoding JSON response")
			return
		}
		slog.Info("Tenant created successfully", "tenant", tenant)
	}
}

func fetchMissingCameraCCActivityHandler(tenantManager *storage.TenantManager, deviceCommunicator cameraactivity.DeviceCommunicator, authService auth.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Parse JSON request body
		type FetchMissingCameraCCActivityRequest struct {
			CameraId      *uint                `json:"camera_id"`
			StartDate     string               `json:"start_date"`
			EndDate       string               `json:"end_date"`
			DetectionType models.DetectionType `json:"detection_type"`
		}

		var fetchReq FetchMissingCameraCCActivityRequest
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&fetchReq); err != nil {
			slog.Warn("Error parsing request body", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		if fetchReq.CameraId == nil {
			slog.Warn("Missing camera_id parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing camera_id parameter")
			return
		}
		if fetchReq.StartDate == "" {
			slog.Warn("Missing start_date parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing start_date parameter")
			return
		}
		if fetchReq.EndDate == "" {
			slog.Warn("Missing end_date parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing end_date parameter")
			return
		}
		if fetchReq.DetectionType == "" {
			slog.Warn("Missing detection_type parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing detection_type parameter")
			return
		}

		if !fetchReq.DetectionType.IsValid() {
			slog.Warn("Invalid detection_type")
			WriteHTTPError(w, http.StatusBadRequest, "invalid detection_type")
			return
		}

		tenantId := GetTenantIDFromRequestContext(r)
		tenantClient, err := tenantManager.GetTenantConnection(tenantId)
		if err != nil {
			slog.Error("Error fetching tenant connection", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not access tenant database")
			return
		}

		camera, err := tenantClient.TenantDB.GetCameraById(*fetchReq.CameraId)
		if err != nil {
			slog.Error("Error fetching camera", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not fetch camera")
			return
		}

		cameraHandler, err := cameraactivity.NewCameraActivityClient(r.Context(), camera, deviceCommunicator)
		if err != nil {
			slog.Error("Could not create a camera activity client", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not create a camera activity client")
			return
		}
		defer cameraHandler.DestroyDevice(r.Context())
		activitymanager := activitymanager.NewActivityManager(tenantClient.TenantDB, tenantClient.TenantSecrets)

		startDate, err := civil.ParseDate(fetchReq.StartDate)
		if err != nil {
			slog.Warn("Error parsing start_date", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "Invalid start_date format. Use YYYY-MM-DD")
			return
		}

		endDate, err := civil.ParseDate(fetchReq.EndDate)
		if err != nil {
			slog.Warn("Error parsing end_date", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "Invalid end_date format. Use YYYY-MM-DD")
			return
		}
		//TODO: Also fetch other types of crossing
		err = activitymanager.FetchMissingCCActivity(r.Context(), cameraHandler, startDate, endDate, fetchReq.DetectionType)
		if err != nil {
			slog.Error("Error fetching missing activity data", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not fetch missing activity data")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message": "Missing CC activity fetched successfully"}`))
		slog.Info("Missing CC activity fetched successfully", "camera_id", *fetchReq.CameraId)
	}
}

func healthCheckHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status": "healthy", "service": "alte-listen"}`))
}

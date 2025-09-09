package httpserver

import (
	"context"
	"encoding/json"
	"go-listen/internal/activitymanager"
	"go-listen/internal/auth"
	"go-listen/internal/cameraactivity"
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"go-listen/internal/tenantmanager"
	"log"
	"net/http"

	"github.com/google/uuid"

	"cloud.google.com/go/civil"
)

// TODO: Set timeout to the routes
// TODO: Add versioning to the routes
func addRoutes(mux *http.ServeMux, storage *storage.Storage, deviceCommunicator cameraactivity.DeviceCommunicator, authService auth.AuthService) {
	systemAdminMiddleware := authService.WithAdminAuthorization()

	mux.HandleFunc("GET /health", healthCheckHandler)

	// Regular routes with standard authentication
	mux.Handle("GET /daily_cross_counts", getActivityDataHandler(storage, authService))
	mux.Handle("GET /get_tenant", getTenantByClerkIdHandler(storage, authService))
	mux.Handle("POST /add_camera", addCameraHandler(storage, deviceCommunicator, authService))
	mux.Handle("GET /get_camera_groupings", getCameraGroupingsHandler(storage, authService))
	mux.Handle("POST /add_camera_grouping", addCameraGroupingHandler(storage, authService))

	// Routes that need admin access
	mux.Handle("GET /get_all_tenants", systemAdminMiddleware(getAllTenantsHandler(storage)))
	mux.Handle("POST /create_tenant", systemAdminMiddleware(createTenantHandler(storage)))
	mux.Handle("POST /fetch_missing_cc_activity", systemAdminMiddleware(fetchMissingCameraCCActivityHandler(storage, deviceCommunicator, authService)))
}

func getActivityDataHandler(storage *storage.Storage, authService auth.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usr, err := authService.GetClerkUserFromRequest(r)
		if err != nil {
			log.Println("Error getting clerk user from request: ", err)
			http.Error(w, `{"error": "unauthorized"}`, http.StatusUnauthorized)
			return
		}

		if usr == nil {
			http.Error(w, `{"error": "unauthorized"}`, http.StatusUnauthorized)
			return
		}
		tenantIdString := r.URL.Query().Get("tenant_id")
		if tenantIdString == "" {
			http.Error(w, "Error fetching data", http.StatusInternalServerError)
			return
		}
		tenantId, err := uuid.Parse(tenantIdString)
		if err != nil {
			http.Error(w, `{"error": "invalid tenant_id parameter"}`, http.StatusBadRequest)
			return
		}
		userHasAccess, err := authService.CheckUserAccessToTenant(r.Context(), storage, usr.ID, tenantId)
		if err != nil {
			log.Println("Error checking user access to tenant: ", err)
			http.Error(w, "Error checking user access", http.StatusInternalServerError)
			return
		}
		if !userHasAccess {
			log.Println("User does not have access to tenant: ", tenantId)
			http.Error(w, "User does not have access to this tenant", http.StatusForbidden)
			return
		}

		tenantConnection, err := storage.GetTenantConnection(tenantId)
		if err != nil {
			log.Println("Error fetching organization connection: ", err)
			http.Error(w, "Error fetching data", http.StatusInternalServerError)
			return
		}

		startDateStr := r.URL.Query().Get("start_date")
		endDateStr := r.URL.Query().Get("end_date")

		queryStartDate, err := civil.ParseDate(startDateStr)
		if err != nil {
			http.Error(w, "Invalid start_date format. Use YYYY-MM-DD", http.StatusBadRequest)
			return
		}

		queryEndDate, err := civil.ParseDate(endDateStr)
		if err != nil {
			http.Error(w, "Invalid end_date format. Use YYYY-MM-DD", http.StatusBadRequest)
			return
		}
		//TODO: Set a reasonable limit on the date range

		dailyCrossCounts, err := tenantConnection.GetAllCameraDailyCrossCountsInRange(queryStartDate, queryEndDate)
		if err != nil {
			//TODO: Throw generic error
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
		log.Println("Found daily counts: ", simplifiedDailyCrossCounts)
		w.Header().Set("Content-Type", "application/json")
		jsonEncoder := json.NewEncoder(w)
		if err := jsonEncoder.Encode(simplifiedDailyCrossCounts); err != nil {
			log.Println("Error encoding JSON response: ", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
}

func getTenantByClerkIdHandler(storage *storage.Storage, authService auth.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usr, err := authService.GetClerkUserFromRequest(r)
		if err != nil {
			log.Println("Error getting clerk user from request: ", err)
			http.Error(w, `{"error": "unauthorized"}`, http.StatusUnauthorized)
			return
		}

		clerkOrgID := r.URL.Query().Get("clerk_org_id")
		if clerkOrgID == "" {
			http.Error(w, `{"error": "missing clerk_org_id parameter"}`, http.StatusBadRequest)
			return
		}

		userHasAccess, err := authService.CheckUserAccessToClerkOrganization(r.Context(), clerkOrgID, usr.ID)
		if err != nil {
			log.Println("Error checking user access to tenant: ", err)
			http.Error(w, "Error checking user access", http.StatusInternalServerError)
			return
		}
		if !userHasAccess {
			log.Println("User does not have access to organization: ", clerkOrgID)
			http.Error(w, `{"error": "user does not have access to this organization"}`, http.StatusForbidden)
			return
		}

		tenant, err := storage.GetTenantByClerkOrgID(clerkOrgID)
		if err != nil {
			log.Println("Error fetching tenant ID: ", err)
			http.Error(w, `{"error": "could not find tenant for the organization"}`, http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		jsonEncoder := json.NewEncoder(w)
		if err := jsonEncoder.Encode(tenant); err != nil {
			log.Println("Error encoding JSON response: ", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
}

func getCameraGroupingsHandler(storage *storage.Storage, authService auth.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usr, err := authService.GetClerkUserFromRequest(r)
		if err != nil {
			log.Println("Error getting clerk user from request: ", err)
			http.Error(w, `{"error": "unauthorized"}`, http.StatusUnauthorized)
			return
		}

		tenantIdString := r.URL.Query().Get("tenant_id")
		if tenantIdString == "" {
			http.Error(w, `{"error": "missing tenant_id parameter"}`, http.StatusBadRequest)
			return
		}
		tenantId, err := uuid.Parse(tenantIdString)
		if err != nil {
			http.Error(w, `{"error": "invalid tenant_id parameter"}`, http.StatusBadRequest)
			return
		}

		userHasAccess, err := authService.CheckUserAccessToTenant(r.Context(), storage, usr.ID, tenantId)
		if err != nil {
			log.Println("Error checking user access to tenant: ", err)
			http.Error(w, "Error checking user access", http.StatusInternalServerError)
			return
		}
		if !userHasAccess {
			log.Println("User does not have access to tenant: ", tenantId)
			http.Error(w, `{"error": "user does not have access to this tenant"}`, http.StatusForbidden)
			return
		}

		tenantConnection, err := storage.GetTenantConnection(tenantId)
		if err != nil {
			log.Println("Error fetching tenant connection: ", err)
			http.Error(w, `{"error": "could not access tenant database"}`, http.StatusInternalServerError)
			return
		}
		cameraGroupings, err := tenantConnection.GetAllCameraGroups()
		if err != nil {
			log.Println("Error fetching camera groups: ", err)
			http.Error(w, `{"error": "could not fetch camera groups"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		jsonEncoder := json.NewEncoder(w)
		if err := jsonEncoder.Encode(cameraGroupings); err != nil {
			log.Println("Error encoding JSON response: ", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
}

func addCameraGroupingHandler(storage *storage.Storage, authService auth.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usr, err := authService.GetClerkUserFromRequest(r)
		if err != nil {
			log.Println("Error getting clerk user from request: ", err)
			http.Error(w, `{"error": "unauthorized"}`, http.StatusUnauthorized)
			return
		}
		// Parse JSON request body
		type AddCameraGroupingRequest struct {
			TenantID uuid.UUID `json:"tenant_id"`
			Name     string    `json:"name"`
		}

		var cameraGroupingReq AddCameraGroupingRequest
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&cameraGroupingReq); err != nil {
			log.Println("Error parsing request body:", err)
			http.Error(w, `{"error": "invalid request body"}`, http.StatusBadRequest)
			return
		}

		// Validate required fields
		if cameraGroupingReq.TenantID == uuid.Nil {
			http.Error(w, `{"error": "missing tenant_id parameter"}`, http.StatusBadRequest)
			return
		}

		userHasAccess, err := authService.CheckUserAccessToTenant(r.Context(), storage, usr.ID, cameraGroupingReq.TenantID)
		if err != nil {
			log.Println("Error checking user access to tenant: ", err)
			http.Error(w, `{"error": "error checking user access"}`, http.StatusInternalServerError)
			return
		}
		if !userHasAccess {
			log.Println("User does not have access to tenant: ", cameraGroupingReq.TenantID)
			http.Error(w, `{"error": "user does not have access to this tenant"}`, http.StatusForbidden)
			return
		}

		if cameraGroupingReq.Name == "" {
			http.Error(w, `{"error": "missing name parameter"}`, http.StatusBadRequest)
			return
		}

		tenantConnection, err := storage.GetTenantConnection(cameraGroupingReq.TenantID)
		if err != nil {
			log.Println("Error fetching tenant connection: ", err)
			http.Error(w, `{"error": "could not access tenant database"}`, http.StatusInternalServerError)
			return
		}

		err = tenantConnection.InsertCameraGrouping(&models.CameraGrouping{
			Name: cameraGroupingReq.Name,
		})
		if err != nil {
			log.Println("Error inserting camera grouping: ", err)
			http.Error(w, `{"error": "could not insert camera grouping"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message": "Camera grouping added successfully"}`))
		log.Printf("Camera grouping %v added successfully to tenant %v", cameraGroupingReq.Name, cameraGroupingReq.TenantID)

	}
}

// TODO: Change this. This will definitely cause issues if the scheduled task starts running between this and the initialize call or another call gets made
func checkCameraConnection(ctx context.Context, deviceCommunicator cameraactivity.DeviceCommunicator, camera *models.Camera, username string, password string) error {
	//TODO: Test what happens when this is called as the communicator is being used or two requets at the same time

	cameraHandler := cameraactivity.NewCameraActivityClient(ctx, camera, deviceCommunicator)
	defer cameraHandler.DestroyDevice(ctx)
	err := cameraHandler.Connect(ctx, username, password)
	if err != nil {
		log.Println("Error on camera connect: ", err)
		return err
	}
	defer cameraHandler.Disconnect(ctx)
	log.Println("Camera connection successful")
	return nil

}
func addCameraHandler(storage *storage.Storage, deviceCommunicator cameraactivity.DeviceCommunicator, authService auth.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usr, err := authService.GetClerkUserFromRequest(r)
		if err != nil {
			log.Println("Error getting clerk user from request: ", err)
			http.Error(w, `{"error": "unauthorized"}`, http.StatusUnauthorized)
			return
		}

		// Parse JSON request body
		type AddCameraRequest struct {
			TenantID         uuid.UUID `json:"tenant_id"`
			P2PID            string    `json:"p2p_id"`
			Port             int       `json:"port"`
			CameraGroupingID uint      `json:"camera_grouping_id"`
			DdnsIDServerAddr string    `json:"ddns_id_server_addr"`
			P2PType          string    `json:"p2p_type"`
			OemType          string    `json:"oem_type"`
			Protocol         string    `json:"protocol"`
			Username         string    `json:"username"`
			Password         string    `json:"password"`
		}

		var cameraReq AddCameraRequest
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&cameraReq); err != nil {
			log.Println("Error parsing request body:", err)
			http.Error(w, `{"error": "invalid request body"}`, http.StatusBadRequest)
			return
		}

		// Validate required fields
		if cameraReq.TenantID == uuid.Nil {
			http.Error(w, `{"error": "missing tenant_id parameter"}`, http.StatusBadRequest)
			return
		}

		userHasAccess, err := authService.CheckUserAccessToTenant(r.Context(), storage, usr.ID, cameraReq.TenantID)
		if err != nil {
			log.Println("Error checking user access to tenant: ", err)
			http.Error(w, `{"error": "error checking user access"}`, http.StatusInternalServerError)
			return
		}
		if !userHasAccess {
			log.Println("User does not have access to tenant: ", cameraReq.TenantID)
			http.Error(w, `{"error": "user does not have access to this tenant"}`, http.StatusForbidden)
			return
		}

		// Validate required fields
		if cameraReq.P2PID == "" {
			http.Error(w, `{"error": "missing p2p_id parameter"}`, http.StatusBadRequest)
			return
		}

		if cameraReq.Port == 0 {
			http.Error(w, `{"error": "missing port parameter"}`, http.StatusBadRequest)
			return
		}

		if cameraReq.CameraGroupingID == 0 {
			http.Error(w, `{"error": "missing camera_grouping_id parameter"}`, http.StatusBadRequest)
			return
		}

		// if cameraReq.DdnsIDServerAddr == "" {
		// 	http.Error(w, `{"error": "missing ddns_id_server_addr parameter"}`, http.StatusBadRequest)
		// 	return
		// }

		if cameraReq.P2PType == "" {
			http.Error(w, `{"error": "missing p2p_type parameter"}`, http.StatusBadRequest)
			return
		}

		if cameraReq.OemType == "" {
			http.Error(w, `{"error": "missing oem_type parameter"}`, http.StatusBadRequest)
			return
		}

		if cameraReq.Protocol == "" {
			http.Error(w, `{"error": "missing protocol parameter"}`, http.StatusBadRequest)
			return
		}

		if cameraReq.Username == "" {
			http.Error(w, `{"error": "missing username parameter"}`, http.StatusBadRequest)
			return
		}

		if cameraReq.Password == "" {
			http.Error(w, `{"error": "missing password parameter"}`, http.StatusBadRequest)
			return
		}

		tenantConnection, err := storage.GetTenantConnection(cameraReq.TenantID)
		if err != nil {
			log.Println("Error fetching tenant connection: ", err)
			http.Error(w, `{"error": "could not access tenant database"}`, http.StatusInternalServerError)
			return
		}

		err = checkCameraConnection(r.Context(), deviceCommunicator, &models.Camera{
			P2pId:            cameraReq.P2PID,
			Port:             cameraReq.Port,
			CameraGroupingId: cameraReq.CameraGroupingID,
			DdnsIdServerAddr: cameraReq.DdnsIDServerAddr,
			P2pType:          cameraReq.P2PType,
			OemType:          cameraReq.OemType,
			Protocol:         cameraReq.Protocol,
		}, cameraReq.Username, cameraReq.Password)

		if err != nil {
			log.Println("Error connecting to camera: ", err)
			http.Error(w, `{"error": "could not connect to camera"}`, http.StatusInternalServerError)
			return
		}
		log.Println("Camera connection successful, storing camera...")

		err = tenantConnection.InsertCamera(&models.Camera{
			P2pId:            cameraReq.P2PID,
			Port:             cameraReq.Port,
			CameraGroupingId: cameraReq.CameraGroupingID,
			DdnsIdServerAddr: cameraReq.DdnsIDServerAddr,
			P2pType:          cameraReq.P2PType,
			OemType:          cameraReq.OemType,
			Protocol:         cameraReq.Protocol,
		})

		if err != nil {
			log.Println("Error inserting camera: ", err)
			http.Error(w, `{"error": "could not insert camera"}`, http.StatusInternalServerError)
			return
		}

		//TODO: Probably insert or OVERWRITE the credentials if it already exists
		err = tenantConnection.StoreCameraCredentials(cameraReq.P2PID, cameraReq.Username, cameraReq.Password)
		if err != nil {
			//TODO: Roll back camera insertion if this fails
			//TODO: Make sure we are separating tenants in secrets storage so that they cannot
			// overwrite each other's credentials
			log.Println("Error storing camera credentials: ", err)
			http.Error(w, `{"error": "could not store camera credentials"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message": "Camera parameters and credentials stored successfully"}`))
		log.Printf("Camera %v added successfully to tenant %v", cameraReq.P2PID, cameraReq.TenantID)
	}
}

func getAllTenantsHandler(storage *storage.Storage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Admin check is now handled by middleware
		tenants, err := storage.GetAllTenants()
		if err != nil {
			log.Println("Error fetching all tenants: ", err)
			http.Error(w, `{"error": "could not fetch tenants"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		jsonEncoder := json.NewEncoder(w)
		if err := jsonEncoder.Encode(tenants); err != nil {
			log.Println("Error encoding JSON response: ", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
}

func createTenantHandler(storage *storage.Storage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Println("Creating tenant...")
		// Admin check is now handled by middleware

		// Parse JSON request body
		type TenantRequest struct {
			Name string `json:"tenant_name"`
		}

		var tenantReq TenantRequest
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&tenantReq); err != nil {
			log.Println("Error parsing request body:", err)
			http.Error(w, `{"error": "invalid request body"}`, http.StatusBadRequest)
			return
		}

		if tenantReq.Name == "" {
			http.Error(w, `{"error": "missing tenant_name parameter"}`, http.StatusBadRequest)
			return
		}

		tenant, err := tenantmanager.InitializeTenant(tenantReq.Name, storage)
		if err != nil {
			log.Println("Error creating tenant: ", err)
			http.Error(w, `{"error": "could not create tenant"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		jsonEncoder := json.NewEncoder(w)
		if err := jsonEncoder.Encode(tenant); err != nil {
			log.Println("Error encoding JSON response: ", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		log.Printf("Tenant created successfully: %v", tenant)
	}
}

func fetchMissingCameraCCActivityHandler(storage *storage.Storage, deviceCommunicator cameraactivity.DeviceCommunicator, authService auth.AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usr, err := authService.GetClerkUserFromRequest(r)
		if err != nil {
			log.Println("Error getting clerk user from request: ", err)
			http.Error(w, `{"error": "unauthorized"}`, http.StatusUnauthorized)
			return
		}

		// Parse JSON request body
		type FetchMissingCameraCCActivityRequest struct {
			TenantID      uuid.UUID            `json:"tenant_id"`
			CameraId      *uint                `json:"camera_id"`
			StartDate     string               `json:"start_date"`
			EndDate       string               `json:"end_date"`
			DetectionType models.DetectionType `json:"detection_type"`
		}

		var fetchReq FetchMissingCameraCCActivityRequest
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&fetchReq); err != nil {
			log.Println("Error parsing request body:", err)
			http.Error(w, `{"error": "invalid request body"}`, http.StatusBadRequest)
			return
		}
		if fetchReq.TenantID == uuid.Nil {
			http.Error(w, `{"error": "missing tenant_id parameter"}`, http.StatusBadRequest)
			return
		}
		if fetchReq.CameraId == nil {
			http.Error(w, `{"error": "missing camera_id parameter"}`, http.StatusBadRequest)
			return
		}
		if fetchReq.StartDate == "" {
			http.Error(w, `{"error": "missing start_date parameter"}`, http.StatusBadRequest)
			return
		}
		if fetchReq.EndDate == "" {
			http.Error(w, `{"error": "missing end_date parameter"}`, http.StatusBadRequest)
			return
		}
		if fetchReq.DetectionType == "" {
			http.Error(w, `{"error": "missing detection_type parameter"}`, http.StatusBadRequest)
			return
		}

		if !fetchReq.DetectionType.IsValid() {
			http.Error(w, `{"error": "invalid detection_type"}`, http.StatusBadRequest)
			return
		}

		userHasAccess, err := authService.CheckUserAccessToTenant(r.Context(), storage, usr.ID, fetchReq.TenantID)
		if err != nil {
			log.Println("Error checking user access to tenant: ", err)
			http.Error(w, "Error checking user access", http.StatusInternalServerError)
			return
		}
		if !userHasAccess {
			log.Println("User does not have access to tenant: ", fetchReq.TenantID)
			http.Error(w, `{"error": "user does not have access to this tenant"}`, http.StatusForbidden)
			return
		}

		tenantConnection, err := storage.GetTenantConnection(fetchReq.TenantID)
		if err != nil {
			log.Println("Error fetching tenant connection: ", err)
			http.Error(w, `{"error": "could not access tenant database"}`, http.StatusInternalServerError)
			return
		}

		camera, err := tenantConnection.GetCameraById(*fetchReq.CameraId)
		if err != nil {
			log.Println("Error fetching camera: ", err)
			http.Error(w, `{"error": "could not fetch camera"}`, http.StatusInternalServerError)
			return
		}

		cameraHandler := cameraactivity.NewCameraActivityClient(r.Context(), camera, deviceCommunicator)
		activitymanager := activitymanager.NewActivityManager(tenantConnection)

		startDate, err := civil.ParseDate(fetchReq.StartDate)
		if err != nil {
			http.Error(w, "Invalid start_date format. Use YYYY-MM-DD", http.StatusBadRequest)
			return
		}

		endDate, err := civil.ParseDate(fetchReq.EndDate)
		if err != nil {
			http.Error(w, "Invalid end_date format. Use YYYY-MM-DD", http.StatusBadRequest)
			return
		}
		//TODO: Also fetch other types of crossing
		err = activitymanager.FetchMissingCCActivity(r.Context(), cameraHandler, startDate, endDate, fetchReq.DetectionType)
		if err != nil {
			log.Println("Error fetching missing activity data: ", err)
			http.Error(w, `{"error": "could not fetch missing activity data"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message": "Missing CC activity fetched successfully"}`))
		log.Printf("Missing CC activity fetched successfully for camera %v", *fetchReq.CameraId)
	}
}

func healthCheckHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status": "healthy", "service": "alte-listen"}`))
}

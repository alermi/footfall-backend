package httpserver

import (
	"encoding/json"
	"errors"
	"go-listen/internal/models"
	"go-listen/internal/service"
	"go-listen/internal/storage"
	"log/slog"
	"net/http"
	"net/mail"
	"slices"
	"strconv"

	"cloud.google.com/go/civil"
)

// Route paths
const (
	ROUTE_HEALTH                         = "/health"
	ROUTE_TENANTS_BY_CLERK_ORG           = "/tenants/by-clerk-org"
	ROUTE_CAMERAS                        = "/cameras"
	ROUTE_CAMERAS_STATUS                 = "/cameras/status"
	ROUTE_CAMERA_GROUPINGS               = "/camera-groupings"
	ROUTE_CAMERA_GROUPING_DAILY_ACTIVITY = "/camera-groupings/daily-activity"
	ROUTE_TENANTS                        = "/tenants"
	ROUTE_TENANTS_INVITE_USER            = "/tenants/invite-user"
	ROUTE_TENANTS_CREATE_ORG             = "/tenants/create-org"
	ROUTE_FETCH_MISSING_CC_ACTIVITY      = "/fetch_missing_cc_activity"
)

// TODO: Set timeout to the routes
// TODO: Add versioning to the routes
// TODO: Move identifiers such as camera id to the url path
func addRoutes(mux *http.ServeMux, tenantManagementService *service.TenantManagementService, tenantServiceFactory *service.TenantServiceFactory, cameraActivityServiceFactory *service.CameraActivityServiceFactory) {
	systemAdminMiddleware := WithSystemAdminAuthorization()
	tenantIDMiddleware := WithTenantID(tenantManagementService)
	tenantIDForClerkOrgCreationMiddleware := WithTenantIDForClerkOrgCreation(tenantManagementService)

	// Tenant specific routes
	mux.Handle(http.MethodGet+" "+ROUTE_CAMERA_GROUPING_DAILY_ACTIVITY, tenantIDMiddleware(getCameraGroupingDailyActivityHandler(tenantServiceFactory)))
	mux.Handle(http.MethodGet+" "+ROUTE_CAMERAS, tenantIDMiddleware(getCamerasHandler(tenantServiceFactory)))
	mux.Handle(http.MethodPost+" "+ROUTE_CAMERAS, tenantIDMiddleware(addCameraHandler(tenantServiceFactory)))
	mux.Handle(http.MethodDelete+" "+ROUTE_CAMERAS, tenantIDMiddleware(deleteCameraHandler(tenantServiceFactory)))
	mux.Handle(http.MethodPatch+" "+ROUTE_CAMERAS, tenantIDMiddleware(modifyCameraHandler(tenantServiceFactory)))
	mux.Handle(http.MethodGet+" "+ROUTE_CAMERAS_STATUS, tenantIDMiddleware(getCamerasStatusHandler(tenantServiceFactory)))
	mux.Handle(http.MethodGet+" "+ROUTE_CAMERA_GROUPINGS, tenantIDMiddleware(getCameraGroupingsHandler(tenantServiceFactory)))
	mux.Handle(http.MethodPost+" "+ROUTE_CAMERA_GROUPINGS, tenantIDMiddleware(addCameraGroupingHandler(tenantServiceFactory)))
	mux.Handle(http.MethodPost+" "+ROUTE_FETCH_MISSING_CC_ACTIVITY, tenantIDMiddleware(fetchMissingCameraCCActivityHandler(tenantServiceFactory)))

	// Non-tenant specific routes
	mux.Handle(http.MethodGet+" "+ROUTE_TENANTS_BY_CLERK_ORG, getTenantByClerkIdHandler(tenantManagementService))
	mux.Handle(http.MethodGet+" "+ROUTE_TENANTS, systemAdminMiddleware(getAllTenantsHandler(tenantManagementService)))
	mux.Handle(http.MethodPost+" "+ROUTE_TENANTS, systemAdminMiddleware(createTenantHandler(tenantManagementService)))
	mux.Handle(http.MethodPost+" "+ROUTE_TENANTS_INVITE_USER, systemAdminMiddleware(tenantIDMiddleware(sendInitialUserInvite(tenantManagementService))))
	mux.Handle(http.MethodDelete+" "+ROUTE_TENANTS_INVITE_USER, systemAdminMiddleware(tenantIDMiddleware(revokeInitialUserInvite(tenantManagementService))))
	mux.Handle(http.MethodPost+" "+ROUTE_TENANTS_CREATE_ORG, tenantIDForClerkOrgCreationMiddleware(createTenantOrgHandler(tenantManagementService)))
}

func getCameraGroupingDailyActivityHandler(tenantServiceFactory *service.TenantServiceFactory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			slog.Warn("getCameraGroupingDailyActivityHandler was called but tenant id could not be fetched", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}

		groupingIDStr := r.URL.Query().Get("camera_grouping_id")
		if groupingIDStr == "" {
			slog.Warn("Missing camera_grouping_id parameter")
			WriteHTTPError(w, http.StatusBadRequest, "Missing camera_grouping_id parameter")
			return
		}

		groupingID, err := strconv.ParseUint(groupingIDStr, 10, 64)
		if err != nil {
			slog.Warn("Error parsing camera_grouping_id", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "Invalid camera_grouping_id format")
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
		numDates := queryEndDate.DaysSince(queryStartDate)

		if numDates <= 0 {
			slog.Warn("Invalid date range")
			WriteHTTPError(w, http.StatusBadRequest, "Invalid date range")
			return
		}

		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			slog.Error("Error building tenant service", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not build tenant service")
			return
		}

		dailyCrossCounts, err := tenantService.GetAllCameraGroupDailyCrossCountsInRange(r.Context(), uint(groupingID), queryStartDate, queryEndDate)
		if err != nil {
			slog.Error("Error fetching daily cross counts", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "error fetching daily cross counts")
			return
		}

		type dayActivity struct {
			HourlyData []int32    `json:"hourly_data"`
			Date       civil.Date `json:"date"`
			CameraID   uint       `json:"camera_id"`
		}

		type crossTypeResponse struct {
			CrossType       models.CrossType `json:"cross_type"`
			DailyActivities []dayActivity    `json:"daily_activities"`
		}

		type detectionTypeResponse struct {
			DetectionType models.DetectionType `json:"detection_type"`
			CrossTypes    []crossTypeResponse  `json:"cross_types"`
		}

		type cameraGroupingResponse struct {
			DetectionTypes []detectionTypeResponse `json:"detection_types"`
		}

		response := &cameraGroupingResponse{
			DetectionTypes: make([]detectionTypeResponse, 0, len(models.AllDetectionTypes)),
		}
		for _, dailyCrossCount := range dailyCrossCounts {
			camera := dailyCrossCount.Camera
			if camera == nil {
				//This should never happen since we are fetching by camera grouping id
				slog.Error("Found nil camera while returning daily activity response. Skipping")
				continue
			}
			cameraID := camera.ID

			detectionType := dailyCrossCount.DetectionType
			if !detectionType.IsValid() {
				slog.Error("Found invalid detection type while returning daily activity response. Skipping")
				continue
			}

			crossType := dailyCrossCount.CrossType
			if !crossType.IsValid() {
				slog.Error("Found invalid cross type while returning daily activity response. Skipping")
				continue
			}

			hourlyData := dailyCrossCount.HourlyData
			if len(hourlyData) != 24 {
				slog.Error("Found invalid number of hourly data while returning daily activity response. Skipping", "number_of_items", len(hourlyData))
				continue
			}

			date := dailyCrossCount.Date
			if !date.IsValid() {
				slog.Error("Found invalid date while returning daily activity response. Skipping")
				continue
			}

			foundDetectionTypeIndex := slices.IndexFunc(response.DetectionTypes, func(item detectionTypeResponse) bool {
				return item.DetectionType == detectionType
			})

			var currDetectionTypeResponse *detectionTypeResponse
			if foundDetectionTypeIndex == -1 {
				newDetectionType := detectionTypeResponse{
					DetectionType: detectionType,
					CrossTypes:    make([]crossTypeResponse, 0, len(models.AllCrossTypes)),
				}
				response.DetectionTypes = append(response.DetectionTypes, newDetectionType)
				currDetectionTypeResponse = &response.DetectionTypes[len(response.DetectionTypes)-1]
			} else {
				currDetectionTypeResponse = &response.DetectionTypes[foundDetectionTypeIndex]
			}

			foundCrossTypeIndex := slices.IndexFunc(currDetectionTypeResponse.CrossTypes, func(item crossTypeResponse) bool {
				return item.CrossType == crossType
			})

			var currCrossTypeResponse *crossTypeResponse
			if foundCrossTypeIndex == -1 {
				newCrossType := crossTypeResponse{
					CrossType:       crossType,
					DailyActivities: make([]dayActivity, 0, numDates),
				}
				currDetectionTypeResponse.CrossTypes = append(currDetectionTypeResponse.CrossTypes, newCrossType)
				currCrossTypeResponse = &currDetectionTypeResponse.CrossTypes[len(currDetectionTypeResponse.CrossTypes)-1]
			} else {
				currCrossTypeResponse = &currDetectionTypeResponse.CrossTypes[foundCrossTypeIndex]
			}

			currCrossTypeResponse.DailyActivities = append(currCrossTypeResponse.DailyActivities, dayActivity{
				HourlyData: hourlyData,
				Date:       date,
				CameraID:   cameraID,
			})
		}

		body, err := json.Marshal(response)
		if err != nil {
			slog.Error("Error encoding JSON response", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "Error encoding JSON response")
			return
		}
		WriteHTTPResponse(w, body, http.StatusOK)
	}
}

func getTenantByClerkIdHandler(tenantManagementService *service.TenantManagementService) http.HandlerFunc {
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

		tenant, err := tenantManagementService.GetTenantByClerkOrgID(r.Context(), clerkOrgID)
		if err != nil {
			slog.Warn("Error fetching tenant ID", "error", err)
			WriteHTTPError(w, http.StatusNotFound, "could not find tenant for the organization")
			return
		}

		body, err := json.Marshal(tenant)
		if err != nil {
			slog.Error("Error encoding JSON response", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "error encoding JSON response")
			return
		}
		WriteHTTPResponse(w, body, http.StatusOK)
	}
}

func getCameraGroupingsHandler(tenantServiceFactory *service.TenantServiceFactory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			slog.Warn("getCameraGroupingsHandler was called but tenant id could not be fetched", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}
		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			slog.Error("Error building tenant service", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not build tenant service")
			return
		}

		cameraGroupings, err := tenantService.GetAllCameraGroups(r.Context())
		if err != nil {
			slog.Error("Error fetching camera groups", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not fetch camera groups")
			return
		}

		body, err := json.Marshal(cameraGroupings)
		if err != nil {
			slog.Error("Error encoding JSON response", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "error encoding JSON response")
			return
		}
		WriteHTTPResponse(w, body, http.StatusOK)
	}
}

func addCameraGroupingHandler(tenantServiceFactory *service.TenantServiceFactory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		type AddCameraGroupingRequest struct {
			Name string `json:"name"`
		}

		var cameraGroupingReq AddCameraGroupingRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&cameraGroupingReq); err != nil {
			slog.Warn("Error parsing request body", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if cameraGroupingReq.Name == "" {
			slog.Warn("Missing name parameter")
			WriteHTTPError(w, http.StatusBadRequest, "missing name parameter")
			return
		}

		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			slog.Warn("addCameraGroupingHandler was called but tenant id could not be fetched", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}
		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			slog.Error("Error building tenant service", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not build tenant service")
			return
		}

		_, err = tenantService.CreateCameraGrouping(r.Context(), cameraGroupingReq.Name)
		if err != nil {
			slog.Error("Error inserting camera grouping", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not insert camera grouping")
			return
		}

		WriteHTTPResponseMessage(w, "Camera grouping added successfully", http.StatusCreated)
		slog.Info("Camera grouping added successfully", "name", cameraGroupingReq.Name, "tenant_id", tenantID)

	}
}

func addCameraHandler(tenantServiceFactory *service.TenantServiceFactory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Parse JSON request body
		type AddCameraRequest struct {
			P2PID             string `json:"p2p_id"`
			Port              int    `json:"port"`
			CameraGroupingIDs []uint `json:"camera_grouping_ids"`
			DdnsIDServerAddr  string `json:"ddns_id_server_addr"`
			P2PType           string `json:"p2p_type"`
			OemType           string `json:"oem_type"`
			Protocol          string `json:"protocol"`
			Username          string `json:"username"`
			Password          string `json:"password"`
		}

		var cameraReq AddCameraRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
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
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			slog.Warn("addCameraHandler was called but tenant id could not be fetched", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}

		credentials := models.CameraCredentials{
			Username: cameraReq.Username,
			Password: cameraReq.Password,
		}
		cameraConfig := models.CameraConnectionConfig{
			P2pId:            cameraReq.P2PID,
			Port:             cameraReq.Port,
			DdnsIdServerAddr: cameraReq.DdnsIDServerAddr,
			P2pType:          cameraReq.P2PType,
			OemType:          cameraReq.OemType,
			Protocol:         cameraReq.Protocol,
		}

		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			slog.Error("Error building tenant service", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not build tenant service")
			return
		}
		if err := tenantService.CheckCameraConnection(r.Context(), credentials, cameraConfig); err != nil {
			slog.Error("Error connecting to camera", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "could not connect to camera")
			return
		}

		if err = tenantService.CreateCamera(r.Context(), credentials, cameraConfig, cameraReq.CameraGroupingIDs); err != nil {
			if errors.Is(err, storage.ErrCameraGroupingNotFound) {
				slog.Warn("Camera grouping not found while creating camera", "error", err)
				WriteHTTPError(w, http.StatusBadRequest, "camera grouping not found")
				return
			}
			slog.Error("Error creating camera", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not create camera")
			return
		}

		WriteHTTPResponseMessage(w, "Camera added successfully", http.StatusCreated)
		slog.Info("Camera added successfully", "p2p_id", cameraReq.P2PID, "tenant_id", tenantID)
	}
}

func getCamerasHandler(tenantServiceFactory *service.TenantServiceFactory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			slog.Warn("getCamerasHandler was called but tenant id could not be fetched", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}
		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			slog.Error("Error building tenant service", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not build tenant service")
			return
		}

		cameras, err := tenantService.GetAllCamerasIncludingGroupings(r.Context())
		if err != nil {
			slog.Error("Error fetching cameras", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not fetch cameras")
			return
		}

		// The legacy camera_grouping_id column stays out of this response, so dropping it later
		// doesn't change the contract.
		type cameraResponse struct {
			ID uint `json:"id"`
			models.CameraConnectionConfig
			CameraGroupingIDs []uint `json:"camera_grouping_ids"`
		}

		response := make([]cameraResponse, 0, len(cameras))
		for _, camera := range cameras {
			groupingIDs := make([]uint, 0, len(camera.CameraGroupings))
			for _, grouping := range camera.CameraGroupings {
				groupingIDs = append(groupingIDs, grouping.ID)
			}
			slices.Sort(groupingIDs)
			response = append(response, cameraResponse{
				ID:                     camera.ID,
				CameraConnectionConfig: camera.CameraConnectionConfig,
				CameraGroupingIDs:      groupingIDs,
			})
		}

		body, err := json.Marshal(response)
		if err != nil {
			slog.Error("Error encoding JSON response", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "error encoding JSON response")
			return
		}
		WriteHTTPResponse(w, body, http.StatusOK)
	}
}

func deleteCameraHandler(tenantServiceFactory *service.TenantServiceFactory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		type RemoveCameraRequest struct {
			CameraID *uint `json:"camera_id"`
		}

		var request RemoveCameraRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			slog.Warn("Error parsing request body", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if request.CameraID == nil {
			slog.Warn("Received request to remove camera with empty camera ID")
			WriteHTTPError(w, http.StatusBadRequest, "missing camera_id parameter")
			return
		}

		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			slog.Warn("deleteCameraHandler was called but tenant id could not be fetched", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}

		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			slog.Error("Error building tenant service", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not build tenant service")
			return
		}

		if err = tenantService.RemoveCamera(r.Context(), *request.CameraID); err != nil {
			slog.Error("Failed to remove camera", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "Failed to remove camera")
			return
		}
		WriteHTTPResponseMessage(w, "Camera removed successfully", http.StatusOK)
	}
}

func modifyCameraHandler(tenantServiceFactory *service.TenantServiceFactory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			slog.Warn("modifyCameraHandler was called but tenant id could not be fetched", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}
		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			slog.Error("Error building tenant service", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not build tenant service")
			return
		}

		type CameraPatchRequest struct {
			CameraID    uint                                   `json:"camera_id"`
			Record      *storage.ModifyCameraRepositoryRequest `json:"record"`
			Credentials *models.CameraCredentials              `json:"credentials"`
		}

		var cameraPatchReq CameraPatchRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&cameraPatchReq); err != nil {
			slog.Warn("Error parsing request body", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		if cameraPatchReq.Credentials == nil && cameraPatchReq.Record == nil {
			slog.Warn("Modify camera request contains no credentials or record")
			WriteHTTPError(w, http.StatusBadRequest, "modify camera request contains no credentials or record")
			return
		}

		if cameraPatchReq.Credentials != nil {
			if cameraPatchReq.Credentials.Username == "" {
				slog.Warn("Missing username parameter")
				WriteHTTPError(w, http.StatusBadRequest, "missing username parameter")
				return
			}
			if cameraPatchReq.Credentials.Password == "" {
				slog.Warn("Missing password parameter")
				WriteHTTPError(w, http.StatusBadRequest, "missing password parameter")
				return
			}
		}

		if cameraPatchReq.Record != nil {
			if cameraPatchReq.Record.Port == nil && cameraPatchReq.Record.DdnsIDServerAddr == nil && cameraPatchReq.Record.P2PType == nil && cameraPatchReq.Record.OemType == nil && cameraPatchReq.Record.Protocol == nil {
				slog.Warn("Modify camera request contains no record fields to update")
				WriteHTTPError(w, http.StatusBadRequest, "modify camera request contains no record fields to update")
				return
			}
		}
		//TODO: Sanitize Inputs
		modifyRequest := service.ModifyCameraRequest{
			Credentials: cameraPatchReq.Credentials,
			Record:      cameraPatchReq.Record,
		}
		if err = tenantService.ModifyCamera(r.Context(), cameraPatchReq.CameraID, modifyRequest); err != nil {
			WriteHTTPError(w, http.StatusInternalServerError, "unable to update")
			slog.Error("Error modifying camera", "error", err, "camera_id", cameraPatchReq.CameraID)
			return
		}
		WriteHTTPResponseMessage(w, "Updated successfully", http.StatusOK)
	}
}

func getAllTenantsHandler(tenantManagementService *service.TenantManagementService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenants, err := tenantManagementService.GetAllTenants(r.Context())
		if err != nil {
			slog.Error("Error fetching all tenants", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not fetch tenants")
			return
		}
		body, err := json.Marshal(tenants)
		if err != nil {
			slog.Error("Error encoding JSON response", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "error encoding JSON response")
			return
		}
		WriteHTTPResponse(w, body, http.StatusOK)
	}
}

func createTenantHandler(tenantManagementService *service.TenantManagementService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slog.Info("Creating tenant...")
		// Admin check is now handled by middleware

		// Parse JSON request body
		type TenantRequest struct {
			Name string `json:"tenant_name"`
		}

		var tenantReq TenantRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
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
		tenant, err := tenantManagementService.CreateTenant(r.Context(), tenantReq.Name)
		if err != nil {
			slog.Error("Error creating tenant", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not create tenant")
			return
		}

		body, err := json.Marshal(tenant)
		if err != nil {
			slog.Error("Error encoding JSON response", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "error encoding JSON response")
			return
		}
		WriteHTTPResponse(w, body, http.StatusCreated)
		slog.Info("Tenant created successfully", "tenant", tenant)
	}
}

func fetchMissingCameraCCActivityHandler(tenantServiceFactory *service.TenantServiceFactory) http.HandlerFunc {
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
		decoder.DisallowUnknownFields()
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
		cameraId := *fetchReq.CameraId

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

		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			slog.Warn("fetchMissingCameraCCActivityHandler was called but tenant id could not be fetched", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}
		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			slog.Error("Error building tenant service", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not build tenant service")
			return
		}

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

		if endDate.DaysSince(startDate) < 0 {
			slog.Warn("Invalid date range", "start_date", startDate, "end_date", endDate)
			WriteHTTPError(w, http.StatusBadRequest, "end_date must be after or equal to start_date")
			return
		}

		camera, err := tenantService.GetCameraById(r.Context(), cameraId)
		if err != nil {
			slog.Error("Error retrieving camera", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not find camera")
			return
		}

		fetchRequest, err := tenantService.BuildUniformActivityFetchParams([]models.Camera{*camera}, startDate, endDate, []models.DetectionType{fetchReq.DetectionType}, models.AllCrossTypes)
		if err != nil {
			slog.Error("Error building uniform activity fetch params", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not request activity data")
			return
		}
		err = tenantService.FillMissingCameraCCActivity(r.Context(), fetchRequest)
		if err != nil {
			slog.Error("Error fetching missing activity data", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not fetch missing activity data")
			return
		}
		WriteHTTPResponseMessage(w, "Missing CC activity fetched successfully", http.StatusOK)
		slog.Info("Missing CC activity fetched successfully", "camera_id", cameraId)
	}
}

func healthCheckHandler(w http.ResponseWriter, r *http.Request) {
	bodyStruct := struct {
		Status  string `json:"status"`
		Service string `json:"service"`
	}{
		Status:  "healthy",
		Service: "alte-listen",
	}
	body, err := json.Marshal(bodyStruct)
	if err != nil {
		slog.Error("Failed to marshal healthy status body", "error", err)
		WriteHTTPError(w, http.StatusInternalServerError, "cannot build healthy status object")
		return
	}
	WriteHTTPResponse(w, body, http.StatusOK)
}

type InviteUserRequest struct {
	Email string `json:"email"`
}

func sendInitialUserInvite(tenantManagementService *service.TenantManagementService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			slog.Warn("sendInitialUserInvite was called but tenant id could not be fetched", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}
		var inviteReq InviteUserRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&inviteReq); err != nil {
			slog.Warn("Error parsing request body", "error", err)
			WriteHTTPError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		parsedEmail, err := mail.ParseAddress(inviteReq.Email)
		if err != nil {
			slog.Warn("Invalid email format in request body for invite user")
			WriteHTTPError(w, http.StatusBadRequest, "invalid email format")
			return
		}

		err = tenantManagementService.SendInitialTenantInvite(r.Context(), tenantID, parsedEmail.Address)
		if err != nil {
			//TODO: Specify if this failure was due to an existing invite
			WriteHTTPError(w, http.StatusInternalServerError, "Failed to create the invitation.")
			return
		}
		WriteHTTPResponseMessage(w, "Invitation created successfully", http.StatusCreated)
	}
}

func revokeInitialUserInvite(tenantManagementService *service.TenantManagementService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			slog.Warn("revokeInitialUserInvite was called but tenant id could not be fetched", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}

		err = tenantManagementService.RevokeInitialTenantInvite(r.Context(), tenantID)
		if err != nil {
			//TODO: Specify the error cause/type
			WriteHTTPError(w, http.StatusInternalServerError, "Failed to revoke the invitation.")
			slog.Error("Error revoking invitation", "error", err)
			return
		}
		WriteHTTPResponseMessage(w, "Invitation revoked successfully", http.StatusOK)
	}
}

func createTenantOrgHandler(tenantManagementService *service.TenantManagementService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			slog.Warn("createTenantOrgHandler was called but tenant id could not be fetched", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}
		userAuthInfo, err := GetUserAuthInformationFromRequestContext(r)
		if err != nil {
			slog.Error("Error getting user auth information", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}

		clerkOrgID, err := tenantManagementService.CreateClerkOrganizationForTenant(r.Context(), tenantID, userAuthInfo.ClerkUserID)
		if err != nil {
			slog.Error("Error creating clerk organization", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "Failed to create the organization.")
			return
		}
		resp := map[string]string{
			"message":      "Organization created successfully",
			"clerk_org_id": clerkOrgID,
		}
		body, err := json.Marshal(resp)
		if err != nil {
			slog.Error("Error encoding JSON response", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "Failed to encode response.")
			return
		}
		WriteHTTPResponse(w, body, http.StatusCreated)
	}
}

func getCamerasStatusHandler(tenantServiceFactory *service.TenantServiceFactory) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			slog.Warn("getCamerasStatusHandler was called but tenant id could not be fetched", "error", err)
			WriteHTTPUnauthorizedError(w)
			return
		}
		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			slog.Error("Error building tenant service", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not build tenant service")
			return
		}

		cameraStatuses := tenantService.GetAllCamerasStatus()
		body, err := json.Marshal(cameraStatuses)
		if err != nil {
			slog.Error("Error while marshaling camera status map", "error", err)
			WriteHTTPError(w, http.StatusInternalServerError, "could not parse camera status")
			return
		}

		WriteHTTPResponse(w, body, http.StatusOK)
	}
}

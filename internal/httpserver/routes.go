package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/storage"
	"log/slog"
	"net/http"
	"net/mail"
	"slices"

	"cloud.google.com/go/civil"
)

// Path parameter names
const (
	PathParamTenantID         = "tenant_id"
	PathParamCameraID         = "camera_id"
	PathParamCameraGroupingID = "camera_grouping_id"
	PathParamClerkOrgID       = "clerk_org_id"
)

// Route paths
const (
	RouteHealth                      = "/health"
	RouteOrganizationTenant          = "/organizations/{" + PathParamClerkOrgID + "}/tenant"
	RouteCameras                     = "/cameras"
	RouteCamera                      = "/cameras/{" + PathParamCameraID + "}"
	RouteCamerasStatus               = "/cameras/status"
	RouteCameraActivityBackfills     = RouteCamera + "/activity-backfills"
	RouteCameraGroupings             = "/camera-groupings"
	RouteCameraGroupingDailyActivity = "/camera-groupings/{" + PathParamCameraGroupingID + "}/daily-activity"
	RouteTenants                     = "/tenants"
	RouteTenantInitialInvitation     = "/tenants/{" + PathParamTenantID + "}/initial-invitation"
	RouteTenantOrganization          = "/tenants/{" + PathParamTenantID + "}/organization"
)

// TODO: Set timeout to the routes
// TODO: Add versioning to the routes
func addRoutes(mux *http.ServeMux, tenantManagementService *service.TenantManagementService, tenantServiceFactory *service.TenantServiceFactory, cameraActivityServiceFactory *service.CameraActivityServiceFactory) {
	systemAdminMiddleware := WithSystemAdminAuthorization()
	tenantIDMiddleware := WithTenantID(tenantManagementService)
	tenantIDForClerkOrgCreationMiddleware := WithTenantIDForClerkOrgCreation(tenantManagementService)

	// Tenant specific routes
	mux.Handle(http.MethodGet+" "+RouteCameraGroupingDailyActivity, tenantIDMiddleware(getCameraGroupingDailyActivityHandler(tenantServiceFactory)))
	mux.Handle(http.MethodGet+" "+RouteCameras, tenantIDMiddleware(getCamerasHandler(tenantServiceFactory)))
	mux.Handle(http.MethodPost+" "+RouteCameras, tenantIDMiddleware(addCameraHandler(tenantServiceFactory)))
	mux.Handle(http.MethodDelete+" "+RouteCamera, tenantIDMiddleware(deleteCameraHandler(tenantServiceFactory)))
	mux.Handle(http.MethodPatch+" "+RouteCamera, tenantIDMiddleware(modifyCameraHandler(tenantServiceFactory)))
	mux.Handle(http.MethodGet+" "+RouteCamerasStatus, tenantIDMiddleware(getCamerasStatusHandler(tenantServiceFactory)))
	mux.Handle(http.MethodGet+" "+RouteCameraGroupings, tenantIDMiddleware(getCameraGroupingsHandler(tenantServiceFactory)))
	mux.Handle(http.MethodPost+" "+RouteCameraGroupings, tenantIDMiddleware(addCameraGroupingHandler(tenantServiceFactory)))
	mux.Handle(http.MethodPost+" "+RouteCameraActivityBackfills, tenantIDMiddleware(fetchMissingCameraCCActivityHandler(tenantServiceFactory)))

	// Non-tenant specific routes
	mux.Handle(http.MethodGet+" "+RouteOrganizationTenant, getOrganizationTenantHandler(tenantManagementService))
	mux.Handle(http.MethodGet+" "+RouteTenants, systemAdminMiddleware(getAllTenantsHandler(tenantManagementService)))
	mux.Handle(http.MethodPost+" "+RouteTenants, systemAdminMiddleware(createTenantHandler(tenantManagementService)))
	mux.Handle(http.MethodPost+" "+RouteTenantInitialInvitation, systemAdminMiddleware(tenantIDMiddleware(sendInitialUserInvite(tenantManagementService))))
	mux.Handle(http.MethodDelete+" "+RouteTenantInitialInvitation, systemAdminMiddleware(tenantIDMiddleware(revokeInitialUserInvite(tenantManagementService))))
	mux.Handle(http.MethodPost+" "+RouteTenantOrganization, tenantIDForClerkOrgCreationMiddleware(createTenantOrgHandler(tenantManagementService)))
}

func getCameraGroupingDailyActivityHandler(tenantServiceFactory *service.TenantServiceFactory) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			return err
		}

		groupingID, err := parseIDPathValue(r, PathParamCameraGroupingID)
		if err != nil {
			return err
		}

		startDateStr := r.URL.Query().Get("start_date")
		endDateStr := r.URL.Query().Get("end_date")

		queryStartDate, err := civil.ParseDate(startDateStr)
		if err != nil {
			return badRequest("Invalid start_date format. Use YYYY-MM-DD", err)
		}

		queryEndDate, err := civil.ParseDate(endDateStr)
		if err != nil {
			return badRequest("Invalid end_date format. Use YYYY-MM-DD", err)
		}
		//TODO: Set a reasonable limit on the date range
		numDates := queryEndDate.DaysSince(queryStartDate)

		if numDates <= 0 {
			return badRequest("Invalid date range", fmt.Errorf("start_date %s, end_date %s", queryStartDate, queryEndDate))
		}

		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			return internalServerError("could not build tenant service", err)
		}

		dailyCrossCounts, err := tenantService.GetAllCameraGroupDailyCrossCountsInRange(r.Context(), groupingID, queryStartDate, queryEndDate)
		if err != nil {
			return internalServerError("error fetching daily cross counts", err)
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
			return internalServerError("Error encoding JSON response", err)
		}
		WriteHTTPResponse(w, body, http.StatusOK)
		return nil
	}
}

func getOrganizationTenantHandler(tenantManagementService *service.TenantManagementService) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		clerkOrgID := r.PathValue(PathParamClerkOrgID)

		userHasAccess, err := CheckUserAccessToClerkOrganization(r, clerkOrgID)
		if err != nil {
			return internalServerError("Error checking user access", err)
		}
		if !userHasAccess {
			return forbidden(fmt.Errorf("user does not have access to organization %q", clerkOrgID))
		}

		tenant, err := tenantManagementService.GetTenantByClerkOrgID(r.Context(), clerkOrgID)
		if err != nil {
			if errors.Is(err, storage.ErrTenantNotFound) {
				return notFound("could not find tenant for the organization", fmt.Errorf("organization %q: %w", clerkOrgID, err))
			}
			return internalServerError("could not fetch tenant for the organization", err)
		}

		body, err := json.Marshal(tenant)
		if err != nil {
			return internalServerError("error encoding JSON response", err)
		}
		WriteHTTPResponse(w, body, http.StatusOK)
		return nil
	}
}

func getCameraGroupingsHandler(tenantServiceFactory *service.TenantServiceFactory) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			return err
		}
		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			return internalServerError("could not build tenant service", err)
		}

		cameraGroupings, err := tenantService.GetAllCameraGroups(r.Context())
		if err != nil {
			return internalServerError("could not fetch camera groups", err)
		}

		body, err := json.Marshal(cameraGroupings)
		if err != nil {
			return internalServerError("error encoding JSON response", err)
		}
		WriteHTTPResponse(w, body, http.StatusOK)
		return nil
	}
}

func addCameraGroupingHandler(tenantServiceFactory *service.TenantServiceFactory) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {

		type AddCameraGroupingRequest struct {
			Name string `json:"name"`
		}

		var cameraGroupingReq AddCameraGroupingRequest
		if err := decodeJSONBody(r, &cameraGroupingReq); err != nil {
			return err
		}
		if cameraGroupingReq.Name == "" {
			return badRequest("missing name parameter", nil)
		}

		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			return err
		}
		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			return internalServerError("could not build tenant service", err)
		}

		cameraGrouping, err := tenantService.CreateCameraGrouping(r.Context(), cameraGroupingReq.Name)
		if err != nil {
			return internalServerError("could not insert camera grouping", err)
		}

		// A new grouping has no cameras, and GET /camera-groupings lists that as [] rather than null.
		cameraGrouping.Cameras = []models.Camera{}
		body, err := json.Marshal(cameraGrouping)
		if err != nil {
			return internalServerError("error encoding JSON response", err)
		}
		WriteHTTPResponse(w, body, http.StatusCreated)
		slog.Info("Camera grouping added successfully", "name", cameraGroupingReq.Name, "tenant_id", tenantID)
		return nil
	}
}

func addCameraHandler(tenantServiceFactory *service.TenantServiceFactory) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		// Parse JSON request body
		type AddCameraRequest struct {
			P2PID             string `json:"p2p_id"`
			Port              int    `json:"port"`
			CameraGroupingIDs []uint `json:"camera_grouping_ids"`
			DDNSIDServerAddr  string `json:"ddns_id_server_addr"`
			P2PType           string `json:"p2p_type"`
			OEMType           string `json:"oem_type"`
			Protocol          string `json:"protocol"`
			Username          string `json:"username"`
			Password          string `json:"password"`
		}

		var cameraReq AddCameraRequest
		if err := decodeJSONBody(r, &cameraReq); err != nil {
			return err
		}

		// Validate required fields
		if cameraReq.P2PID == "" {
			return badRequest("missing p2p_id parameter", nil)
		}

		if cameraReq.Port == 0 {
			return badRequest("missing port parameter", nil)
		}

		// if cameraReq.DDNSIDServerAddr == "" {
		// 	http.Error(w, `{"error": "missing ddns_id_server_addr parameter"}`, http.StatusBadRequest)
		// 	return
		// }

		if cameraReq.P2PType == "" {
			return badRequest("missing p2p_type parameter", nil)
		}

		if cameraReq.OEMType == "" {
			return badRequest("missing oem_type parameter", nil)
		}

		if cameraReq.Protocol == "" {
			return badRequest("missing protocol parameter", nil)
		}

		if cameraReq.Username == "" {
			return badRequest("missing username parameter", nil)
		}

		if cameraReq.Password == "" {
			return badRequest("missing password parameter", nil)
		}
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			return err
		}

		credentials := models.CameraCredentials{
			Username: cameraReq.Username,
			Password: cameraReq.Password,
		}
		cameraConfig := models.CameraConnectionConfig{
			P2PID:            cameraReq.P2PID,
			Port:             cameraReq.Port,
			DDNSIDServerAddr: cameraReq.DDNSIDServerAddr,
			P2PType:          cameraReq.P2PType,
			OEMType:          cameraReq.OEMType,
			Protocol:         cameraReq.Protocol,
		}

		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			return internalServerError("could not build tenant service", err)
		}
		if err := tenantService.CheckCameraConnection(r.Context(), credentials, cameraConfig); err != nil {
			return newHTTPError(http.StatusBadRequest, codeCameraConnectionFailed, "could not connect to camera", err)
		}

		camera, err := tenantService.CreateCamera(r.Context(), credentials, cameraConfig, cameraReq.CameraGroupingIDs)
		if err != nil {
			if errors.Is(err, storage.ErrCameraGroupingNotFound) {
				return newHTTPError(http.StatusBadRequest, codeCameraGroupingNotFound, "camera grouping not found", err)
			}
			return internalServerError("could not create camera", err)
		}

		body, err := json.Marshal(camera)
		if err != nil {
			return internalServerError("error encoding JSON response", err)
		}
		WriteHTTPResponse(w, body, http.StatusCreated)
		slog.Info("Camera added successfully", "p2p_id", cameraReq.P2PID, "tenant_id", tenantID)
		return nil
	}
}

func getCamerasHandler(tenantServiceFactory *service.TenantServiceFactory) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			return err
		}
		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			return internalServerError("could not build tenant service", err)
		}

		cameras, err := tenantService.GetAllCamerasIncludingGroupings(r.Context())
		if err != nil {
			return internalServerError("could not fetch cameras", err)
		}

		body, err := json.Marshal(cameras)
		if err != nil {
			return internalServerError("error encoding JSON response", err)
		}
		WriteHTTPResponse(w, body, http.StatusOK)
		return nil
	}
}

func deleteCameraHandler(tenantServiceFactory *service.TenantServiceFactory) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		cameraID, err := parseIDPathValue(r, PathParamCameraID)
		if err != nil {
			return err
		}

		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			return err
		}

		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			return internalServerError("could not build tenant service", err)
		}

		if err = tenantService.RemoveCamera(r.Context(), cameraID); err != nil {
			if errors.Is(err, storage.ErrCameraNotFound) {
				return notFound("camera not found", err)
			}
			return internalServerError("Failed to remove camera", err)
		}
		return WriteHTTPResponseMessage(w, "Camera removed successfully", http.StatusOK)
	}
}

func modifyCameraHandler(tenantServiceFactory *service.TenantServiceFactory) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		cameraID, err := parseIDPathValue(r, PathParamCameraID)
		if err != nil {
			return err
		}

		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			return err
		}
		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			return internalServerError("could not build tenant service", err)
		}

		type CameraPatchRequest struct {
			Record      *storage.ModifyCameraRepositoryRequest `json:"record"`
			Credentials *models.CameraCredentials              `json:"credentials"`
		}

		var cameraPatchReq CameraPatchRequest
		if err := decodeJSONBody(r, &cameraPatchReq); err != nil {
			return err
		}

		if cameraPatchReq.Credentials == nil && cameraPatchReq.Record == nil {
			return badRequest("modify camera request contains no credentials or record", nil)
		}

		if cameraPatchReq.Credentials != nil {
			if cameraPatchReq.Credentials.Username == "" {
				return badRequest("missing username parameter", nil)
			}
			if cameraPatchReq.Credentials.Password == "" {
				return badRequest("missing password parameter", nil)
			}
		}

		if cameraPatchReq.Record != nil {
			if cameraPatchReq.Record.Port == nil && cameraPatchReq.Record.DDNSIDServerAddr == nil && cameraPatchReq.Record.P2PType == nil && cameraPatchReq.Record.OEMType == nil && cameraPatchReq.Record.Protocol == nil {
				return badRequest("modify camera request contains no record fields to update", nil)
			}
		}
		// TODO: Validate the record's values too: the port range and the allowed p2p_type, oem_type and protocol values.
		modifyRequest := service.ModifyCameraRequest{
			Credentials: cameraPatchReq.Credentials,
			Record:      cameraPatchReq.Record,
		}
		if err = tenantService.ModifyCamera(r.Context(), cameraID, modifyRequest); err != nil {
			if errors.Is(err, storage.ErrCameraNotFound) {
				return notFound("camera not found", err)
			}
			return internalServerError("unable to update", fmt.Errorf("camera %d: %w", cameraID, err))
		}
		return WriteHTTPResponseMessage(w, "Updated successfully", http.StatusOK)
	}
}

func getAllTenantsHandler(tenantManagementService *service.TenantManagementService) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		tenants, err := tenantManagementService.GetAllTenants(r.Context())
		if err != nil {
			return internalServerError("could not fetch tenants", err)
		}
		body, err := json.Marshal(tenants)
		if err != nil {
			return internalServerError("error encoding JSON response", err)
		}
		WriteHTTPResponse(w, body, http.StatusOK)
		return nil
	}
}

func createTenantHandler(tenantManagementService *service.TenantManagementService) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		slog.Info("Creating tenant...")
		// Admin check is now handled by middleware

		// Parse JSON request body
		type TenantRequest struct {
			Name string `json:"tenant_name"`
		}

		var tenantReq TenantRequest
		if err := decodeJSONBody(r, &tenantReq); err != nil {
			return err
		}

		if tenantReq.Name == "" {
			return badRequest("missing tenant_name parameter", nil)
		}

		//TODO: Decouple storage and secrets storage
		tenant, err := tenantManagementService.CreateTenant(r.Context(), tenantReq.Name)
		if err != nil {
			return internalServerError("could not create tenant", err)
		}

		body, err := json.Marshal(tenant)
		if err != nil {
			return internalServerError("error encoding JSON response", err)
		}
		WriteHTTPResponse(w, body, http.StatusCreated)
		slog.Info("Tenant created successfully", "tenant", tenant)
		return nil
	}
}

func fetchMissingCameraCCActivityHandler(tenantServiceFactory *service.TenantServiceFactory) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		cameraID, err := parseIDPathValue(r, PathParamCameraID)
		if err != nil {
			return err
		}

		// Parse JSON request body
		type FetchMissingCameraCCActivityRequest struct {
			StartDate     string               `json:"start_date"`
			EndDate       string               `json:"end_date"`
			DetectionType models.DetectionType `json:"detection_type"`
		}

		var fetchReq FetchMissingCameraCCActivityRequest
		if err := decodeJSONBody(r, &fetchReq); err != nil {
			return err
		}

		if fetchReq.StartDate == "" {
			return badRequest("missing start_date parameter", nil)
		}
		if fetchReq.EndDate == "" {
			return badRequest("missing end_date parameter", nil)
		}
		if fetchReq.DetectionType == "" {
			return badRequest("missing detection_type parameter", nil)
		}

		if !fetchReq.DetectionType.IsValid() {
			return badRequest("invalid detection_type", nil)
		}

		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			return err
		}
		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			return internalServerError("could not build tenant service", err)
		}

		startDate, err := civil.ParseDate(fetchReq.StartDate)
		if err != nil {
			return badRequest("Invalid start_date format. Use YYYY-MM-DD", err)
		}

		endDate, err := civil.ParseDate(fetchReq.EndDate)
		if err != nil {
			return badRequest("Invalid end_date format. Use YYYY-MM-DD", err)
		}

		if endDate.DaysSince(startDate) < 0 {
			return badRequest("end_date must be after or equal to start_date", fmt.Errorf("start_date %s, end_date %s", startDate, endDate))
		}

		camera, err := tenantService.GetCameraByID(r.Context(), cameraID)
		if err != nil {
			if errors.Is(err, storage.ErrCameraNotFound) {
				return notFound("camera not found", err)
			}
			return internalServerError("could not fetch camera", err)
		}

		fetchRequest, err := tenantService.BuildUniformActivityFetchParams([]models.Camera{*camera}, startDate, endDate, []models.DetectionType{fetchReq.DetectionType}, models.AllCrossTypes)
		if err != nil {
			return internalServerError("could not request activity data", err)
		}
		err = tenantService.FillMissingCameraCCActivity(r.Context(), fetchRequest)
		if err != nil {
			return internalServerError("could not fetch missing activity data", err)
		}
		if err := WriteHTTPResponseMessage(w, "Missing CC activity fetched successfully", http.StatusOK); err != nil {
			return err
		}
		slog.Info("Missing CC activity fetched successfully", "camera_id", cameraID)
		return nil
	}
}

func healthCheckHandler(w http.ResponseWriter, r *http.Request) error {
	bodyStruct := struct {
		Status  string `json:"status"`
		Service string `json:"service"`
	}{
		Status:  "healthy",
		Service: "footfall-backend",
	}
	body, err := json.Marshal(bodyStruct)
	if err != nil {
		return internalServerError("cannot build healthy status object", err)
	}
	WriteHTTPResponse(w, body, http.StatusOK)
	return nil
}

type InviteUserRequest struct {
	Email string `json:"email"`
}

func sendInitialUserInvite(tenantManagementService *service.TenantManagementService) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			return err
		}
		var inviteReq InviteUserRequest
		if err := decodeJSONBody(r, &inviteReq); err != nil {
			return err
		}

		parsedEmail, err := mail.ParseAddress(inviteReq.Email)
		if err != nil {
			// The parse error can quote part of the address, which is personal data, so it stays out of the logs.
			return badRequest("invalid email format", nil)
		}

		err = tenantManagementService.SendInitialTenantInvite(r.Context(), tenantID, parsedEmail.Address)
		if err != nil {
			//TODO: Specify if this failure was due to an existing invite
			return internalServerError("Failed to create the invitation.", err)
		}
		return WriteHTTPResponseMessage(w, "Invitation created successfully", http.StatusCreated)
	}
}

func revokeInitialUserInvite(tenantManagementService *service.TenantManagementService) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			return err
		}

		err = tenantManagementService.RevokeInitialTenantInvite(r.Context(), tenantID)
		if err != nil {
			//TODO: Specify the error cause/type
			return internalServerError("Failed to revoke the invitation.", err)
		}
		return WriteHTTPResponseMessage(w, "Invitation revoked successfully", http.StatusOK)
	}
}

func createTenantOrgHandler(tenantManagementService *service.TenantManagementService) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			return err
		}
		userAuthInfo, err := GetUserAuthInformationFromRequestContext(r)
		if err != nil {
			return err
		}

		clerkOrgID, err := tenantManagementService.CreateClerkOrganizationForTenant(r.Context(), tenantID, userAuthInfo.ClerkUserID)
		if err != nil {
			return internalServerError("Failed to create the organization.", err)
		}
		resp := map[string]string{
			"message":      "Organization created successfully",
			"clerk_org_id": clerkOrgID,
		}
		body, err := json.Marshal(resp)
		if err != nil {
			return internalServerError("Failed to encode response.", err)
		}
		WriteHTTPResponse(w, body, http.StatusCreated)
		return nil
	}
}

func getCamerasStatusHandler(tenantServiceFactory *service.TenantServiceFactory) routeHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		tenantID, err := GetTenantIDFromRequestContext(r)
		if err != nil {
			return err
		}
		tenantService, err := tenantServiceFactory.ForTenant(tenantID)
		if err != nil {
			return internalServerError("could not build tenant service", err)
		}

		cameraStatuses := tenantService.GetAllCamerasStatus()
		body, err := json.Marshal(cameraStatuses)
		if err != nil {
			return internalServerError("could not parse camera status", err)
		}

		WriteHTTPResponse(w, body, http.StatusOK)
		return nil
	}
}

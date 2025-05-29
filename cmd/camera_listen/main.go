package main

import (
	"encoding/json"
	"go-listen/internal/activitymanager"
	"go-listen/internal/auth"
	"go-listen/internal/camerahandler"
	"go-listen/internal/devutils"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/storage"
	"go-listen/internal/tenantmanager"
	"log"
	"net/http"
	"os"
	"strings"

	"cloud.google.com/go/civil"
	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/user"
)

// TODO: Remove
var StartDate = civil.Date{Year: 2025, Month: 04, Day: 11}

// var EndDate = civil.Date{Year: 2024, Month: 11, Day: 11}
var EndDate = civil.Date{Year: 2025, Month: 05, Day: 11}

func main() {
	auth.Initialize()

	mainSchemaName := "public"

	storage, err := storage.NewStorage(mainSchemaName)
	if err != nil {
		log.Panicf("Error on connect to DB. Code: %v", err)
	}

	//TODO: Remove
	devutils.RemoveBaseSchema(storage, mainSchemaName)
	devutils.CreateBaseSchema(storage, mainSchemaName)
	storage.MigrateBaseSchema()
	//TODO: Remove
	devutils.RemoveAllTenantSchemas(storage)
	devutils.SeedTenants(storage, storage.SecretsStorage)

	//TODO:Remove
	tenants, err := storage.GetAllTenants()
	if err != nil {
		log.Panicf("Error on get all tenant ids. Code: %v", err)
	}
	log.Printf("Tenants: %v", tenants)
	//TODO:Remove
	for _, tenant := range tenants {
		id := tenant.ID
		_, err := storage.AddTenantConnection(id.String())
		if err != nil {
			log.Println("WARNING: Error on add tenant connection. Code: %v", err)
			continue
		}
	}
	deviceCommunicator := rssdkwrapper.SDKWrapper{}
	if err := deviceCommunicator.Init(); err != nil {
		//TODO: Handle this panic
		log.Panicf("Error on init SDK. Code: %v", err)
	}

	tenantConnections := storage.GetAllTenantConnections()
	for _, tenantConnection := range tenantConnections {
		cameras, err := tenantConnection.GetAllCameras()
		if err != nil {
			log.Panicf("Error on get all cameras. Code: %v", err)
		}

		for _, camera := range cameras {
			log.Printf("Camera: %v", camera)
			cameraHandler := camerahandler.NewCameraHandler(camera, &deviceCommunicator)
			activitymanager := activitymanager.NewActivityManager(tenantConnection, storage.SecretsStorage)
			//TODO: Also fetch other types of crossing
			activitymanager.FetchMissingCCActivity(*cameraHandler, StartDate, EndDate, "Person")
		}

	}
	if err := deviceCommunicator.Uninit(); err != nil {
		log.Println("Error on uninit SDK. Code: %v", err)
	}
	corsMiddleware := createCORSMiddleware()
	mux := http.NewServeMux()
	protectedHandler := getActivityDataHandler(storage)
	mux.Handle(
		"GET /daily_cross_counts",
		corsMiddleware(auth.WithHeaderAuthorization()(protectedHandler)),
	)
	mux.Handle(
		"GET /get_tenant",
		corsMiddleware(auth.WithHeaderAuthorization()(getTenantByClerkIdHandler(storage))),
	)

	mux.Handle(
		"GET /get_all_tenants",
		corsMiddleware(auth.WithHeaderAuthorization()(getAllTenantsHandler(storage))),
	)

	mux.Handle(
		"POST /create_tenant",
		corsMiddleware(auth.WithHeaderAuthorization()(createTenantHandler(storage))),
	)

	log.Println("Listening on port 3001")
	http.ListenAndServe(":3001", mux)
}

func createCORSMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			allowedOrigins := getAllowedOrigins()
			origin := r.Header.Get("Origin")
			if origin != "" {
				for _, allowedOrigin := range allowedOrigins {
					if origin == allowedOrigin {
						w.Header().Set("Access-Control-Allow-Origin", origin)
						break
					}
				}
			}

			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

			if r.Method == "OPTIONS" {
				w.WriteHeader(http.StatusOK)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func getAllowedOrigins() []string {
	allowedOriginsEnv := os.Getenv("ALLOWED_ORIGINS")
	if allowedOriginsEnv == "" {
		return []string{}
	}

	return strings.Split(allowedOriginsEnv, ",")
}

func getActivityDataHandler(storage *storage.Storage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := clerk.SessionClaimsFromContext(r.Context())
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"access": "unauthorized"}`))
			return
		}

		usr, err := user.Get(r.Context(), claims.Subject)

		if err != nil || usr == nil {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"access": "unauthorized"}`))
			return
		}
		tenantId := r.URL.Query().Get("tenant_id")
		if tenantId == "" {
			http.Error(w, "Error fetching data", http.StatusInternalServerError)
			return
		}

		userHasAccess, err := auth.CheckUserAccessToTenant(storage, usr.ID, tenantId)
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
				CrossType:         dailyCrossCount.CrossType,
				DetectionType:     dailyCrossCount.DetectionType,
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

func getTenantByClerkIdHandler(storage *storage.Storage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := clerk.SessionClaimsFromContext(r.Context())
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error": "unauthorized"}`))
			return
		}

		usr, err := user.Get(r.Context(), claims.Subject)
		if err != nil || usr == nil {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error": "unauthorized"}`))
			return
		}

		clerkOrgID := r.URL.Query().Get("clerk_org_id")
		if clerkOrgID == "" {
			http.Error(w, `{"error": "missing clerk_org_id parameter"}`, http.StatusBadRequest)
			return
		}

		userHasAccess, err := auth.CheckUserAccessToClerkOrganization(clerkOrgID, usr.ID)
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

func getAllTenantsHandler(storage *storage.Storage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := clerk.SessionClaimsFromContext(r.Context())
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error": "unauthorized"}`))
			return
		}

		usr, err := user.Get(r.Context(), claims.Subject)
		if err != nil || usr == nil {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error": "unauthorized"}`))
			return
		}

		isSystemAdmin, err := auth.CheckIfUserIsSystemAdmin(usr.ID)
		if err != nil {
			log.Println("Error checking if user is system admin: ", err)
			http.Error(w, `{"error": "error checking system admin status"}`, http.StatusInternalServerError)
			return
		}
		if !isSystemAdmin {
			http.Error(w, `{"error": "user not authorized to access all tenants"}`, http.StatusForbidden)
			return
		}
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
		claims, ok := clerk.SessionClaimsFromContext(r.Context())
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error": "unauthorized"}`))
			return
		}

		usr, err := user.Get(r.Context(), claims.Subject)
		if err != nil || usr == nil {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error": "unauthorized"}`))
			return
		}
		isSystemAdmin, err := auth.CheckIfUserIsSystemAdmin(usr.ID)
		if err != nil {
			log.Println("Error checking if user is system admin: ", err)
			http.Error(w, `{"error": "error checking system admin status"}`, http.StatusInternalServerError)
			return
		}
		if !isSystemAdmin {
			http.Error(w, `{"error": "user not authorized to create tenants"}`, http.StatusForbidden)
			return
		}
		tenantName := r.URL.Query().Get("tenant_name")
		if tenantName == "" {
			http.Error(w, `{"error": "missing tenant_name parameter"}`, http.StatusBadRequest)
			return
		}

		tenant, err := tenantmanager.InitializeTenant(tenantName, storage)
		if err != nil {
			log.Println("Error creating tenant: ", err)
			http.Error(w, `{"error": "could not create tenant"}`, http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		jsonEncoder := json.NewEncoder(w)
		if err := jsonEncoder.Encode(tenant); err != nil {
			log.Println("Error encoding JSON response: ", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
		log.Printf("Tenant created successfully: %v", tenant)
	}
}

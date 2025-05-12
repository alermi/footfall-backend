package main

import (
	"encoding/json"
	"go-listen/internal/activitymanager"
	"go-listen/internal/camerahandler"
	"go-listen/internal/devutils"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/storage"
	"log"
	"net/http"
	"os"

	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"

	"cloud.google.com/go/civil"
	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/user"
)

// TODO: Remove
var StartDate = civil.Date{Year: 2024, Month: 11, Day: 9}
var EndDate = civil.Date{Year: 2024, Month: 11, Day: 11}

func main() {

	storage, err := storage.NewStorage()
	if err != nil {
		log.Panicf("Error on connect to DB. Code: %v", err)
	}

	//TODO: Remove
	storage.MigrateDB()
	//TODO:Remove
	devutils.Seed(storage)

	deviceCommunicator := rssdkwrapper.SDKWrapper{}
	if err := deviceCommunicator.Init(); err != nil {
		//TODO: Handle this panic
		log.Panicf("Error on init SDK. Code: %v", err)
	}

	cameras, err := storage.GetAllCameras()
	if err != nil {
		log.Panicf("Error on get all cameras. Code: %v", err)
	}

	for _, camera := range cameras {
		log.Printf("Camera: %v", camera)
		cameraHandler := camerahandler.NewCameraHandler(camera, &deviceCommunicator)
		activitymanager := activitymanager.NewActivityManager(storage)
		//TODO: Also fetch other types of crossing
		activitymanager.FetchMissingCCActivity(*cameraHandler, StartDate, EndDate, "Person")
	}

	// TODO: Find out how to defer this until all the fetch calls are complete
	if err := deviceCommunicator.Uninit(); err != nil {
		log.Panicf("Error on uninit SDK. Code: %v", err)
	}
	clerkSecretKey, _ := os.LookupEnv("CLERK_SECRET_KEY")

	clerk.SetKey(clerkSecretKey)

	mux := http.NewServeMux()
	protectedHandler := getProtectedRouteHandler(storage)
	mux.Handle(
		"GET /daily_cross_counts",
		clerkhttp.WithHeaderAuthorization()(protectedHandler),
	)

	log.Println("Listening on port 3000")
	http.ListenAndServe(":3000", mux)
}

func getProtectedRouteHandler(storage *storage.Storage) http.HandlerFunc {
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
		orgMemberships, err := user.ListOrganizationMemberships(r.Context(), usr.ID, &user.ListOrganizationMembershipsParams{})
		if err != nil {
			//TODO: handle the error
			log.Println("Error fetching organization memberships: ", err)
			return
		}

		if orgMemberships.TotalCount == 0 {
			log.Println("User is not a member of any organizations")
			return
		}

		if orgMemberships.TotalCount > 1 {
			log.Println("User is a member of multiple organizations. Picking the first one.")
			//TODO: Handle this case better
		}

		orgMembership := orgMemberships.OrganizationMemberships[0]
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

		dailyCrossCounts, err := storage.GetOrgCameraDailyCrossCountsInRange(orgMembership.Organization.ID, queryStartDate, queryEndDate)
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

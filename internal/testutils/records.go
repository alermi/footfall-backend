package testutils

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/storage"
)

// TenantTxRunner is an interface rather than *storage.TenantStore because the service tests hold
// their store through the service package's own interface type.
type TenantTxRunner interface {
	WithTenantTx(ctx context.Context, tenantID uuid.UUID, fn func(tx storage.TenantTx) error) error
}

func InsertCameras(t *testing.T, store TenantTxRunner, tenantID uuid.UUID, cameraIDs []uint) {
	t.Helper()
	runTenantTx(t, store, tenantID, "insert the test cameras", func(tx storage.TenantTx) error {
		for _, cameraID := range cameraIDs {
			camera := models.Camera{
				ID: cameraID,
				// Camera.BeforeCreate rejects an empty p2p_id, and the column is unique.
				CameraConnectionConfig: models.CameraConnectionConfig{P2PID: fmt.Sprintf("test-p2p-%d", cameraID)},
			}
			if err := tx.Gorm().Create(&camera).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// InsertGroupings takes the names from the test, so a test that checks a grouping's name shows the
// value it expects.
func InsertGroupings(t *testing.T, store TenantTxRunner, tenantID uuid.UUID, namesByID map[uint]string) {
	t.Helper()
	runTenantTx(t, store, tenantID, "insert the test groupings", func(tx storage.TenantTx) error {
		for groupingID, name := range namesByID {
			grouping := models.CameraGrouping{ID: groupingID, Name: name}
			if err := tx.Gorm().Create(&grouping).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// LinkCameras writes the join rows directly rather than through AddCameraToGrouping, so a test can
// set up links that AddCameraToGrouping would refuse, such as links to rows it soft-deletes next.
func LinkCameras(t *testing.T, store TenantTxRunner, tenantID uuid.UUID, groupingIDsByCameraID map[uint][]uint) {
	t.Helper()
	runTenantTx(t, store, tenantID, "link the test cameras to their groupings", func(tx storage.TenantTx) error {
		for cameraID, groupingIDs := range groupingIDsByCameraID {
			for _, groupingID := range groupingIDs {
				link := models.CameraCameraGrouping{CameraID: cameraID, CameraGroupingID: groupingID}
				if err := tx.Gorm().Create(&link).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func InsertDailyCrossCounts(t *testing.T, store TenantTxRunner, tenantID uuid.UUID, counts []models.CameraDailyCrossCount) {
	t.Helper()
	runTenantTx(t, store, tenantID, "insert the test counts", func(tx storage.TenantTx) error {
		return tx.Gorm().Create(&counts).Error
	})
}

// SoftDeleteCameras and SoftDeleteGroupings fail the test when a row is missing, so a soft-deleted
// case can't quietly turn into an unknown-ID case.
func SoftDeleteCameras(t *testing.T, store TenantTxRunner, tenantID uuid.UUID, cameraIDs []uint) {
	t.Helper()
	runTenantTx(t, store, tenantID, "soft-delete the test cameras", func(tx storage.TenantTx) error {
		for _, cameraID := range cameraIDs {
			result := tx.Gorm().Delete(&models.Camera{ID: cameraID})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return fmt.Errorf("camera %d was not soft-deleted", cameraID)
			}
		}
		return nil
	})
}

func SoftDeleteGroupings(t *testing.T, store TenantTxRunner, tenantID uuid.UUID, groupingIDs []uint) {
	t.Helper()
	runTenantTx(t, store, tenantID, "soft-delete the test groupings", func(tx storage.TenantTx) error {
		for _, groupingID := range groupingIDs {
			result := tx.Gorm().Delete(&models.CameraGrouping{ID: groupingID})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return fmt.Errorf("grouping %d was not soft-deleted", groupingID)
			}
		}
		return nil
	})
}

func runTenantTx(t *testing.T, store TenantTxRunner, tenantID uuid.UUID, action string, fn func(tx storage.TenantTx) error) {
	t.Helper()
	if err := store.WithTenantTx(t.Context(), tenantID, fn); err != nil {
		t.Fatalf("Failed to %s: %v", action, err)
	}
}

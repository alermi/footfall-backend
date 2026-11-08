package scheduler

import (
	"context"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/service"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

func logOpenFDs(label string) {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		slog.Warn("Failed to read FD count", "error", err)
		return
	}

	// Categorize FDs by type
	sockets := 0
	pipes := 0
	files := 0
	other := 0

	for _, entry := range entries {
		linkPath := "/proc/self/fd/" + entry.Name()
		target, err := os.Readlink(linkPath)
		if err != nil {
			other++
			continue
		}

		switch {
		case strings.HasPrefix(target, "socket:"):
			sockets++
		case strings.HasPrefix(target, "pipe:"):
			pipes++
		case strings.HasPrefix(target, "/"):
			files++
		default:
			other++
		}
	}

	slog.Info("Open file descriptors",
		"label", label,
		"total", len(entries),
		"sockets", sockets,
		"pipes", pipes,
		"files", files,
		"other", other,
	)
}

func fetchAllTenantsCCActivity(ctx context.Context, tenantManagementService *service.TenantManagementService, tenantServiceFactory *service.TenantServiceFactory) {
	allTenants, err := tenantManagementService.GetAllTenants(ctx)
	if err != nil {
		slog.Error("Error while fetching tenants. Quitting fetch", "error", err)
		return
	}

	var wg sync.WaitGroup
	for _, currTenant := range allTenants {
		wg.Add(1)
		go func(tenant models.Tenant) {
			defer wg.Done()
			tenantService, err := tenantServiceFactory.ForTenant(tenant.ID)
			if err != nil {
				slog.Error("Error while fetching tenant service for tenant", "tenantID", tenant.ID, "error", err)
				return
			}
			err = tenantService.FetchAllMissingCCData(ctx)
			if err != nil {
				slog.Warn("Error while fetching CC data for tenant", "tenantID", tenant.ID, "error", err)
			}
		}(currTenant)
	}
	wg.Wait()
}

func StartDataFetchSchedule(ctx context.Context, tenantManagementService *service.TenantManagementService, tenantServiceFactory *service.TenantServiceFactory) {
	scheduledInterval := 10 * time.Minute
	ticker := time.NewTicker(scheduledInterval)
	defer ticker.Stop()

	for {
		logOpenFDs("before_fetch")
		fetchTimeoutContext, cancel := context.WithTimeout(ctx, scheduledInterval)
		fetchAllTenantsCCActivity(fetchTimeoutContext, tenantManagementService, tenantServiceFactory)
		cancel()
		logOpenFDs("after_fetch")
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			continue
		}
	}
}

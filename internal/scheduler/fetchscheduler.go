package scheduler

import (
	"context"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/service"
	"log/slog"
	"sync"
	"time"
)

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
		fetchTimeoutContext, cancel := context.WithTimeout(ctx, scheduledInterval)
		fetchAllTenantsCCActivity(fetchTimeoutContext, tenantManagementService, tenantServiceFactory)
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			continue
		}
	}
}

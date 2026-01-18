package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"
	"github.com/clerk/clerk-sdk-go/v2/invitation"
	"github.com/clerk/clerk-sdk-go/v2/organization"
	"github.com/google/uuid"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/user"
)

const (
	canCreateOrgForTenantKey = "canCreateOrgForTenant"
	tenantIDKey              = "tenantID"
)

// AuthService defines the interface for authentication and authorization operations
type AuthService interface {
	WithHeaderAuthorization() func(http.Handler) http.Handler
	BuildUserAuthInformationFromRequest(ctx context.Context, r *http.Request) (*UserAuthInformation, error)
	SendOrgCreationInvite(ctx context.Context, emailAddress string, tenantID uuid.UUID) (string, error)
	RevokeInvite(ctx context.Context, invitationID string) error
	AttachTenantIDToClerkOrg(ctx context.Context, clerkOrgID string, tenantID uuid.UUID) error
	ClearTenantIDFromClerkOrg(ctx context.Context, clerkOrgID string) error
}
type OrgCreationInvitePublicMetadata struct {
	CanCreateOrgForTenant string `json:"canCreateOrgForTenant,omitempty"`
}

type ClerkOrgPublicMetadata struct {
	TenantID *string `json:"tenantID"` // Should stay a string pointer so that it can be omitted on clear
}

type UserPublicMetadata struct {
	CanCreateOrgForTenant *string `json:"canCreateOrgForTenant"`
}

type UserAuthInformation struct {
	ClerkUserID          string
	IsSystemAdmin        bool
	ClerkOrganizationIDs []string
	PublicMetadata       UserPublicMetadata
}
type ClerkAuthService struct {
	systemAdminOrganizationID string
}

var _ AuthService = (*ClerkAuthService)(nil)

type AuthServiceConfig struct {
	SystemAdminOrganizationID string
	ClerkSecretKey            string
}

func NewClerkAuthService(config AuthServiceConfig) (*ClerkAuthService, error) {
	if config.ClerkSecretKey == "" || config.SystemAdminOrganizationID == "" {
		return nil, errors.New("incomplete auth config")
	}
	clerk.SetKey(config.ClerkSecretKey)

	clerkAuthService := &ClerkAuthService{
		systemAdminOrganizationID: config.SystemAdminOrganizationID,
	}

	return clerkAuthService, nil

}

func (c *ClerkAuthService) WithHeaderAuthorization() func(http.Handler) http.Handler {
	return clerkhttp.WithHeaderAuthorization()
}

func getClerkUserFromRequest(r *http.Request) (*clerk.User, error) {
	claims, ok := clerk.SessionClaimsFromContext(r.Context())
	if !ok {
		return nil, errors.New("unauthorized")
	}

	usr, err := user.Get(r.Context(), claims.Subject)
	if err != nil || usr == nil {
		return nil, errors.New("unauthorized")
	}
	return usr, nil
}
func (c *ClerkAuthService) BuildUserAuthInformationFromRequest(ctx context.Context, r *http.Request) (*UserAuthInformation, error) {
	usr, err := getClerkUserFromRequest(r)
	if err != nil {
		slog.Error("Error getting user from request", "error", err)
		return nil, err
	}
	slog.Debug("Processing authentication for user ID", "user_id", usr.ID)
	organizationIDs, err := getUserOrganizationIDs(ctx, usr.ID)
	if err != nil {
		slog.Error("Error getting organization IDs for user", "user_id", usr.ID, "error", err)
		return nil, err
	}
	isSysAdmin := checkIfUserIsSystemAdmin(organizationIDs, c.systemAdminOrganizationID)
	return &UserAuthInformation{ClerkUserID: usr.ID, IsSystemAdmin: isSysAdmin, ClerkOrganizationIDs: organizationIDs}, nil
}

func (c *ClerkAuthService) setTenantIDOfClerkOrg(ctx context.Context, clerkOrgID string, tenantID uuid.UUID) error {
	if clerkOrgID == "" {
		return errors.New("clerkOrgID cannot be empty")
	}

	metadata := ClerkOrgPublicMetadata{}

	if tenantID != uuid.Nil {
		tenantIDString := tenantID.String()
		metadata.TenantID = &tenantIDString
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("failed to marshal metadata: %w", err)
	}

	// Update Clerk organization metadata
	params := &organization.UpdateMetadataParams{
		PublicMetadata: (*json.RawMessage)(&metadataJSON),
	}
	_, err = organization.UpdateMetadata(ctx, clerkOrgID, params)
	if err != nil {
		slog.Error("Failed to update Clerk organization metadata", "clerkOrgID", clerkOrgID, "tenantID", tenantID, "error", err)
		return err
	}

	slog.Info("Successfully updated Clerk organization metadata", "clerkOrgID", clerkOrgID, "tenantID", tenantID)
	return nil
}

func (c *ClerkAuthService) AttachTenantIDToClerkOrg(ctx context.Context, clerkOrgID string, tenantID uuid.UUID) error {
	if tenantID == uuid.Nil {
		return errors.New("tenantID cannot be nil when attaching tenant to clerk org")
	}
	return c.setTenantIDOfClerkOrg(ctx, clerkOrgID, tenantID)
}

func (c *ClerkAuthService) ClearTenantIDFromClerkOrg(ctx context.Context, clerkOrgID string) error {
	return c.setTenantIDOfClerkOrg(ctx, clerkOrgID, uuid.Nil)
}

func (c *ClerkAuthService) SendOrgCreationInvite(ctx context.Context, emailAddress string, tenantID uuid.UUID) (string, error) {
	if tenantID == uuid.Nil {
		return "", errors.New("tenantID cannot be nil when sending org creation invite")
	}
	if emailAddress == "" {
		return "", errors.New("emailAddress cannot be empty when sending org creation invite")
	}
	metadata := OrgCreationInvitePublicMetadata{CanCreateOrgForTenant: tenantID.String()}
	metadataBytes, err := json.Marshal(metadata)
	if err != nil {
		return "", fmt.Errorf("error marshaling metadata: %w", err)
	}
	rawMessage := json.RawMessage(metadataBytes)

	inv, err := invitation.Create(ctx, &invitation.CreateParams{
		EmailAddress:   emailAddress,
		PublicMetadata: &rawMessage,
	})
	if err != nil {
		return "", fmt.Errorf("error creating user invitation: %w", err)
	}
	return inv.ID, nil
}

func (c *ClerkAuthService) RevokeInvite(ctx context.Context, invitationID string) error {
	_, err := invitation.Revoke(ctx, invitationID)
	if err != nil {
		return fmt.Errorf("error revoking user invitation: %w", err)
	}
	return nil
}
func getUserOrganizationIDs(ctx context.Context, userID string) ([]string, error) {
	slog.Debug("Fetching organization memberships for user", "user_id", userID)
	memberships, err := user.ListOrganizationMemberships(ctx, userID, &user.ListOrganizationMembershipsParams{})
	if err != nil {
		slog.Error("Error getting organization IDs for user", "user_id", userID, "error", err)
		return nil, err
	}

	organizationIDs := make([]string, len(memberships.OrganizationMemberships))
	for i, membership := range memberships.OrganizationMemberships {
		organizationIDs[i] = membership.Organization.ID
	}
	slog.Debug("Found organization memberships for user", "count", len(organizationIDs), "user_id", userID, "org_ids", organizationIDs)
	return organizationIDs, nil
}

func checkIfUserIsSystemAdmin(userOrganizationIDs []string, systemAdminOrganizationID string) bool {
	return checkIfUserIsMemberOfOrganization(userOrganizationIDs, systemAdminOrganizationID)
}

func checkIfUserIsMemberOfOrganization(userOrganizationIDs []string, organizationID string) bool {
	for _, userOrganizationID := range userOrganizationIDs {
		if userOrganizationID == organizationID {
			return true
		}
	}
	return false
}

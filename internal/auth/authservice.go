package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/clerk/clerk-sdk-go/v2"
	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"
	"github.com/clerk/clerk-sdk-go/v2/invitation"
	"github.com/clerk/clerk-sdk-go/v2/organization"
	"github.com/clerk/clerk-sdk-go/v2/user"
	"github.com/google/uuid"
)

// ErrUnauthenticated means the request has no valid session or its user no longer exists. Any other error from loading
// the user means the load itself failed, which says nothing about the caller.
var ErrUnauthenticated = errors.New("unauthenticated")

var (
	ErrEmailAlreadyRegistered = errors.New("email address already has an account")
	ErrEmailAlreadyInvited    = errors.New("email address already has a pending invitation")
)

// Service defines the interface for authentication and authorization operations
type Service interface {
	WithHeaderAuthorization(failureHandler http.Handler) func(http.Handler) http.Handler
	BuildUserAuthInformationFromRequestContext(ctx context.Context) (*UserAuthInformation, error)
	SendOrgCreationInvite(ctx context.Context, emailAddress string, tenantID uuid.UUID) (string, error)
	RevokeInvite(ctx context.Context, invitationID string) error
	AttachTenantIDToClerkOrg(ctx context.Context, clerkOrgID string, tenantID uuid.UUID) error
	ClearTenantIDFromClerkOrg(ctx context.Context, clerkOrgID string) error
	CreateClerkOrganization(ctx context.Context, creatorID string, tenantID uuid.UUID, orgName string) (string, error)
	DeleteClerkOrganization(ctx context.Context, clerkOrgID string) error
	ClearUserCreateOrgPermission(ctx context.Context) error
}
type OrgCreationInvitePublicMetadata struct {
	CanCreateOrgForTenant string `json:"canCreateOrgForTenant,omitempty"`
}

type ClerkOrgPublicMetadata struct {
	TenantID *string `json:"tenantID"` // Keep pointer so nil marshals to JSON null for clearing in Clerk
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
type ClerkService struct {
	systemAdminOrganizationID string
	inviteRedirectURL         string
}

var _ Service = (*ClerkService)(nil)

type ServiceConfig struct {
	SystemAdminOrganizationID string
	ClerkSecretKey            string
	InviteRedirectURL         string
}

func NewClerkService(config ServiceConfig) (*ClerkService, error) {
	if config.ClerkSecretKey == "" || config.SystemAdminOrganizationID == "" {
		return nil, errors.New("incomplete auth config")
	}
	clerk.SetKey(config.ClerkSecretKey)

	clerkAuthService := &ClerkService{
		systemAdminOrganizationID: config.SystemAdminOrganizationID,
		inviteRedirectURL:         config.InviteRedirectURL,
	}

	return clerkAuthService, nil

}

func (c *ClerkService) WithHeaderAuthorization(failureHandler http.Handler) func(http.Handler) http.Handler {
	return clerkhttp.WithHeaderAuthorization(clerkhttp.AuthorizationFailureHandler(failureHandler))
}

func (c *ClerkService) clerkUserFromRequestContext(ctx context.Context) (*clerk.User, error) {
	claims, ok := clerk.SessionClaimsFromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("%w: no session claims in the request context", ErrUnauthenticated)
	}

	usr, err := user.Get(ctx, claims.Subject)
	if err != nil {
		var clerkErr *clerk.APIErrorResponse
		if errors.As(err, &clerkErr) && clerkErr.HTTPStatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("%w: user doesn't exist in Clerk: %w", ErrUnauthenticated, err)
		}
		return nil, fmt.Errorf("error getting user from Clerk: %w", err)
	}
	return usr, nil
}
func (c *ClerkService) BuildUserAuthInformationFromRequestContext(ctx context.Context) (*UserAuthInformation, error) {
	usr, err := c.clerkUserFromRequestContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("error getting user from request: %w", err)
	}
	slog.Debug("Processing authentication for user ID", "user_id", usr.ID)
	organizationIDs, err := userOrganizationIDs(ctx, usr.ID)
	if err != nil {
		return nil, fmt.Errorf("error getting organization IDs for user: %w", err)
	}
	userPublicMetadata := UserPublicMetadata{}
	if len(usr.PublicMetadata) > 0 {
		if err := json.Unmarshal(usr.PublicMetadata, &userPublicMetadata); err != nil {
			slog.Error("Error unmarshaling user public metadata", "user_id", usr.ID, "error", err)
			return nil, err
		}
	}
	isSysAdmin := checkIfUserIsSystemAdmin(organizationIDs, c.systemAdminOrganizationID)
	return &UserAuthInformation{ClerkUserID: usr.ID, IsSystemAdmin: isSysAdmin, ClerkOrganizationIDs: organizationIDs, PublicMetadata: userPublicMetadata}, nil
}

func (c *ClerkService) setTenantIDOfClerkOrg(ctx context.Context, clerkOrgID string, tenantID uuid.UUID) error {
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

func (c *ClerkService) AttachTenantIDToClerkOrg(ctx context.Context, clerkOrgID string, tenantID uuid.UUID) error {
	if tenantID == uuid.Nil {
		return errors.New("tenantID cannot be nil when attaching tenant to clerk org")
	}
	return c.setTenantIDOfClerkOrg(ctx, clerkOrgID, tenantID)
}

func (c *ClerkService) ClearTenantIDFromClerkOrg(ctx context.Context, clerkOrgID string) error {
	return c.setTenantIDOfClerkOrg(ctx, clerkOrgID, uuid.Nil)
}

func (c *ClerkService) SendOrgCreationInvite(ctx context.Context, emailAddress string, tenantID uuid.UUID) (string, error) {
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

	//TODO: Handle what happens when this expires. Make sure revoke still works or find a workaround to keep db consistent
	params := &invitation.CreateParams{
		EmailAddress:   emailAddress,
		PublicMetadata: &rawMessage,
	}
	if c.inviteRedirectURL != "" {
		params.RedirectURL = &c.inviteRedirectURL
	}

	inv, err := invitation.Create(ctx, params)
	if err != nil {
		// These two leave out Clerk's error, because its text can quote the address, which must stay out of the logs.
		if hasClerkErrorCode(err, "form_identifier_exists") {
			return "", ErrEmailAlreadyRegistered
		}
		if hasClerkErrorCode(err, "duplicate_record") {
			return "", ErrEmailAlreadyInvited
		}
		return "", fmt.Errorf("error creating user invitation: %w", err)
	}
	return inv.ID, nil
}

func hasClerkErrorCode(err error, code string) bool {
	var clerkErr *clerk.APIErrorResponse
	return errors.As(err, &clerkErr) && slices.ContainsFunc(clerkErr.Errors, func(e clerk.Error) bool { return e.Code == code })
}

func (c *ClerkService) RevokeInvite(ctx context.Context, invitationID string) error {
	if invitationID == "" {
		return errors.New("invitationID cannot be empty when revoking invite")
	}
	_, err := invitation.Revoke(ctx, invitationID)
	if err != nil {
		return fmt.Errorf("error revoking user invitation: %w", err)
	}
	return nil
}
func userOrganizationIDs(ctx context.Context, userID string) ([]string, error) {
	slog.Debug("Fetching organization memberships for user", "user_id", userID)
	memberships, err := user.ListOrganizationMemberships(ctx, userID, &user.ListOrganizationMembershipsParams{})
	if err != nil {
		return nil, fmt.Errorf("error getting list of organization memberships for user: %w", err)
	}

	organizationIDs := make([]string, len(memberships.OrganizationMemberships))
	for i, membership := range memberships.OrganizationMemberships {
		organizationIDs[i] = membership.Organization.ID
	}
	slog.Debug("Found organization memberships for user", "count", len(organizationIDs), "user_id", userID, "org_ids", organizationIDs)
	return organizationIDs, nil
}

func checkIfUserIsSystemAdmin(orgIDs []string, systemAdminOrganizationID string) bool {
	return checkIfUserIsMemberOfOrganization(orgIDs, systemAdminOrganizationID)
}

func checkIfUserIsMemberOfOrganization(orgIDs []string, organizationID string) bool {
	for _, userOrganizationID := range orgIDs {
		if userOrganizationID == organizationID {
			return true
		}
	}
	return false
}

func (c *ClerkService) ClearUserCreateOrgPermission(ctx context.Context) error {
	//This re-fetches the user from clerk using the user id in context. The metadata should be up to date
	clerkUser, err := c.clerkUserFromRequestContext(ctx)
	if err != nil {
		return err
	}

	var userPublicMetadata UserPublicMetadata
	if len(clerkUser.PublicMetadata) > 0 {
		err = json.Unmarshal(clerkUser.PublicMetadata, &userPublicMetadata)
		if err != nil {
			return err
		}
	}

	if userPublicMetadata.CanCreateOrgForTenant == nil {
		slog.Warn("Tried to clear user create org permission for user with nil canCreateOrgForTenant metadata", "user_id", clerkUser.ID)
		return nil
	}

	userPublicMetadata.CanCreateOrgForTenant = nil
	metadataBytes, err := json.Marshal(userPublicMetadata)
	if err != nil {
		return err
	}
	rawMessage := json.RawMessage(metadataBytes)
	_, err = user.Update(ctx, clerkUser.ID, &user.UpdateParams{
		PublicMetadata: &rawMessage,
	})
	if err != nil {
		return err
	}
	return nil
}

func (c *ClerkService) CreateClerkOrganization(ctx context.Context, creatorID string, tenantID uuid.UUID, orgName string) (string, error) {
	if tenantID == uuid.Nil {
		return "", fmt.Errorf("tenant ID is nil")
	}
	if orgName == "" {
		return "", fmt.Errorf("organization name is empty")
	}
	if creatorID == "" {
		return "", fmt.Errorf("creator ID is empty")
	}
	tenantIDString := tenantID.String()
	metadata := ClerkOrgPublicMetadata{TenantID: &tenantIDString}
	metadataBytes, err := json.Marshal(metadata)
	if err != nil {
		return "", err
	}
	rawMessage := json.RawMessage(metadataBytes)
	clerkOrg, err := organization.Create(ctx, &organization.CreateParams{
		Name:           &orgName,
		PublicMetadata: &rawMessage,
		CreatedBy:      &creatorID,
	})
	if err != nil {
		return "", err
	}
	return clerkOrg.ID, nil
}

func (c *ClerkService) DeleteClerkOrganization(ctx context.Context, clerkOrgID string) error {
	if clerkOrgID == "" {
		return fmt.Errorf("clerk organization ID is empty")
	}
	_, err := organization.Delete(ctx, clerkOrgID)
	if err != nil {
		return err
	}
	return nil
}

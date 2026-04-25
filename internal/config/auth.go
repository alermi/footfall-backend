package config

import (
	"fmt"
	"net/url"
)

type AuthConfig struct {
	ClerkSecretKey            string
	SystemAdminOrganizationID string
	InviteRedirectURL         string
}

func LoadAuthConfig() (AuthConfig, error) {
	key, err := getEnv("CLERK_SECRET_KEY")
	if err != nil {
		return AuthConfig{}, err
	}
	orgId, err := getEnv("SYSTEM_ADMIN_ORG_ID")
	if err != nil {
		return AuthConfig{}, err
	}
	inviteRedirectURL := getEnvOptional("CLERK_INVITE_REDIRECT_URL", "")

	if inviteRedirectURL != "" {
		url, err := url.Parse(inviteRedirectURL)
		if err != nil || url.Host == "" || url.Scheme == "" {
			return AuthConfig{}, fmt.Errorf("CLERK_INVITE_REDIRECT_URL must be an absolute URL")
		}

	}
	return AuthConfig{
		ClerkSecretKey:            key,
		SystemAdminOrganizationID: orgId,
		InviteRedirectURL:         inviteRedirectURL,
	}, nil
}

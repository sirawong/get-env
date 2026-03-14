package providers

import "context"

// Provider defines the interface that every cloud provider must implement.
type Provider interface {
	// Name returns the provider name (e.g., "gcp", "azure")
	Name() string

	// CheckAuth verifies if the user is authenticated and returns a helpful error if not.
	CheckAuth(ctx context.Context) error

	// SelectProject prompts the user to select a project (GCP) or subscription (Azure).
	SelectProject(ctx context.Context) (string, error)

	// SelectRegion prompts the user to select a region (GCP) or resource group (Azure).
	SelectRegion(ctx context.Context, project string) (string, error)

	// SelectService prompts the user to select the specific service (Cloud Run / Container App).
	SelectService(ctx context.Context, project, region string) (string, error)

	// GetEnvVars fetches the environment variables and secrets for the given service.
	// Returns:
	// - envs: standard environment variables
	// - secrets: secret values
	// - err: any error occurred
	GetEnvVars(ctx context.Context, project, region, service string) (map[string]string, map[string]string, error)
}

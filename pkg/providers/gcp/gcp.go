package gcp

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/manifoldco/promptui"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	resourcemanager "cloud.google.com/go/resourcemanager/apiv3"
	"cloud.google.com/go/resourcemanager/apiv3/resourcemanagerpb"
	run "cloud.google.com/go/run/apiv2"
	"cloud.google.com/go/run/apiv2/runpb"
	secretmanager "cloud.google.com/go/secretmanager/apiv1"
	"cloud.google.com/go/secretmanager/apiv1/secretmanagerpb"
)

type GCPProvider struct {
	KeyFile string
}

func NewGCPProvider(keyFile string) *GCPProvider {
	return &GCPProvider{KeyFile: keyFile}
}

func (p *GCPProvider) Name() string {
	return "gcp"
}

func (p *GCPProvider) getClientOptions() []option.ClientOption {
	var opts []option.ClientOption
	if p.KeyFile != "" {
		opts = append(opts, option.WithCredentialsFile(p.KeyFile))
	}
	return opts
}

func (p *GCPProvider) CheckAuth(ctx context.Context) error {
	// Basic check by trying to list projects (limit 1)
	c, err := resourcemanager.NewProjectsClient(ctx, p.getClientOptions()...)
	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}
	defer c.Close()

	req := &resourcemanagerpb.SearchProjectsRequest{
		PageSize: 1,
	}
	it := c.SearchProjects(ctx, req)
	_, err = it.Next()
	if err == iterator.Done {
		return nil // No projects, but auth worked
	}
	if err != nil {
		if strings.Contains(err.Error(), "DefaultCredentials") || strings.Contains(err.Error(), "credentials") {
			return fmt.Errorf("authentication failed. Try running 'gcloud auth application-default login' or use --key-file")
		}
		return err
	}
	return nil
}

func (p *GCPProvider) SelectProject(ctx context.Context) (string, error) {
	fmt.Println("🔍 Fetching accessible projects...")
	c, err := resourcemanager.NewProjectsClient(ctx, p.getClientOptions()...)
	if err != nil {
		return "", err
	}
	defer c.Close()

	var projects []string
	req := &resourcemanagerpb.SearchProjectsRequest{
		Query: "lifecycleState:ACTIVE",
	}
	it := c.SearchProjects(ctx, req)
	for {
		resp, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			fmt.Println("⚠️  Cannot list projects (permission denied?). Please type manually.")
			prompt := promptui.Prompt{Label: "Project ID"}
			return prompt.Run()
		}
		projects = append(projects, resp.ProjectId)
	}

	if len(projects) == 0 {
		return "", fmt.Errorf("no projects found")
	}

	// Sort projects for better UX
	sort.Strings(projects)

	fmt.Println("💡 Tip: Press / to search")
	prompt := promptui.Select{
		Label: "Select Project",
		Items: projects,
		Size:  10,
		Searcher: func(input string, index int) bool {
			return strings.Contains(strings.ToLower(projects[index]), strings.ToLower(input))
		},
	}
	_, result, err := prompt.Run()
	return result, err
}

func (p *GCPProvider) SelectRegion(ctx context.Context, project string) (string, error) {
	regions := []string{
		"asia-southeast1 (Singapore)",
		"asia-east1 (Taiwan)",
		"asia-northeast1 (Tokyo)",
		"us-central1 (Iowa)",
		"europe-west1 (Belgium)",
		"Custom (Type yourself)",
	}

	prompt := promptui.Select{
		Label: "Select Cloud Run Region",
		Items: regions,
	}
	_, result, err := prompt.Run()
	if err != nil {
		return "", err
	}

	if strings.Contains(result, "Custom") {
		promptCustom := promptui.Prompt{Label: "Enter Region"}
		return promptCustom.Run()
	}

	return strings.Split(result, " ")[0], nil
}

func (p *GCPProvider) SelectService(ctx context.Context, project, location string) (string, error) {
	fmt.Printf("🔍 Fetching services in %s/%s...\n", project, location)
	client, err := run.NewServicesClient(ctx, p.getClientOptions()...)
	if err != nil {
		return "", err
	}
	defer client.Close()

	parent := fmt.Sprintf("projects/%s/locations/%s", project, location)
	req := &runpb.ListServicesRequest{Parent: parent}
	it := client.ListServices(ctx, req)

	var services []string
	for {
		resp, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return "", err
		}
		parts := strings.Split(resp.Name, "/")
		services = append(services, parts[len(parts)-1])
	}

	if len(services) == 0 {
		return "", fmt.Errorf("no services found in this region")
	}

	sort.Strings(services)

	fmt.Println("💡 Tip: Press / to search")
	prompt := promptui.Select{
		Label: "Select Service",
		Items: services,
		Size:  10,
		Searcher: func(input string, index int) bool {
			return strings.Contains(strings.ToLower(services[index]), strings.ToLower(input))
		},
	}
	_, result, err := prompt.Run()
	return result, err
}

func (p *GCPProvider) GetEnvVars(ctx context.Context, projectID, location, serviceName string) (map[string]string, map[string]string, error) {
	fmt.Printf("\n🚀 Processing: Project=%s, Region=%s, Service=%s\n", projectID, location, serviceName)

	runClient, err := run.NewServicesClient(ctx, p.getClientOptions()...)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create run client: %w", err)
	}
	defer runClient.Close()

	smClient, err := secretmanager.NewClient(ctx, p.getClientOptions()...)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create secret manager client: %w", err)
	}
	defer smClient.Close()

	fullServiceName := fmt.Sprintf("projects/%s/locations/%s/services/%s", projectID, location, serviceName)
	req := &runpb.GetServiceRequest{Name: fullServiceName}

	service, err := runClient.GetService(ctx, req)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, nil, fmt.Errorf("service '%s' not found in %s/%s", serviceName, projectID, location)
		}
		return nil, nil, fmt.Errorf("failed to get service: %w", err)
	}

	envs := make(map[string]string)
	secrets := make(map[string]string)

	if len(service.Template.Containers) == 0 {
		return nil, nil, fmt.Errorf("no containers found in the service revision")
	}

	fmt.Println("📦 Parsing environment variables...")
	for _, env := range service.Template.Containers[0].Env {
		if env == nil {
			continue
		}

		if env.GetValueSource() != nil && env.GetValueSource().SecretKeyRef != nil {
			secretRef := env.GetValueSource().SecretKeyRef
			version := secretRef.Version
			if version == "" {
				version = "latest"
			}
			fmt.Printf("   🔓 Resolving secret: %s (version: %s)\n", secretRef.Secret, version)

			secretVersionPath := fmt.Sprintf("projects/%s/secrets/%s/versions/%s", projectID, secretRef.Secret, version)
			accessReq := &secretmanagerpb.AccessSecretVersionRequest{Name: secretVersionPath}

			result, err := smClient.AccessSecretVersion(ctx, accessReq)
			if err != nil {
				fmt.Fprintf(os.Stderr, "   ⚠️  Failed to access secret %s: %v (setting empty value)\n", secretRef.Secret, err)
				secrets[env.Name] = ""
				continue
			}
			secrets[env.Name] = string(result.Payload.Data)
		} else {
			envs[env.Name] = env.GetValue()
		}
	}

	return envs, secrets, nil
}

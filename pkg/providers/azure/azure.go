package azure

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/manifoldco/promptui"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/appcontainers/armappcontainers"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/resources/armresources"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/subscription/armsubscription"
)

// AzureProvider implements the Provider interface for Microsoft Azure (Container Apps).
type AzureProvider struct {
	cred    azcore.TokenCredential
	KeyFile string
}

// Structure for Azure SDK Auth JSON (az ad sp create-for-rbac --sdk-auth)
type azureAuthFile struct {
	ClientId       string `json:"clientId"`
	ClientSecret   string `json:"clientSecret"`
	SubscriptionId string `json:"subscriptionId"`
	TenantId       string `json:"tenantId"`
}

func NewAzureProvider(keyFile string) *AzureProvider {
	return &AzureProvider{KeyFile: keyFile}
}

func (p *AzureProvider) Name() string {
	return "azure"
}

func (p *AzureProvider) CheckAuth(ctx context.Context) error {
	// 1. If KeyFile is provided, use ClientSecretCredential
	if p.KeyFile != "" {
		fmt.Printf("🔑 Authenticating with Azure Key File: %s\n", p.KeyFile)

		data, err := os.ReadFile(p.KeyFile)
		if err != nil {
			return fmt.Errorf("failed to read key file: %w", err)
		}

		var auth azureAuthFile
		if err := json.Unmarshal(data, &auth); err != nil {
			return fmt.Errorf("failed to parse key file: %w", err)
		}

		if auth.ClientId == "" || auth.ClientSecret == "" || auth.TenantId == "" {
			return fmt.Errorf("key file missing required fields (clientId, clientSecret, tenantId)")
		}

		cred, err := azidentity.NewClientSecretCredential(auth.TenantId, auth.ClientId, auth.ClientSecret, nil)
		if err != nil {
			return fmt.Errorf("failed to create client secret credential: %w", err)
		}
		p.cred = cred
		return nil
	}

	// 2. Fallback to DefaultAzureCredential
	// Supports: Environment Variables, Workload Identity, Managed Identity, Azure CLI
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return fmt.Errorf("authentication failed: %w", err)
	}
	p.cred = cred
	return nil
}

func (p *AzureProvider) SelectProject(ctx context.Context) (string, error) {
	fmt.Println("🔍 Fetching Azure Subscriptions...")

	client, err := armsubscription.NewSubscriptionsClient(p.cred, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create subscription client: %w", err)
	}

	var subs []*armsubscription.Subscription
	pager := client.NewListPager(nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return "", fmt.Errorf("failed to list subscriptions: %w (try 'az login')", err)
		}
		subs = append(subs, page.Value...)
	}

	if len(subs) == 0 {
		return "", fmt.Errorf("no subscriptions found")
	}

	// If only one subscription, auto-select it
	if len(subs) == 1 {
		fmt.Printf("✅ Auto-selected subscription: %s (%s)\n", *subs[0].DisplayName, *subs[0].SubscriptionID)
		return *subs[0].SubscriptionID, nil
	}

	items := make([]string, len(subs))
	subMap := make(map[string]string)
	for i, sub := range subs {
		label := fmt.Sprintf("%s (%s)", *sub.DisplayName, *sub.SubscriptionID)
		items[i] = label
		subMap[label] = *sub.SubscriptionID
	}

	fmt.Println("💡 Tip: Press / to search")
	prompt := promptui.Select{
		Label: "Select Subscription",
		Items: items,
		Size:  10,
		Searcher: func(input string, index int) bool {
			return strings.Contains(strings.ToLower(items[index]), strings.ToLower(input))
		},
	}

	_, result, err := prompt.Run()
	if err != nil {
		return "", err
	}

	return subMap[result], nil
}

func (p *AzureProvider) SelectRegion(ctx context.Context, subscriptionID string) (string, error) {
	// In Azure logic, we map "Region" to "Resource Group" for scoping.
	fmt.Printf("🔍 Fetching Resource Groups in subscription %s...\n", subscriptionID)

	clientFactory, err := armresources.NewClientFactory(subscriptionID, p.cred, nil)
	if err != nil {
		return "", err
	}
	client := clientFactory.NewResourceGroupsClient()

	var rgs []string
	pager := client.NewListPager(nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return "", err
		}
		for _, rg := range page.Value {
			rgs = append(rgs, *rg.Name)
		}
	}

	if len(rgs) == 0 {
		return "", fmt.Errorf("no resource groups found")
	}

	sort.Strings(rgs)

	fmt.Println("💡 Tip: Press / to search")
	prompt := promptui.Select{
		Label: "Select Resource Group",
		Items: rgs,
		Size:  10,
		Searcher: func(input string, index int) bool {
			return strings.Contains(strings.ToLower(rgs[index]), strings.ToLower(input))
		},
	}

	_, result, err := prompt.Run()
	return result, err
}

func (p *AzureProvider) SelectService(ctx context.Context, subscriptionID, resourceGroup string) (string, error) {
	// In Azure logic, we map "Service" to "Container App".
	fmt.Printf("🔍 Fetching Container Apps in %s...\n", resourceGroup)

	clientFactory, err := armappcontainers.NewClientFactory(subscriptionID, p.cred, nil)
	if err != nil {
		return "", err
	}
	client := clientFactory.NewContainerAppsClient()

	var apps []string
	pager := client.NewListByResourceGroupPager(resourceGroup, nil)
	for pager.More() {
		page, err := pager.NextPage(ctx)
		if err != nil {
			return "", err
		}
		for _, app := range page.Value {
			apps = append(apps, *app.Name)
		}
	}

	if len(apps) == 0 {
		return "", fmt.Errorf("no container apps found in this resource group")
	}

	sort.Strings(apps)

	fmt.Println("💡 Tip: Press / to search")
	prompt := promptui.Select{
		Label: "Select Container App",
		Items: apps,
		Size:  10,
		Searcher: func(input string, index int) bool {
			return strings.Contains(strings.ToLower(apps[index]), strings.ToLower(input))
		},
	}

	_, result, err := prompt.Run()
	return result, err
}

func (p *AzureProvider) GetEnvVars(ctx context.Context, subscriptionID, resourceGroup, serviceName string) (map[string]string, map[string]string, error) {
	fmt.Printf("\n🚀 Processing Azure: Sub=%s, RG=%s, App=%s\n", subscriptionID, resourceGroup, serviceName)

	clientFactory, err := armappcontainers.NewClientFactory(subscriptionID, p.cred, nil)
	if err != nil {
		return nil, nil, err
	}
	client := clientFactory.NewContainerAppsClient()

	resp, err := client.Get(ctx, resourceGroup, serviceName, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get container app: %w", err)
	}

	app := resp.ContainerApp
	if app.Properties == nil || app.Properties.Template == nil || len(app.Properties.Template.Containers) == 0 {
		return nil, nil, fmt.Errorf("no containers found in the app template")
	}

	// 1. Build a map of secrets for resolving references
	secretValues := make(map[string]string)
	if app.Properties.Configuration != nil && len(app.Properties.Configuration.Secrets) > 0 {
		fmt.Println("🔐 Fetching secret values...")
		secretsResp, err := client.ListSecrets(ctx, resourceGroup, serviceName, nil)
		if err != nil {
			fmt.Printf("⚠️  Failed to list secrets (permission issue?): %v\n", err)
		} else {
			for _, s := range secretsResp.Value {
				if s.Name != nil && s.Value != nil {
					secretValues[*s.Name] = *s.Value
				}
			}
		}
	}

	envs := make(map[string]string)
	secrets := make(map[string]string)

	fmt.Println("📦 Parsing environment variables...")
	for _, container := range app.Properties.Template.Containers {
		for _, env := range container.Env {
			if env.Name == nil {
				continue
			}
			key := *env.Name

			if env.SecretRef != nil && *env.SecretRef != "" {
				// It's a secret reference
				refName := *env.SecretRef
				val, ok := secretValues[refName]
				if ok {
					secrets[key] = val
					fmt.Printf("   🔓 Resolved secret: %s (ref: %s)\n", key, refName)
				} else {
					secrets[key] = ""
					fmt.Printf("   ⚠️  Secret ref '%s' found but value missing (empty)\n", refName)
				}
			} else if env.Value != nil {
				// Standard Env
				envs[key] = *env.Value
			}
		}
		break
	}

	return envs, secrets, nil
}

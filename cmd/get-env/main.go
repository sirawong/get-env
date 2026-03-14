package main

import (
	"context"
	"fmt"
	"os"
	"sort"

	"github.com/manifoldco/promptui"
	"github.com/spf13/cobra"

	"github.com/sirawong/get-env/pkg/providers"
	"github.com/sirawong/get-env/pkg/providers/azure"
	"github.com/sirawong/get-env/pkg/providers/gcp"
)

var (
	providerName string
	projectID    string
	location     string
	serviceName  string
	outputFile   string
	replacements map[string]string
	keyFile      string
)

func main() {
	var rootCmd = &cobra.Command{
		Use:   "get-env",
		Short: "Generate .env file from Cloud Service (Cloud Run / Azure Container Apps)",
		Run: func(cmd *cobra.Command, args []string) {
			ctx := context.Background()

			if providerName == "" {
				var err error
				providerName, err = promptSelectProvider()
				if err != nil {
					exitErrorf("Error selecting provider: %v", err)
				}
			}

			p, err := getProvider()
			if err != nil {
				exitErrorf("%v", err)
			}

			if err := p.CheckAuth(ctx); err != nil {
				exitErrorf("%v", err)
			}

			if projectID == "" || location == "" || serviceName == "" {
				fmt.Printf("ℹ️  Missing flags for %s, entering interactive mode...\n", p.Name())
				runInteractiveMode(ctx, p)
			}

			generateEnvFile(ctx, p)
		},
	}

	rootCmd.Flags().StringVar(&providerName, "provider", "", "Cloud Provider (gcp, azure)")
	rootCmd.Flags().StringVarP(&projectID, "project", "p", "", "Project ID / Subscription ID")
	rootCmd.Flags().StringVarP(&location, "region", "r", "", "Region / Resource Group (Default: asia-southeast1 for GCP)")
	rootCmd.Flags().StringVarP(&serviceName, "service", "s", "", "Service Name")
	rootCmd.Flags().StringVarP(&outputFile, "output", "o", ".env", "Output filename")
	rootCmd.Flags().StringToStringVarP(&replacements, "replace", "R", nil, "Replace specific environment variables")
	rootCmd.Flags().StringVarP(&keyFile, "key-file", "k", "", "Path to Service Account JSON key file (GCP only)")

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "❌ Error: %v\n", err)
		os.Exit(1)
	}
}

func exitErrorf(format string, a ...interface{}) {
	fmt.Fprintf(os.Stderr, "❌ Error: "+format+"\n", a...)
	os.Exit(1)
}

func getProvider() (providers.Provider, error) {
	switch providerName {
	case "gcp":
		return gcp.NewGCPProvider(keyFile), nil
	case "azure":
		return azure.NewAzureProvider(keyFile), nil
	default:
		return nil, fmt.Errorf("unsupported provider: %s", providerName)
	}
}

func promptSelectProvider() (string, error) {
	prompt := promptui.Select{
		Label: "Select Cloud Provider",
		Items: []string{"gcp", "azure"},
	}
	_, result, err := prompt.Run()
	return result, err
}

func runInteractiveMode(ctx context.Context, p providers.Provider) {
	var err error

	if projectID == "" {
		projectID, err = p.SelectProject(ctx)
		if err != nil {
			exitErrorf("Error selecting project: %v", err)
		}
	}

	if location == "" {

		location, err = p.SelectRegion(ctx, projectID)
		if err != nil {
			exitErrorf("Error selecting region: %v", err)
		}
	}

	if serviceName == "" {
		serviceName, err = p.SelectService(ctx, projectID, location)
		if err != nil {
			exitErrorf("Error selecting service: %v", err)
		}
	}

	promptOutput := promptui.Prompt{
		Label:   "Output Filename",
		Default: outputFile,
	}
	result, err := promptOutput.Run()
	if err == nil && result != "" {
		outputFile = result
	}
}

func generateEnvFile(ctx context.Context, p providers.Provider) {

	envs, secrets, err := p.GetEnvVars(ctx, projectID, location, serviceName)
	if err != nil {
		exitErrorf("Failed to fetch environment variables: %v", err)
	}

	if len(replacements) > 0 {
		fmt.Println("🔄 Applying manual replacements...")
		for k, v := range replacements {
			if _, ok := secrets[k]; ok {
				secrets[k] = v
				fmt.Printf("   Override (Secret): %s = %s\n", k, v)
			} else {
				envs[k] = v
				fmt.Printf("   Override (Env): %s = %s\n", k, v)
			}
		}
	}

	f, err := os.Create(outputFile)
	if err != nil {
		exitErrorf("Failed to create file: %v", err)
	}
	defer f.Close()

	writeSection := func(header string, m map[string]string) {
		if len(m) == 0 {
			return
		}
		f.WriteString(fmt.Sprintf("# --- %s ---\n", header))
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			f.WriteString(fmt.Sprintf("%s=\"%s\"\n", k, m[k]))
		}
		f.WriteString("\n")
	}

	writeSection("Secrets", secrets)
	writeSection("Environment Variables", envs)

	fmt.Printf("\n✅ Done! Environment variables saved to '%s'\n", outputFile)
}

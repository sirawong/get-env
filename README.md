# Get Env On Cloud

A CLI tool to generate a `.env` file from cloud service configurations (**Google Cloud Run** and **Azure Container Apps
**). It fetches both standard environment variables and secrets, making local development easier by replicating the
cloud environment locally.

## Features

- ☁️ **Multi-Cloud Support**: Works with **Google Cloud Platform (GCP)** and **Microsoft Azure**.
- 🚀 **Interactive Mode**: Helps you select Projects/Subscriptions, Regions/Resource Groups, and Services interactively.
- 🔐 **Secret Resolution**: Automatically fetches values from **Secret Manager** (GCP) or **Container App Secrets** (
  Azure).
- 📝 **Structured Output**: Separates Secrets and Environment Variables in the output `.env` file.
- 🔄 **Variable Overrides**: Allows overriding specific variables via command-line flags (useful for local proxies like
  Cloud SQL Auth Proxy).
- 🛠 **Safe Handling**: Gracefully handles permission errors by setting empty values instead of crashing.

## Installation

### Using `go install` (Recommended)

If you have Go installed:

```bash
go install github.com/sirawong/get-env/cmd/get-env@latest
```

Ensure that your `$GOPATH/bin` is in your system's `$PATH`.

### Building from Source

```bash
git clone https://github.com/sirawong/get-env.git
cd get-env
go build -o get-env ./cmd/get-env
```

## Prerequisites

Before using Cloud Env Gen, ensure you have the necessary command-line tools installed and authenticated:

- **Google Cloud SDK (`gcloud CLI`)**: Required for authenticating with GCP.
    - [Installation Guide](https://cloud.google.com/sdk/docs/install)
- **Azure CLI (`az CLI`)**: Required for authenticating with Azure.
    - [Installation Guide](https://docs.microsoft.com/en-us/cli/azure/install-azure-cli)

## Usage

### Interactive Mode

Simply run the command without any provider flag. You will be prompted to select a cloud provider.

```bash
get-env
```

### Non-Interactive Mode (Flags)

```bash
# GCP
get-env --provider gcp -p my-project-id -r asia-southeast1 -s my-service-name

# Azure
get-env --provider azure -p <subscription-id> -r <resource-group> -s <container-app-name>
```

### Flags

| Flag         | Short | Description                                                                               | Default                     |
|--------------|-------|-------------------------------------------------------------------------------------------|-----------------------------|
| `--provider` |       | Cloud Provider (`gcp` or `azure`)                                                         | `(Prompt if not specified)` |
| `--project`  | `-p`  | **GCP**: Project ID / **Azure**: Subscription ID                                          | (Interactive)               |
| `--region`   | `-r`  | **GCP**: Region / **Azure**: Resource Group Name                                          | `asia-southeast1` (GCP)     |
| `--service`  | `-s`  | **GCP**: Service Name / **Azure**: Container App Name                                     | (Interactive)               |
| `--output`   | `-o`  | Output filename                                                                           | `.env`                      |
| `--replace`  | `-R`  | Replace/Override variables (e.g. `DB_HOST=127.0.0.1`)                                     | `nil`                       |
| `--key-file` | `-k`  | Path to Service Account JSON key file (**GCP**) / Service Principal JSON file (**Azure**) | `(ADC)`                     |

### Examples

**Generate .env for a Google Cloud Run service:**

```bash
get-env -p my-gcp-project -s my-api-service
```

**Authenticate using a Service Account JSON key file (GCP):**

```bash
get-env -k /path/to/your/gcp-key.json -p my-gcp-project -s my-api-service
```

**Generate .env for an Azure Container App:**

```bash
get-env --provider azure -p sub-uuid-1234 -r my-resource-group -s my-container-app
```

**Authenticate using a Service Principal JSON file (Azure):**

```bash
get-env --provider azure -k /path/to/your/azure-sp-key.json -p sub-uuid-1234 -r my-resource-group -s my-container-app
```

**Override DB Host for local development:**
(Useful when you want to connect to a local proxy instead of the internal Cloud SQL IP)

```bash
get-env -p my-project -s my-api-service -R DB_HOST=127.0.0.1,DB_PORT=5432
```

## Authentication & Permissions

### Google Cloud Platform (GCP)

**Authentication:**

- **Option 1 (Recommended):** Use Application Default Credentials (ADC).
  ```bash
  gcloud auth application-default login
  ```
- **Option 2:** Use a Service Account Key file (via `--key-file`).
  ```bash
  get-env -k /path/to/service-account-key.json ...
  ```

**Required Permissions (IAM Roles):**
Your user or service account needs these roles (or equivalent permissions):

1. **Cloud Run Viewer** (`roles/run.viewer`): To list and get service details.
2. **Secret Manager Secret Accessor** (`roles/secretmanager.secretAccessor`): To resolve secret values.

---

### Microsoft Azure

**Authentication:**
The tool uses `DefaultAzureCredential`, which supports multiple methods. For local development, you can either:

- **Option 1 (Recommended):** Use **Azure CLI (`az login`)**.
  ```bash
  az login
  ```
  This is the simplest way to authenticate interactively.

- **Option 2:** Use a **Service Principal JSON file** (via `--key-file`).
  This is useful for non-interactive scenarios or CI/CD.
    1. **Create a Service Principal** and generate a JSON file:
       ```bash
       az ad sp create-for-rbac --sdk-auth > azure-sp-key.json
       ```
       This will output a JSON object containing `clientId`, `clientSecret`, `tenantId`, and `subscriptionId`.
    2. **Use the JSON file** with the `--key-file` flag:
       ```bash
       get-env --provider azure -k azure-sp-key.json ...
       ```

**Required Permissions (RBAC):**
Your account or Service Principal needs permissions to read the Container App configuration and its secrets.

**Recommended Roles:**
1. **Reader**: To list resources and view configurations (required to see Resource Groups and Container Apps).
2. **Container Apps Contributor**: To read secrets inside the Container App.

**Least Privilege (Custom Role):**
If you prefer to grant minimal permissions, create a Custom Role with these specific actions:
- `Microsoft.Resources/subscriptions/resourceGroups/read` (To list Resource Groups)
- `Microsoft.App/containerApps/read` (To find the Container App)
- `Microsoft.App/containerApps/listSecrets/action` (To read the env secrets)

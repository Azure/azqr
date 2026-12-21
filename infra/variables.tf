variable "subscription_id" {
  description = "Subscription that hosts the deployment. Defaults to the Azure CLI subscription when null."
  type        = string
  default     = null
}

variable "name" {
  description = "Base name used for resource names (lowercase letters, digits and hyphens)."
  type        = string
  default     = "azqr"

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{1,14}[a-z0-9]$", var.name))
    error_message = "name must be 3-16 characters, start with a letter and contain only lowercase letters, digits and hyphens."
  }
}

variable "location" {
  description = "Azure region."
  type        = string
  default     = "spaincentral"
}

variable "tags" {
  description = "Additional tags applied to every resource."
  type        = map(string)
  default     = {}
}

variable "azqr_image" {
  description = "azqr container image repository, without a tag. It must contain the --auth oidc mode."
  type        = string
  default     = "ghcr.io/azure/azqr"

  validation {
    condition     = length(trimspace(var.azqr_image)) > 0 && !strcontains(var.azqr_image, ":") && !strcontains(var.azqr_image, "@")
    error_message = "azqr_image must be a repository without a tag or digest; set azqr_image_tag instead."
  }
}

variable "azqr_image_tag" {
  description = "Tag of the azqr image to deploy."
  type        = string
  default     = "latest"

  validation {
    condition     = length(trimspace(var.azqr_image_tag)) > 0
    error_message = "azqr_image_tag must not be empty."
  }
}

variable "target_subscription_ids" {
  description = "Subscriptions azqr and the SRE agent may assess. Defaults to the deployment subscription."
  type        = list(string)
  default     = []
}

variable "azqr_extra_reader_roles" {
  description = "Extra read-only roles granted to the azqr identity at each target subscription."
  type        = list(string)
  default     = []

  validation {
    condition     = alltrue([for r in var.azqr_extra_reader_roles : contains(["Security Reader", "Cost Management Reader", "Monitoring Reader"], r)])
    error_message = "azqr_extra_reader_roles supports Security Reader, Cost Management Reader and Monitoring Reader."
  }
}

variable "vnet_address_space" {
  description = "Address space of the virtual network."
  type        = string
  default     = "10.40.0.0/16"

  validation {
    condition     = can(cidrhost(var.vnet_address_space, 0))
    error_message = "vnet_address_space must be a valid CIDR."
  }
}

variable "container_apps_subnet_cidr" {
  description = "Subnet for the Container Apps environment (at least /27 for workload profiles)."
  type        = string
  default     = "10.40.0.0/23"

  validation {
    condition     = can(cidrhost(var.container_apps_subnet_cidr, 0))
    error_message = "container_apps_subnet_cidr must be a valid CIDR."
  }
}

variable "postgres_subnet_cidr" {
  description = "Delegated subnet for the PostgreSQL flexible server."
  type        = string
  default     = "10.40.2.0/24"

  validation {
    condition     = can(cidrhost(var.postgres_subnet_cidr, 0))
    error_message = "postgres_subnet_cidr must be a valid CIDR."
  }
}

variable "postgres_sku_name" {
  description = "PostgreSQL flexible server SKU."
  type        = string
  default     = "GP_Standard_D2ds_v5"
}

variable "postgres_zone" {
  description = "Availability zone for the PostgreSQL server (1, 2 or 3). Null lets Azure pick one with capacity; set it when SkuNotAvailable appears for a SKU the region lists as supported."
  type        = string
  default     = null

  validation {
    condition     = var.postgres_zone == null || contains(["1", "2", "3"], coalesce(var.postgres_zone, "1"))
    error_message = "postgres_zone must be null, 1, 2 or 3."
  }
}

variable "postgres_storage_mb" {
  description = "PostgreSQL storage in MB."
  type        = number
  default     = 32768
}

variable "postgres_version" {
  description = "PostgreSQL major version."
  type        = string
  default     = "16"
}

variable "postgres_backup_retention_days" {
  description = "PostgreSQL backup retention in days."
  type        = number
  default     = 7

  validation {
    condition     = var.postgres_backup_retention_days >= 7 && var.postgres_backup_retention_days <= 35
    error_message = "postgres_backup_retention_days must be between 7 and 35."
  }
}

variable "azqr_cpu" {
  description = "CPU cores for the azqr container."
  type        = number
  default     = 1
}

variable "azqr_memory" {
  description = "Memory for the azqr container."
  type        = string
  default     = "2Gi"
}

variable "existing_app_client_id" {
  description = "Client ID of a pre-created Entra application whose service principal exposes the Mcp.Invoke app role (and Ui.Access). Terraform then creates no application and only assigns the roles."
  type        = string
  default     = null
}

variable "oidc_issuer" {
  description = "OIDC issuer azqr trusts. Defaults to the Entra v2 issuer of the current tenant."
  type        = string
  default     = null
}

variable "ui_user_object_ids" {
  description = "Object IDs of users or groups granted the Ui.Access role. Defaults to the identity running Terraform when empty."
  type        = list(string)
  default     = []
}

variable "agent_name" {
  description = "Azure SRE Agent name. Defaults to <name>-sre."
  type        = string
  default     = null
}

variable "agent_access_level" {
  description = "Agent access level (Low is read-only, High allows writes)."
  type        = string
  default     = "Low"

  validation {
    condition     = contains(["Low", "High"], var.agent_access_level)
    error_message = "agent_access_level must be Low or High."
  }
}

variable "default_model_provider" {
  description = "LLM provider for the SRE agent (Anthropic or MicrosoftFoundry)."
  type        = string
  default     = "Anthropic"
}

variable "default_model_name" {
  description = "LLM model name for the SRE agent."
  type        = string
  default     = "Automatic"
}

variable "upgrade_channel" {
  description = "SRE agent runtime upgrade channel (Stable or Preview)."
  type        = string
  default     = "Stable"

  validation {
    condition     = contains(["Stable", "Preview"], var.upgrade_channel)
    error_message = "upgrade_channel must be Stable or Preview."
  }
}

variable "monthly_agent_unit_limit" {
  description = "Monthly agent unit limit for the SRE agent."
  type        = number
  default     = 10000
}

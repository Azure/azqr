resource "azurerm_container_app_environment" "main" {
  name                       = "cae-${var.name}-${local.suffix}"
  location                   = azurerm_resource_group.main.location
  resource_group_name        = azurerm_resource_group.main.name
  log_analytics_workspace_id = azurerm_log_analytics_workspace.main.id
  infrastructure_subnet_id   = azurerm_subnet.container_apps.id
  tags                       = local.tags

  workload_profile {
    name                  = "Consumption"
    workload_profile_type = "Consumption"
  }
}

locals {
  mcp_app_name = "ca-${var.name}-mcp"
  ui_app_name  = "ca-${var.name}-ui"
  mcp_fqdn     = "${local.mcp_app_name}.${azurerm_container_app_environment.main.default_domain}"
  ui_fqdn      = "${local.ui_app_name}.${azurerm_container_app_environment.main.default_domain}"

  oidc_args = concat(
    ["--auth", "oidc", "--oidc-issuer", local.oidc_issuer, "--oidc-audience", local.app_client_id, "--oidc-audience", local.app_scope],
  )
}

# Scans run one at a time per instance, so the app stays at a single replica.
resource "azurerm_container_app" "mcp" {
  name                         = local.mcp_app_name
  container_app_environment_id = azurerm_container_app_environment.main.id
  resource_group_name          = azurerm_resource_group.main.name
  revision_mode                = "Single"
  workload_profile_name        = "Consumption"
  tags                         = local.tags

  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.azqr.id]
  }

  ingress {
    external_enabled = true
    target_port      = 8080
    transport        = "http"

    traffic_weight {
      latest_revision = true
      percentage      = 100
    }
  }

  template {
    min_replicas = 1
    max_replicas = 1

    container {
      name   = "azqr"
      image  = "${var.azqr_image}:${var.azqr_image_tag}"
      cpu    = var.azqr_cpu
      memory = var.azqr_memory

      args = concat(
        ["mcp", "--mode", "http", "--addr", "0.0.0.0:8080", "--allow-remote", "--allowed-host", local.mcp_fqdn],
        local.oidc_args,
        ["--oidc-required-claim", "roles=${local.mcp_role_value}"],
      )

      env {
        name  = "AZURE_CLIENT_ID"
        value = azurerm_user_assigned_identity.azqr.client_id
      }

      # Restrict DefaultAzureCredential to the user-assigned managed identity above instead of
      # probing the whole chain (no CLI/developer credentials in the container).
      env {
        name  = "AZURE_TOKEN_CREDENTIALS"
        value = "ManagedIdentityCredential"
      }

      env {
        name  = "AZQR_POSTGRESQL"
        value = local.postgres_dsn
      }

      env {
        name  = "AZQR_POSTGRESQL_AUTH"
        value = "entra"
      }

      startup_probe {
        transport = "TCP"
        port      = 8080
      }

      liveness_probe {
        transport = "TCP"
        port      = 8080
      }
    }
  }

  depends_on = [azurerm_postgresql_flexible_server_active_directory_administrator.azqr]
}

# azqr serves only /mcp and has no health path. Easy Auth blocks anonymous callers at the ingress
# before azqr validates the token and the role claim.
resource "azapi_resource" "mcp_auth" {
  type      = "Microsoft.App/containerApps/authConfigs@2024-03-01"
  name      = "current"
  parent_id = azurerm_container_app.mcp.id

  body = {
    properties = {
      platform = { enabled = true }
      globalValidation = {
        unauthenticatedClientAction = "Return401"
      }
      identityProviders = {
        azureActiveDirectory = {
          enabled = true
          registration = {
            openIdIssuer = local.oidc_issuer
            clientId     = local.app_client_id
          }
          validation = {
            allowedAudiences = [local.app_client_id, local.app_scope]
            defaultAuthorizationPolicy = {
              allowedApplications = [azurerm_user_assigned_identity.agent.client_id]
            }
          }
        }
      }
    }
  }
}

resource "azurerm_container_app" "ui" {
  name                         = local.ui_app_name
  container_app_environment_id = azurerm_container_app_environment.main.id
  resource_group_name          = azurerm_resource_group.main.name
  revision_mode                = "Single"
  workload_profile_name        = "Consumption"
  tags                         = local.tags

  identity {
    type         = "UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.azqr.id]
  }

  secret {
    name  = "token-store-sas"
    value = "${azurerm_storage_account.token_store.primary_blob_endpoint}${azurerm_storage_container.token_store.name}${data.azurerm_storage_account_blob_container_sas.token_store.sas}"
  }

  ingress {
    external_enabled = true
    target_port      = 8765
    transport        = "http"

    traffic_weight {
      latest_revision = true
      percentage      = 100
    }
  }

  template {
    min_replicas = 1
    max_replicas = 1

    container {
      name   = "azqr-ui"
      image  = "${var.azqr_image}:${var.azqr_image_tag}"
      cpu    = var.azqr_cpu
      memory = var.azqr_memory

      # The UI trusts the identity token that Easy Auth injects after sign-in.
      args = concat(
        ["ui", "--addr", "0.0.0.0:8765", "--allow-remote", "--open=false", "--allowed-host", local.ui_fqdn],
        ["--auth", "oidc", "--oidc-issuer", local.oidc_issuer, "--oidc-audience", local.app_client_id],
        ["--oidc-token-header", "X-MS-TOKEN-AAD-ID-TOKEN", "--oidc-required-claim", "roles=${local.ui_role_value}"],
      )

      env {
        name  = "AZURE_CLIENT_ID"
        value = azurerm_user_assigned_identity.azqr.client_id
      }

      # Restrict DefaultAzureCredential to the user-assigned managed identity above instead of
      # probing the whole chain (no CLI/developer credentials in the container).
      env {
        name  = "AZURE_TOKEN_CREDENTIALS"
        value = "ManagedIdentityCredential"
      }

      env {
        name  = "AZQR_POSTGRESQL"
        value = local.postgres_dsn
      }

      env {
        name  = "AZQR_POSTGRESQL_AUTH"
        value = "entra"
      }

      startup_probe {
        transport = "TCP"
        port      = 8765
      }

      liveness_probe {
        transport = "TCP"
        port      = 8765
      }
    }
  }

  depends_on = [azurerm_postgresql_flexible_server_active_directory_administrator.azqr]
}

resource "azapi_resource" "ui_auth" {
  type      = "Microsoft.App/containerApps/authConfigs@2024-03-01"
  name      = "current"
  parent_id = azurerm_container_app.ui.id

  body = {
    properties = {
      platform = { enabled = true }
      globalValidation = {
        unauthenticatedClientAction = "RedirectToLoginPage"
        redirectToProvider          = "azureactivedirectory"
      }
      identityProviders = {
        azureActiveDirectory = {
          enabled = true
          registration = {
            openIdIssuer = local.oidc_issuer
            clientId     = local.app_client_id
          }
        }
      }
      # The token store makes Easy Auth inject X-MS-TOKEN-AAD-ID-TOKEN, which the UI validates.
      login = {
        tokenStore = {
          enabled = true
          azureBlobStorage = {
            sasUrlSettingName = "token-store-sas"
          }
        }
      }
    }
  }
}

resource "azurerm_storage_account" "token_store" {
  name                            = "stauth${local.suffix}"
  resource_group_name             = azurerm_resource_group.main.name
  location                        = azurerm_resource_group.main.location
  account_tier                    = "Standard"
  account_replication_type        = "LRS"
  min_tls_version                 = "TLS1_2"
  allow_nested_items_to_be_public = false
  tags                            = local.tags
}

resource "azurerm_storage_container" "token_store" {
  name                  = "tokenstore"
  storage_account_id    = azurerm_storage_account.token_store.id
  container_access_type = "private"
}

# Easy Auth only accepts a blob SAS URL for the token store.
data "azurerm_storage_account_blob_container_sas" "token_store" {
  connection_string = azurerm_storage_account.token_store.primary_connection_string
  container_name    = azurerm_storage_container.token_store.name
  https_only        = true
  start             = "2026-01-01"
  expiry            = "2036-01-01"

  permissions {
    read   = true
    add    = false
    create = false
    write  = true
    delete = true
    list   = true
  }
}

resource "random_uuid" "mcp_role" {}

resource "random_uuid" "ui_role" {}

resource "azuread_application" "azqr" {
  count = local.create_app ? 1 : 0

  display_name                   = "${var.name}-mcp"
  sign_in_audience               = "AzureADMyOrg"
  group_membership_claims        = ["None"]
  owners                         = [data.azurerm_client_config.current.object_id]
  service_management_reference   = null
  fallback_public_client_enabled = false

  api {
    requested_access_token_version = 2
  }

  app_role {
    id                   = random_uuid.mcp_role.result
    allowed_member_types = ["Application"]
    display_name         = "Invoke azqr MCP tools"
    description          = "Allows an application to call the azqr MCP server."
    value                = local.mcp_role_value
    enabled              = true
  }

  app_role {
    id                   = random_uuid.ui_role.result
    allowed_member_types = ["User"]
    display_name         = "Use azqr UI"
    description          = "Allows a user to sign in to the azqr web UI."
    value                = local.ui_role_value
    enabled              = true
  }

  required_resource_access {
    resource_app_id = data.azuread_application_published_app_ids.well_known.result["MicrosoftGraph"]

    dynamic "resource_access" {
      for_each = local.graph_delegated_scopes
      content {
        id   = data.azuread_service_principal.graph.oauth2_permission_scope_ids[resource_access.value]
        type = "Scope"
      }
    }
  }

  web {
    redirect_uris = ["https://${local.ui_fqdn}/.auth/login/aad/callback"]

    implicit_grant {
      id_token_issuance_enabled = true
    }
  }

  # The identifier URI is managed by azuread_application_identifier_uri.
  lifecycle {
    ignore_changes = [identifier_uris]
  }
}

data "azuread_application_published_app_ids" "well_known" {}

data "azuread_service_principal" "graph" {
  client_id = data.azuread_application_published_app_ids.well_known.result["MicrosoftGraph"]
}

locals {
  graph_delegated_scopes = ["openid", "profile", "email", "offline_access", "User.Read"]
}

resource "azuread_application_identifier_uri" "azqr" {
  count = local.create_app ? 1 : 0

  application_id = azuread_application.azqr[0].id
  identifier_uri = "api://${azuread_application.azqr[0].client_id}"
}

resource "azuread_service_principal" "azqr" {
  count = local.create_app ? 1 : 0

  client_id                    = azuread_application.azqr[0].client_id
  app_role_assignment_required = true
  owners                       = [data.azurerm_client_config.current.object_id]
}

# Tenant-wide admin consent so users are never prompted for approval.
resource "azuread_service_principal_delegated_permission_grant" "graph" {
  count = local.create_app ? 1 : 0

  service_principal_object_id          = azuread_service_principal.azqr[0].object_id
  resource_service_principal_object_id = data.azuread_service_principal.graph.object_id
  claim_values                         = local.graph_delegated_scopes
}

data "azuread_service_principal" "existing" {
  count = local.create_app ? 0 : 1

  client_id = var.existing_app_client_id
}

resource "azuread_app_role_assignment" "agent" {
  app_role_id         = local.mcp_role_id
  principal_object_id = azurerm_user_assigned_identity.agent.principal_id
  resource_object_id  = local.app_sp_object_id

  lifecycle {
    precondition {
      condition     = local.mcp_role_id != null
      error_message = "The existing application must expose an application role with value ${local.mcp_role_value}."
    }
  }
}

resource "azuread_app_role_assignment" "ui_user" {
  for_each = toset(local.ui_user_object_ids)

  app_role_id         = local.ui_role_id
  principal_object_id = each.value
  resource_object_id  = local.app_sp_object_id

  lifecycle {
    precondition {
      condition     = local.ui_role_id != null
      error_message = "The existing application must expose an app role with value ${local.ui_role_value}."
    }
  }
}

resource "azurerm_user_assigned_identity" "azqr" {
  name                = "id-${var.name}-scanner-${local.suffix}"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  tags                = local.tags
}

resource "azurerm_user_assigned_identity" "agent" {
  name                = "id-${var.name}-agent-${local.suffix}"
  location            = azurerm_resource_group.main.location
  resource_group_name = azurerm_resource_group.main.name
  tags                = local.tags
}

resource "azurerm_role_assignment" "azqr_reader" {
  for_each = local.reader_role_pairs

  scope                = "/subscriptions/${each.value.subscription_id}"
  role_definition_name = each.value.role
  principal_id         = azurerm_user_assigned_identity.azqr.principal_id
}

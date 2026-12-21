locals {
  # API version accepted by the azapi provider; confirm with terraform plan.
  agent_api_version = "2025-05-01-preview"

  azqr_tools = [
    "azqr_list_scopes", "azqr_list_services", "azqr_get_recommendations", "azqr_start_scan",
    "azqr_get_scan", "azqr_cancel_scan", "azqr_list_sessions", "azqr_get_session",
    "azqr_query_session", "azqr_compare_sessions", "azqr_run_plugin", "azqr_get_plugin_results",
  ]
  learn_tools = ["microsoft_docs_search", "microsoft_docs_fetch", "microsoft_code_sample_search"]

  sre_agent_admin_role_id = "e79298df-d852-4c6d-84f9-5d13249d1e55"
}

resource "azurerm_role_assignment" "agent" {
  for_each = local.agent_role_pairs

  scope                = "/subscriptions/${each.value.subscription_id}"
  role_definition_name = each.value.role
  principal_id         = azurerm_user_assigned_identity.agent.principal_id
}

resource "azapi_resource" "sre_agent" {
  schema_validation_enabled = false
  type                      = "Microsoft.App/agents@${local.agent_api_version}"
  name                      = local.agent_name
  location                  = azurerm_resource_group.main.location
  parent_id                 = azurerm_resource_group.main.id
  tags                      = local.tags

  identity {
    type         = "SystemAssigned, UserAssigned"
    identity_ids = [azurerm_user_assigned_identity.agent.id]
  }

  body = {
    properties = {
      knowledgeGraphConfiguration = {
        identity         = azurerm_user_assigned_identity.agent.id
        managedResources = [azurerm_resource_group.main.id]
      }
      actionConfiguration = {
        accessLevel = var.agent_access_level
        identity    = azurerm_user_assigned_identity.agent.id
        mode        = "Review"
      }
      logConfiguration = {
        applicationInsightsConfiguration = {
          appId            = azurerm_application_insights.main.app_id
          connectionString = azurerm_application_insights.main.connection_string
        }
      }
      incidentManagementConfiguration = {
        type           = "AzMonitor"
        connectionName = "azmonitor"
      }
      upgradeChannel        = var.upgrade_channel
      monthlyAgentUnitLimit = var.monthly_agent_unit_limit
      defaultModel = {
        provider = var.default_model_provider
        name     = var.default_model_name
      }
      experimentalSettings = {
        EnableWorkspaceTools = true
        EnableHttpTriggers   = false
        EnableV2AgentLoop    = true
      }
    }
  }

  depends_on = [azurerm_role_assignment.agent]
}

# Lets the deployer use the agent data plane to apply the skill and subagent.
resource "azurerm_role_assignment" "agent_admin" {
  scope              = azapi_resource.sre_agent.id
  role_definition_id = "/subscriptions/${local.subscription_id}/providers/Microsoft.Authorization/roleDefinitions/${local.sre_agent_admin_role_id}"
  principal_id       = data.azurerm_client_config.current.object_id
}

# Managed-identity authentication (authType AzureARM) is a preview payload taken from the az sre
# CLI. Compare with a portal-created connector (az sre connector show) before relying on it.
resource "azapi_resource" "connector_azqr" {
  schema_validation_enabled = false
  type                      = "Microsoft.App/agents/connectors@${local.agent_api_version}"
  name                      = "azqr-mcp"
  parent_id                 = azapi_resource.sre_agent.id

  body = {
    properties = {
      dataConnectorType = "Mcp"
      dataSource        = "https://${local.mcp_fqdn}/mcp"
      identity          = azurerm_user_assigned_identity.agent.id
      extendedProperties = {
        transport               = "Http"
        endpoint                = "https://${local.mcp_fqdn}/mcp"
        authType                = "AzureARM"
        armScope                = "${local.app_scope}/.default"
        toolsVisibleToMetaAgent = [for t in local.azqr_tools : "azqr-mcp_${t}"]
      }
    }
  }

  depends_on = [azurerm_container_app.mcp, azuread_app_role_assignment.agent]
}

resource "azapi_resource" "connector_learn" {
  schema_validation_enabled = false
  type                      = "Microsoft.App/agents/connectors@${local.agent_api_version}"
  name                      = "microsoft-learn-mcp"
  parent_id                 = azapi_resource.sre_agent.id

  body = {
    properties = {
      dataConnectorType = "Mcp"
      dataSource        = "https://learn.microsoft.com/api/mcp"
      identity          = ""
      extendedProperties = {
        type                    = "http"
        endpoint                = "https://learn.microsoft.com/api/mcp"
        toolsVisibleToMetaAgent = [for t in local.learn_tools : "microsoft-learn-mcp_${t}"]
      }
    }
  }

  # Connector writes briefly put the agent in a provisioning state, so apply them one at a time.
  depends_on = [azapi_resource.connector_azqr]
}

resource "terraform_data" "bootstrap" {
  triggers_replace = [
    sha256(join("", [for f in sort(fileset("${path.module}/agent", "**")) : filesha256("${path.module}/agent/${f}")])),
    filesha256("${path.module}/scripts/configure-agent.sh"),
    azapi_resource.sre_agent.id,
  ]

  provisioner "local-exec" {
    command = "${path.module}/scripts/configure-agent.sh"

    environment = {
      SUBSCRIPTION_ID = local.subscription_id
      RESOURCE_GROUP  = azurerm_resource_group.main.name
      AGENT_NAME      = local.agent_name
      AGENT_DIR       = "${path.module}/agent"
    }
  }

  depends_on = [
    azurerm_role_assignment.agent_admin,
    azapi_resource.connector_azqr,
    azapi_resource.connector_learn,
  ]
}

data "azurerm_client_config" "current" {}

resource "random_string" "suffix" {
  length  = 5
  upper   = false
  special = false
}

locals {
  suffix          = random_string.suffix.result
  subscription_id = coalesce(var.subscription_id, data.azurerm_client_config.current.subscription_id)
  tenant_id       = data.azurerm_client_config.current.tenant_id

  ui_user_object_ids = length(var.ui_user_object_ids) > 0 ? var.ui_user_object_ids : [data.azurerm_client_config.current.object_id]

  # SecurityControl and CostControl are required on the resource group by subscription policy
  # (same convention as the SRE agent sample labs). Override them through var.tags if needed.
  tags = merge({
    workload        = "azqr"
    managed         = "terraform"
    SecurityControl = "Ignore"
    CostControl     = "Ignore"
  }, var.tags)

  target_subscription_ids = length(var.target_subscription_ids) > 0 ? var.target_subscription_ids : [local.subscription_id]

  create_app = var.existing_app_client_id == null

  # Entra v2 tokens carry the client ID as aud, v1 tokens carry the identifier URI.
  app_client_id    = local.create_app ? azuread_application.azqr[0].client_id : var.existing_app_client_id
  app_sp_object_id = local.create_app ? azuread_service_principal.azqr[0].object_id : data.azuread_service_principal.existing[0].object_id
  mcp_role_id      = local.create_app ? random_uuid.mcp_role.result : lookup(data.azuread_service_principal.existing[0].app_role_ids, local.mcp_role_value, null)
  ui_role_id       = local.create_app ? random_uuid.ui_role.result : lookup(data.azuread_service_principal.existing[0].app_role_ids, local.ui_role_value, null)
  app_scope        = "api://${local.app_client_id}"
  oidc_issuer      = coalesce(var.oidc_issuer, "https://login.microsoftonline.com/${local.tenant_id}/v2.0")
  mcp_role_value   = "Mcp.Invoke"
  ui_role_value    = "Ui.Access"

  agent_name = coalesce(var.agent_name, "${var.name}-sre")

  reader_role_pairs = {
    for pair in setproduct(local.target_subscription_ids, concat(["Reader"], var.azqr_extra_reader_roles)) :
    "${pair[0]}|${pair[1]}" => { subscription_id = pair[0], role = pair[1] }
  }

  agent_role_pairs = {
    for pair in setproduct(local.target_subscription_ids, ["Reader", "Log Analytics Reader", "Monitoring Reader"]) :
    "${pair[0]}|${pair[1]}" => { subscription_id = pair[0], role = pair[1] }
  }
}

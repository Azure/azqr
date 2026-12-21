output "resource_group_name" {
  description = "Resource group that holds the deployment."
  value       = azurerm_resource_group.main.name
}

output "mcp_url" {
  description = "azqr MCP endpoint. Callers need a token with the Mcp.Invoke app role."
  value       = "https://${local.mcp_fqdn}/mcp"
}

output "ui_url" {
  description = "azqr web UI URL."
  value       = "https://${local.ui_fqdn}"
}

output "entra_application_client_id" {
  description = "Client ID of the Entra application that protects azqr."
  value       = local.app_client_id
}

output "entra_token_scope" {
  description = "Scope to request when acquiring a token for the azqr MCP server."
  value       = "${local.app_scope}/.default"
}

output "oidc_issuer" {
  description = "OIDC issuer azqr trusts."
  value       = local.oidc_issuer
}

output "sre_agent_name" {
  description = "Azure SRE Agent name."
  value       = local.agent_name
}

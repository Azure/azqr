resource "azurerm_postgresql_flexible_server" "main" {
  name                          = "psql-${var.name}-${local.suffix}"
  location                      = azurerm_resource_group.main.location
  resource_group_name           = azurerm_resource_group.main.name
  version                       = var.postgres_version
  sku_name                      = var.postgres_sku_name
  storage_mb                    = var.postgres_storage_mb
  backup_retention_days         = var.postgres_backup_retention_days
  delegated_subnet_id           = azurerm_subnet.postgres.id
  private_dns_zone_id           = azurerm_private_dns_zone.postgres.id
  public_network_access_enabled = false
  zone                          = var.postgres_zone
  tags                          = local.tags

  # Microsoft Entra only: there is no administrator password to store or rotate.
  authentication {
    active_directory_auth_enabled = true
    password_auth_enabled         = false
    tenant_id                     = local.tenant_id
  }

  depends_on = [azurerm_private_dns_zone_virtual_network_link.postgres]

  lifecycle {
    ignore_changes = [zone]
  }
}

# The azqr managed identity is the server administrator, so it can create and migrate the schema.
resource "azurerm_postgresql_flexible_server_active_directory_administrator" "azqr" {
  server_name         = azurerm_postgresql_flexible_server.main.name
  resource_group_name = azurerm_resource_group.main.name
  tenant_id           = local.tenant_id
  object_id           = azurerm_user_assigned_identity.azqr.principal_id
  principal_name      = azurerm_user_assigned_identity.azqr.name
  principal_type      = "ServicePrincipal"
}

resource "azurerm_postgresql_flexible_server_database" "azqr" {
  name      = "azqr"
  server_id = azurerm_postgresql_flexible_server.main.id
  charset   = "UTF8"
  collation = "en_US.utf8"
}

locals {
  # No password: azqr requests an Entra token for each connection (AZQR_POSTGRESQL_AUTH=entra).
  postgres_dsn = format(
    "postgres://%s@%s:5432/%s?sslmode=require",
    azurerm_user_assigned_identity.azqr.name,
    azurerm_postgresql_flexible_server.main.fqdn,
    azurerm_postgresql_flexible_server_database.azqr.name,
  )
}

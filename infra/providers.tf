provider "azurerm" {
  subscription_id                 = var.subscription_id
  resource_provider_registrations = "core"
  storage_use_azuread             = true

  features {}
}

provider "azapi" {
  subscription_id = var.subscription_id
}

provider "azuread" {}

# azqr on Azure Container Apps with an Azure SRE Agent

Terraform that deploys the azqr MCP server on Azure Container Apps, protected by Microsoft Entra ID,
backed by Azure Database for PostgreSQL, and an Azure SRE Agent that uses it as an Azure Expert
Architect (assessments, reports and remediation proposals).

## What it deploys

* Resource group, Log Analytics, Application Insights, VNet.
* PostgreSQL Flexible Server with private access and Microsoft Entra authentication only. The azqr
  managed identity is the server administrator and connects without a password: azqr requests a fresh
  Entra token for every connection (`AZQR_POSTGRESQL_AUTH=entra`). There is no secret to store or rotate.
* Container Apps environment (workload profile) and the `azqr mcp` app, one replica, with
  `--auth oidc`: azqr validates the Entra token (issuer, audience, `roles=Mcp.Invoke`) itself.
* Entra application with the `Mcp.Invoke` (applications) and `Ui.Access` (users) app roles. Only the
  SRE agent identity is assigned `Mcp.Invoke`.
* Azure SRE Agent in `Review` mode with Reader-class roles on the target subscriptions, connectors
  for azqr (managed identity) and Microsoft Learn MCP, global custom instructions
  (`agent/custom-instructions.md`), and five subagents with matching skills: `azqr-architect`
  (orchestrator), `azqr-reviewer` (scan and findings), `azqr-waf-reviewer` (Well-Architected
  scores with evidence confidence), `azqr-reporter` (report) and
  `azqr-remediation-planner` (phased fix plan with rollback and validation; never applies changes).
* Easy Auth in front of azqr and the azqr web UI as a second container app.

## Prerequisites

* Terraform >= 1.9, Azure CLI, `jq`, `curl`, and `python3` with PyYAML (parses the subagent YAML).
* Permission to create Entra applications and app role assignments, plus Owner or User Access
  Administrator on the target subscriptions. Otherwise pre-create the application and set
  `existing_app_client_id`.
* An azqr image that contains the `--auth oidc` mode (`azqr_image` and `azqr_image_tag`, default
  `ghcr.io/azure/azqr:latest`). The public image only has it after the release that includes this change;
  pin `azqr_image_tag` to a release for repeatable deployments.
* Region with SRE Agent support (`swedencentral`, `eastus2`, `australiaeast`).

## Usage

```bash
cd infra
cp terraform.tfvars.example terraform.tfvars   # edit values
terraform init
terraform apply
```

Configure a remote state backend before shared use, see the
[deployment documentation](https://azure.github.io/azqr/docs/usage/mcp-server/#deploy-on-azure-container-apps).
The apply runs `scripts/configure-agent.sh`, which applies `agent/` to the agent data plane with
your `az` login (the deployer receives the SRE Agent Administrator role).

## Verify

1. `terraform output mcp_url`; an anonymous request returns 401.
2. Open the agent in the Azure SRE Agent portal and check that the `azqr-mcp` connector is Connected.
3. Chat with the `azqr-architect` subagent: "Assess subscription X and plan the fixes". It hands off
   to the reviewer, reporter and remediation planner.

## Notes and limits

* The managed-identity connector payload (`authType: AzureARM`) and the agent API version are preview
  shapes taken from the `az sre` CLI and the reference lab. Compare with a portal-created connector if
  the connector does not connect.
* Entra v2 tokens use the client ID as `aud`, v1 tokens use `api://<client-id>`; both are accepted.
* PostgreSQL accepts Microsoft Entra tokens only; the azqr managed identity is its administrator. The
  identity's client ID is passed as `AZURE_CLIENT_ID` so azqr selects it from the credential chain.
* The UI needs Easy Auth to supply an identity token in `X-MS-TOKEN-AAD-ID-TOKEN`, which only exists when
  the token store is on. The stable Container Apps API supports only a blob SAS URL for it, so a small
  storage account and a SAS secret (`token-store-sas`) are deployed for that purpose.
* Scans run one at a time per instance, so the apps are pinned to one replica.
* Any OIDC provider can protect azqr outside this deployment, see the MCP server documentation.

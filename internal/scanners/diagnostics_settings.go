// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package scanners

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Azure/azqr/internal/az"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/monitor/armmonitor"
	"github.com/rs/zerolog/log"
)

// DiagnosticSettingRecommendation holds the metadata for diagnostic settings recommendations
// extracted from each service scanner's rules.go file
type DiagnosticSettingRecommendation struct {
	RecommendationID string // The unique ID for this recommendation (e.g., "vwa-001")
	Recommendation   string // The recommendation text to display
	LearnMoreURL     string // URL to documentation for more information
}

// typesWithDiagnosticSettingsSupport maps Azure resource types (lowercase) to their diagnostic settings recommendations.
// Resources with nil values support diagnostic settings but don't have dedicated scanner rules (legacy/system resources).
// defaultDiagnosticSettingsDescription is the guidance shown for every diagnostic settings recommendation.
const defaultDiagnosticSettingsDescription = "Enable diagnostic settings to send platform logs and metrics to a Log Analytics workspace, storage account or event hub for troubleshooting, auditing and alerting."

var typesWithDiagnosticSettingsSupport = map[string]*DiagnosticSettingRecommendation{
	"microsoft.datafactory/factories": {
		RecommendationID: "adf-001",
		Recommendation:   "Azure Data Factory should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/data-factory/monitor-configure-diagnostics",
	},
	"microsoft.cdn/profiles": {
		RecommendationID: "afd-001",
		Recommendation:   "Azure FrontDoor should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/frontdoor/standard-premium/how-to-logs",
	},
	"microsoft.network/azurefirewalls": {
		RecommendationID: "afw-001",
		Recommendation:   "Azure Firewall should have diagnostic settings enabled",
		LearnMoreURL:     "https://docs.microsoft.com/en-us/azure/firewall/logs-and-metrics",
	},
	"microsoft.network/applicationgateways": {
		RecommendationID: "agw-005",
		Recommendation:   "Application Gateway: Monitor and Log the configurations and traffic",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/application-gateway/application-gateway-diagnostics#diagnostic-logging",
	},
	"microsoft.cognitiveservices/accounts": {
		RecommendationID: "aif-001",
		Recommendation:   "Service should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/event-hubs/monitor-event-hubs#collection-and-routing",
	},
	"microsoft.containerservice/managedclusters": {
		RecommendationID: "aks-001",
		Recommendation:   "AKS Cluster should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/aks/monitor-aks#collect-resource-logs",
	},
	"microsoft.apimanagement/service": {
		RecommendationID: "apim-001",
		Recommendation:   "APIM should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/api-management/api-management-howto-use-azure-monitor#resource-logs",
	},
	"microsoft.appconfiguration/configurationstores": {
		RecommendationID: "appcs-001",
		Recommendation:   "AppConfiguration should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/azure-app-configuration/monitor-app-configuration?tabs=portal",
	},
	"microsoft.analysisservices/servers": {
		RecommendationID: "as-001",
		Recommendation:   "Azure Analysis Service should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/analysis-services/analysis-services-logging",
	},
	"microsoft.web/serverfarms": {
		RecommendationID: "asp-001",
		Recommendation:   "Plan should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/azure-monitor/essentials/diagnostic-settings",
	},
	"microsoft.web/sites": {
		RecommendationID: "app-001",
		Recommendation:   "App should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/app-service/troubleshoot-diagnostic-logs#send-logs-to-azure-monitor",
	},
	"microsoft.app/managedenvironments": {
		RecommendationID: "cae-001",
		Recommendation:   "Container Apps Environment should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/container-apps/log-options#diagnostic-settings",
	},
	"microsoft.documentdb/databaseaccounts": {
		RecommendationID: "cosmos-001",
		Recommendation:   "CosmosDB should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/cosmos-db/monitor-resource-logs",
	},
	"microsoft.containerregistry/registries": {
		RecommendationID: "cr-001",
		Recommendation:   "ContainerRegistry should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/container-registry/monitor-service",
	},
	"microsoft.databricks/workspaces": {
		RecommendationID: "dbw-001",
		Recommendation:   "Azure Databricks should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/databricks/administration-guide/account-settings/audit-log-delivery",
	},
	"microsoft.kusto/clusters": {
		RecommendationID: "dec-001",
		Recommendation:   "Azure Data Explorer should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/data-explorer/using-diagnostic-logs",
	},
	"microsoft.eventgrid/domains": {
		RecommendationID: "evgd-001",
		Recommendation:   "Event Grid Domain should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/event-grid/diagnostic-logs",
	},
	"microsoft.eventhub/namespaces": {
		RecommendationID: "evh-001",
		Recommendation:   "Event Hub Namespace should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/event-hubs/monitor-event-hubs#collection-and-routing",
	},
	"microsoft.machinelearningservices/workspaces": {
		RecommendationID: "hub-006",
		Recommendation:   "Service should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/event-hubs/monitor-event-hubs#collection-and-routing",
	},
	"microsoft.keyvault/vaults": {
		RecommendationID: "kv-001",
		Recommendation:   "Key Vault should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/key-vault/general/monitor-key-vault",
	},
	"microsoft.network/loadbalancers": {
		RecommendationID: "lb-001",
		Recommendation:   "Load Balancer should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/load-balancer/monitor-load-balancer#creating-a-diagnostic-setting",
	},
	"microsoft.logic/workflows": {
		RecommendationID: "logic-001",
		Recommendation:   "Logic App should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/logic-apps/monitor-workflows-collect-diagnostic-data",
	},
	"microsoft.dbformariadb/servers": {
		RecommendationID: "maria-001",
		Recommendation:   "MariaDB should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/azure-monitor/essentials/diagnostic-settings",
	},
	"microsoft.dbformysql/servers": {
		RecommendationID: "mysql-001",
		Recommendation:   "Azure Database for MySQL - Single Server should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/mysql/single-server/concepts-monitoring#server-logs",
	},
	"microsoft.dbformysql/flexibleservers": {
		RecommendationID: "mysqlf-001",
		Recommendation:   "Azure Database for MySQL - Flexible Server should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/mysql/flexible-server/tutorial-query-performance-insights#set-up-diagnostics",
	},
	"microsoft.network/natgateways": {
		RecommendationID: "ng-001",
		Recommendation:   "NAT Gateway should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/nat-gateway/nat-metrics",
	},
	"microsoft.network/networksecuritygroups": {
		RecommendationID: "nsg-001",
		Recommendation:   "NSG should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/virtual-network/virtual-network-nsg-manage-log",
	},
	"microsoft.dbforpostgresql/servers": {
		RecommendationID: "psql-001",
		Recommendation:   "PostgreSQL should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/postgresql/single-server/concepts-server-logs#resource-logs",
	},
	"microsoft.dbforpostgresql/flexibleservers": {
		RecommendationID: "psqlf-001",
		Recommendation:   "PostgreSQL should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/postgresql/flexible-server/howto-configure-and-access-logs",
	},
	"microsoft.cache/redis": {
		RecommendationID: "redis-001",
		Recommendation:   "Redis should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/azure-cache-for-redis/cache-monitor-diagnostic-settings",
	},
	"microsoft.servicebus/namespaces": {
		RecommendationID: "sb-001",
		Recommendation:   "Service Bus should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/service-bus-messaging/monitor-service-bus#collection-and-routing",
	},
	"microsoft.signalrservice/signalr": {
		RecommendationID: "sigr-001",
		Recommendation:   "SignalR should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/azure-signalr/signalr-howto-diagnostic-logs",
	},
	"microsoft.sql/servers/databases": {
		RecommendationID: "sqldb-001",
		Recommendation:   "SQL Database should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/azure-monitor/essentials/diagnostic-settings",
	},
	"microsoft.search/searchservices": {
		RecommendationID: "srch-006",
		Recommendation:   "Azure AI Search should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/search/search-monitor-enable-logging",
	},
	"microsoft.storage/storageaccounts": {
		RecommendationID: "st-001",
		Recommendation:   "Storage should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/storage/blobs/monitor-blob-storage",
	},
	"microsoft.synapse/workspaces": {
		RecommendationID: "synw-001",
		Recommendation:   "Azure Synapse Workspace should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/data-factory/monitor-configure-diagnostics",
	},
	"microsoft.network/trafficmanagerprofiles": {
		RecommendationID: "traf-001",
		Recommendation:   "Traffic Manager should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/traffic-manager/traffic-manager-diagnostic-logs",
	},
	"microsoft.network/virtualnetworkgateways": {
		RecommendationID: "vgw-001",
		Recommendation:   "Virtual Network Gateway should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/vpn-gateway/monitor-vpn-gateway",
	},
	"microsoft.network/virtualnetworks": {
		RecommendationID: "vnet-001",
		Recommendation:   "Virtual Network should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/virtual-network/monitor-virtual-network#collection-and-routing",
	},
	"microsoft.network/virtualwans": {
		RecommendationID: "vwa-001",
		Recommendation:   "Virtual WAN should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/virtual-wan/monitor-virtual-wan",
	},
	"microsoft.signalrservice/webpubsub": {
		RecommendationID: "wps-001",
		Recommendation:   "Web Pub Sub should have diagnostic settings enabled",
		LearnMoreURL:     "https://learn.microsoft.com/en-us/azure/azure-web-pubsub/howto-troubleshoot-resource-logs",
	},
	// Legacy/system resource types that support diagnostic settings but don't have dedicated scanners with rules
	"microsoft.network/networkinterfaces":                       nil,
	"microsoft.network/routetables":                             nil,
	"microsoft.recoveryservices/vaults":                         nil,
	"specialized.workload/avd":                                  nil,
	"microsoft.compute/virtualmachines":                         nil,
	"microsoft.network/virtualnetworks/subnets":                 nil,
	"specialized.workload/hpc":                                  nil,
	"microsoft.automation/automationaccounts":                   nil,
	"microsoft.dashboard/grafana":                               nil,
	"microsoft.virtualmachineimages/imagetemplates":             nil,
	"microsoft.devices/iothubs":                                 nil,
	"microsoft.compute/disks":                                   nil,
	"microsoft.network/connections":                             nil,
	"microsoft.app/containerapps":                               nil,
	"microsoft.network/frontdoorwebapplicationfirewallpolicies": nil,
	"microsoft.batch/batchaccounts":                             nil,
	"microsoft.network/publicipaddresses":                       nil,
	"microsoft.sql/servers":                                     nil,
	"microsoft.sql/servers/elasticpools":                        nil,
	"microsoft.operationalinsights/workspaces":                  nil,
	"microsoft.insights/components":                             nil,
	"microsoft.compute/virtualmachinescalesets":                 nil,
	"microsoft.network/privateendpoints":                        nil,
	"microsoft.containerinstance/containergroups":               nil,
	"microsoft.resources/resourcegroups":                        nil,
	"microsoft.network/ipgroups":                                nil,
	"microsoft.compute/galleries":                               nil,
	"microsoft.network/privatednszones":                         nil,
	"microsoft.network/networkwatchers":                         nil,
	"microsoft.compute/availabilitysets":                        nil,
	"microsoft.web/connections":                                 nil,
	"microsoft.web/certificates":                                nil,
	"specialized.workload/sap":                                  nil,
}

// DiagnosticSettingsScanner - scanner for diagnostic settings
type DiagnosticSettingsScanner struct {
	httpClient  *az.HTTPClient
	scanContext *models.ScanParams
}

var (
	cachedRecommendations     map[string]map[string]models.GraphRecommendation
	cachedRecommendationsOnce sync.Once
)

// GetRecommendations returns all diagnostic settings recommendations grouped by resource type.
// The result is computed once and cached for the lifetime of the process.
func GetRecommendations() map[string]map[string]models.GraphRecommendation {
	cachedRecommendationsOnce.Do(func() {
		recommendations := make(map[string]map[string]models.GraphRecommendation, len(typesWithDiagnosticSettingsSupport))

		for resourceType, rec := range typesWithDiagnosticSettingsSupport {
			if rec == nil {
				continue // Skip legacy resource types without recommendation metadata
			}

			if recommendations[resourceType] == nil {
				recommendations[resourceType] = make(map[string]models.GraphRecommendation)
			}

			recommendations[resourceType][rec.RecommendationID] = models.GraphRecommendation{
				RecommendationID: rec.RecommendationID,
				ResourceType:     resourceType,
				Category:         string(models.CategoryMonitoringAndAlerting),
				Recommendation:   rec.Recommendation,
				LongDescription:  defaultDiagnosticSettingsDescription,
				Impact:           string(models.ImpactLow),
				LearnMoreLink: []struct {
					Name string `yaml:"name"`
					URL  string `yaml:"url"`
				}{
					{
						Name: "Diagnostic Settings",
						URL:  rec.LearnMoreURL,
					},
				},
				Source: "AZQR",
			}
		}
		cachedRecommendations = recommendations
	})
	return cachedRecommendations
}

// Init - Initializes the DiagnosticSettingsScanner
func (d *DiagnosticSettingsScanner) Init(cred azcore.TokenCredential, scanCtx *models.ScanParams) error {
	d.scanContext = scanCtx
	// Create HTTP client with built-in retry logic, authentication, and throttling
	d.httpClient = az.NewHTTPClient(cred, az.DefaultHTTPClientOptions(60*time.Second))
	return nil
}

// ListResourcesWithDiagnosticSettings returns a map of resource IDs that have diagnostic settings enabled
func (d *DiagnosticSettingsScanner) ListResourcesWithDiagnosticSettings(ctx context.Context, resources []*models.Resource) (map[string]bool, error) {
	res := map[string]bool{}

	// Filter resources to only include those that support diagnostic settings
	if len(resources) == 0 {
		log.Debug().Msg("No resources found to scan for diagnostic settings")
		return res, nil
	}
	filteredResources := []*string{}
	for _, resource := range resources {
		// Check if the resource type (in lowercase) supports diagnostic settings
		if _, ok := typesWithDiagnosticSettingsSupport[strings.ToLower(resource.Type)]; ok {
			filteredResources = append(filteredResources, &resource.ID)
		}
	}

	models.LogResourceTypeScan("Diagnostic Settings")

	if len(filteredResources) > 5000 {
		log.Warn().Msgf("%d resources detected. Scan will take longer than usual", len(filteredResources))
	}

	batches := int(math.Ceil(float64(len(filteredResources)) / 20))

	if batches == 0 {
		return res, nil
	}

	log.Debug().Msgf("Number of diagnostic setting batches: %d", batches)
	jobs := make(chan []*string, batches)
	ch := make(chan diagnosticBatchResult, batches)
	var wg sync.WaitGroup

	// Use 30 workers to balance throughput with ARM API rate limits
	// ARM limits: 3 req/sec sustained, 100 burst capacity
	// 30 workers allows efficient use of burst capacity while maintaining sustainable rate
	numWorkers := 30
	if batches < numWorkers {
		numWorkers = batches
	}
	for range numWorkers {
		go d.worker(ctx, jobs, ch, &wg)
	}
	wg.Add(batches)

	// Split filteredResources into batches of 20 items.
	batchSize := 20
	for i := 0; i < len(filteredResources); i += batchSize {
		j := i + batchSize
		if j > len(filteredResources) {
			j = len(filteredResources)
		}
		jobs <- filteredResources[i:j]
	}

	// Wait for all workers to finish
	close(jobs)
	wg.Wait()

	var firstErr error
	for range batches {
		batch := <-ch
		if batch.err != nil && firstErr == nil {
			firstErr = batch.err
		}
		for k, v := range batch.ids {
			res[k] = v
		}
	}
	if firstErr != nil {
		return nil, firstErr
	}

	return res, nil
}

// diagnosticBatchResult is one worker's outcome for a batch of resources.
type diagnosticBatchResult struct {
	ids map[string]bool
	err error
}

func (d *DiagnosticSettingsScanner) worker(ctx context.Context, jobs <-chan []*string, results chan<- diagnosticBatchResult, wg *sync.WaitGroup) {
	for ids := range jobs {
		results <- d.scanBatch(ctx, ids)
		wg.Done()
	}
}

func (d *DiagnosticSettingsScanner) scanBatch(ctx context.Context, ids []*string) diagnosticBatchResult {
	// doRequest now includes built-in retry logic via HTTPClient
	resp, err := d.doRequest(ctx, ids)
	if err != nil {
		return diagnosticBatchResult{err: fmt.Errorf("failed to get diagnostic settings: %w", err)}
	}
	asyncRes := map[string]bool{}
	for _, response := range resp.Responses {
		if response.HTTPStatusCode == http.StatusOK {
			var diagnosticSettings struct {
				Value []*armmonitor.ServiceDiagnosticSettingsResource `json:"value"`
			}
			if err := json.Unmarshal(response.Content, &diagnosticSettings); err != nil {
				return diagnosticBatchResult{err: fmt.Errorf("failed to unmarshal diagnostic settings response: %w", err)}
			}

			for _, diagnosticSetting := range diagnosticSettings.Value {
				if id, ok := parseResourceID(diagnosticSetting.ID); ok {
					asyncRes[id] = true
				}
			}
		}
	}
	return diagnosticBatchResult{ids: asyncRes}
}

// doRequest performs a batch request to retrieve diagnostic settings using the HTTP client with built-in retry logic.
func (d *DiagnosticSettingsScanner) doRequest(ctx context.Context, resourceIDs []*string) (*ArmBatchResponse, error) {
	// Build the batch endpoint URL
	resourceManagerEndpoint := az.GetResourceManagerEndpoint()
	batchURL := resourceManagerEndpoint + "/batch?api-version=2020-06-01"

	// Prepare the batch request payload
	batch := ArmBatchRequest{
		Requests: []ArmBatchRequestItem{},
	}
	for _, resourceID := range resourceIDs {
		batch.Requests = append(batch.Requests, ArmBatchRequestItem{
			HTTPMethod:  http.MethodGet,
			RelativeURL: *resourceID + "/providers/microsoft.insights/diagnosticSettings?api-version=2021-05-01-preview",
		})
	}

	// Marshal the batch request to JSON
	bodyBytes, err := json.Marshal(batch)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal batch request: %w", err)
	}

	// Create ReadSeekCloser for the request body
	readSeekCloser := &bytesReadSeekCloser{
		Reader: bytes.NewReader(bodyBytes),
	}

	// Send POST request using HTTPClient (handles auth, throttling, and retries)
	resp, err := d.httpClient.DoPostStream(ctx, batchURL, readSeekCloser)
	if err != nil {
		return nil, fmt.Errorf("batch request failed: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			log.Warn().Err(closeErr).Msg("Failed to close response body")
		}
	}()

	// Log quota information if available
	if quotaStr := resp.Header.Get("x-ms-ratelimit-remaining-tenant-reads"); quotaStr != "" {
		if quota, err := strconv.Atoi(quotaStr); err == nil {
			log.Debug().Msgf("ARM batch remaining quota: %d", quota)
			if quota == 0 {
				log.Debug().Msg("ARM batch quota limit reached")
			}
		}
	}

	// Decode response body directly from the stream — avoids buffering the full response.
	var result ArmBatchResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal batch response: %w", err)
	}

	return &result, nil
}

// parseResourceID returns the lowercased parent resource ID of a diagnostic setting ID.
// It returns false when the ID is nil or not a diagnostic setting ID.
func parseResourceID(diagnosticSettingID *string) (string, bool) {
	if diagnosticSettingID == nil {
		return "", false
	}
	id := *diagnosticSettingID
	i := strings.Index(id, "/providers/microsoft.insights/diagnosticSettings/")
	if i < 0 {
		return "", false
	}
	return strings.ToLower(id[:i]), true
}

// bytesReadSeekCloser wraps a bytes.Reader to implement io.ReadSeekCloser
// This allows the Azure SDK pipeline to seek back to the beginning for retries
type bytesReadSeekCloser struct {
	*bytes.Reader
}

// Close implements io.Closer (no-op for bytes.Reader)
func (b *bytesReadSeekCloser) Close() error {
	return nil
}

type (
	// ArmBatchRequest is the body of an ARM batch request.
	ArmBatchRequest struct {
		Requests []ArmBatchRequestItem `json:"requests"`
	}

	// ArmBatchRequestItem is a single request of an ARM batch.
	ArmBatchRequestItem struct {
		HTTPMethod  string `json:"httpMethod"`
		RelativeURL string `json:"relativeUrl"`
	}

	// ArmBatchResponse is the body of an ARM batch response.
	ArmBatchResponse struct {
		Responses []ArmBatchResponseItem `json:"responses"`
	}

	// ArmBatchResponseItem is the response to a single request of an ARM batch.
	ArmBatchResponseItem struct {
		HTTPStatusCode int             `json:"httpStatusCode"` // HTTP status code of the response
		Content        json.RawMessage `json:"content"`        // raw JSON; decoded directly into typed struct
	}
)

// Scan returns a result for each resource that supports diagnostic settings but has none configured.
func (d *DiagnosticSettingsScanner) Scan(ctx context.Context, resources []*models.Resource) ([]*models.GraphResult, error) {
	// Get diagnostic settings status for all resources
	diagResults, err := d.ListResourcesWithDiagnosticSettings(ctx, resources)
	if err != nil {
		if models.ShouldSkipError(err) {
			diagResults = map[string]bool{}
		} else {
			return nil, fmt.Errorf("failed to list resources with diagnostic settings: %w", err)
		}
	}

	// Get recommendations for all resource types
	recommendations := GetRecommendations()

	// Build results for resources WITHOUT diagnostic settings
	var results []*models.GraphResult
	for _, resource := range resources {
		resourceID := strings.ToLower(resource.ID)
		resourceType := strings.ToLower(resource.Type)

		// Skip resources that already have diagnostic settings enabled
		if diagResults[resourceID] {
			continue
		}

		if d.scanContext.Filters.Azqr.IsServiceExcluded(resource.ID) {
			continue
		}

		// Get the recommendation for this resource type
		recs, hasRecs := recommendations[resourceType]
		if !hasRecs {
			continue // Skip resource types without diagnostic settings recommendations
		}

		// Create a GraphResult for each recommendation (typically just one per resource type)
		for _, rec := range recs {
			// Extract learn more URL from LearnMoreLink
			learnURL := ""
			if len(rec.LearnMoreLink) > 0 {
				learnURL = rec.LearnMoreLink[0].URL
			}

			results = append(results, &models.GraphResult{
				RecommendationID:    rec.RecommendationID,
				ResourceType:        resource.Type,
				Recommendation:      rec.Recommendation,
				LongDescription:     rec.LongDescription,
				PotentialBenefits:   rec.PotentialBenefits,
				ResourceID:          resource.ID,
				SubscriptionID:      resource.SubscriptionID,
				ResourceGroup:       resource.ResourceGroup,
				Name:                resource.Name,
				Category:            models.CategoryMonitoringAndAlerting,
				Impact:              models.ImpactLow,
				Learn:               learnURL,
				AutomationAvailable: rec.AutomationAvailable,
				Source:              rec.Source,
			})
		}
	}

	return results, nil
}

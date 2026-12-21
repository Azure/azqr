-- +goose Up
CREATE TABLE sessions (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL,
  trigger TEXT NOT NULL,
  status TEXT NOT NULL,
  azqr_version TEXT,
  scan_params_json TEXT NOT NULL,
  started_at TEXT NOT NULL,
  finished_at TEXT,
  duration_ms INTEGER,
  error_message TEXT,
  scope_id TEXT,
  tenant_id TEXT,
  summary_json TEXT,
  heartbeat_at TEXT,
  resources_count INTEGER,
  impacted_resources INTEGER,
  impacted_high INTEGER,
  impacted_medium INTEGER,
  impacted_low INTEGER
);

CREATE INDEX idx_sessions_started_at ON sessions (started_at);
CREATE INDEX idx_sessions_status ON sessions (status);

CREATE TABLE session_stage_runs (
  session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
  stage_name TEXT NOT NULL,
  position INTEGER NOT NULL,
  status TEXT NOT NULL,
  duration_ms INTEGER,
  error_message TEXT,
  PRIMARY KEY (session_id, stage_name)
);

CREATE TABLE resources (
  session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
  resource_id TEXT NOT NULL,
  subscription_id TEXT,
  resource_group TEXT,
  type TEXT,
  location TEXT,
  name TEXT,
  sku_name TEXT,
  sku_tier TEXT,
  sku_family TEXT,
  sku_capacity INTEGER,
  kind TEXT,
  sla TEXT,
  tags_json TEXT,
  excluded INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (session_id, resource_id)
);

CREATE INDEX idx_resources_session_type ON resources (session_id, type);

CREATE TABLE recommendation_catalog (
  session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
  recommendation_id TEXT NOT NULL,
  source TEXT NOT NULL,
  category TEXT,
  impact TEXT,
  resource_type TEXT,
  recommendation TEXT,
  long_description TEXT,
  potential_benefits TEXT,
  learn_url TEXT,
  content_hash TEXT NOT NULL,
  first_seen_azqr_version TEXT,
  last_seen_azqr_version TEXT,
  PRIMARY KEY (session_id, recommendation_id)
);

CREATE TABLE recommendation_results (
  session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
  recommendation_id TEXT NOT NULL,
  resource_id TEXT NOT NULL,
  subscription_id TEXT,
  subscription_name TEXT,
  resource_group TEXT,
  name TEXT,
  tags TEXT,
  param1 TEXT,
  param2 TEXT,
  param3 TEXT,
  param4 TEXT,
  param5 TEXT,
  row_seq INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (session_id, recommendation_id, resource_id, row_seq),
  FOREIGN KEY (session_id, recommendation_id) REFERENCES recommendation_catalog (session_id, recommendation_id)
);

CREATE INDEX idx_recommendation_results_session ON recommendation_results (session_id);

CREATE TABLE advisor_results (
  session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
  recommendation_id TEXT NOT NULL,
  resource_id TEXT NOT NULL,
  subscription_id TEXT,
  subscription_name TEXT,
  type TEXT,
  name TEXT,
  category TEXT,
  impact TEXT,
  description TEXT,
  PRIMARY KEY (session_id, recommendation_id, resource_id)
);

CREATE TABLE defender_results (
  session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
  subscription_id TEXT NOT NULL,
  subscription_name TEXT,
  name TEXT NOT NULL,
  tier TEXT,
  PRIMARY KEY (session_id, subscription_id, name)
);

CREATE TABLE defender_recommendations (
  session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
  resource_id TEXT NOT NULL,
  recommendation_name TEXT NOT NULL,
  subscription_id TEXT,
  subscription_name TEXT,
  resource_group_name TEXT,
  resource_type TEXT,
  resource_name TEXT,
  category TEXT,
  recommendation_severity TEXT,
  action_description TEXT,
  remediation_description TEXT,
  az_portal_link TEXT,
  PRIMARY KEY (session_id, resource_id, recommendation_name)
);

CREATE TABLE azure_policy_results (
  session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
  resource_id TEXT NOT NULL,
  policy_assignment_id TEXT NOT NULL,
  subscription_id TEXT,
  subscription_name TEXT,
  policy_display_name TEXT,
  policy_description TEXT,
  compliance_state TEXT,
  type TEXT,
  name TEXT,
  resource_group_name TEXT,
  time_stamp TEXT,
  policy_definition_name TEXT,
  policy_definition_id TEXT NOT NULL DEFAULT '',
  policy_assignment_name TEXT,
  PRIMARY KEY (session_id, resource_id, policy_assignment_id, policy_definition_id)
);

CREATE TABLE arc_sql_results (
  session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
  azure_arc_server TEXT NOT NULL,
  sql_instance TEXT NOT NULL,
  subscription_id TEXT,
  subscription_name TEXT,
  status TEXT,
  resource_group TEXT,
  version TEXT,
  build TEXT,
  patch_level TEXT,
  edition TEXT,
  v_cores TEXT,
  license TEXT,
  dps_status TEXT,
  tel_status TEXT,
  defender_status TEXT,
  PRIMARY KEY (session_id, azure_arc_server, sql_instance)
);

CREATE TABLE cost_results (
  session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
  subscription_id TEXT NOT NULL,
  service_name TEXT NOT NULL,
  subscription_name TEXT,
  value TEXT,
  currency TEXT,
  from_date TEXT,
  to_date TEXT,
  PRIMARY KEY (session_id, subscription_id, service_name)
);

CREATE TABLE plugin_executions (
  session_id TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
  plugin_name TEXT NOT NULL,
  plugin_version TEXT,
  status TEXT NOT NULL,
  started_at TEXT,
  finished_at TEXT,
  error_message TEXT,
  PRIMARY KEY (session_id, plugin_name)
);

-- data is always written via encoding/json.Marshal (see Recorder.writePluginResults), so
-- it is guaranteed valid JSON at the application layer. The column intentionally omits a
-- CHECK (json_valid(data)) constraint: SQLite's json_valid() has no portable Postgres
-- equivalent, and this migration tree is shared by both dialects (goose applies it
-- verbatim regardless of backend).
CREATE TABLE plugin_result_rows (
  session_id TEXT NOT NULL,
  plugin_name TEXT NOT NULL,
  sheet_name TEXT NOT NULL,
  sheet_ordinal INTEGER NOT NULL DEFAULT 0,
  row_ordinal INTEGER NOT NULL,
  data TEXT NOT NULL,
  FOREIGN KEY (session_id, plugin_name) REFERENCES plugin_executions (session_id, plugin_name) ON DELETE CASCADE,
  PRIMARY KEY (session_id, plugin_name, sheet_name, row_ordinal)
);

-- One row per plugin sheet, written even when the sheet has no data rows, so header-only sheets
-- stay listed and LoadPluginSheet can tell an empty sheet from a missing one.
CREATE TABLE plugin_sheets (
  session_id TEXT NOT NULL,
  plugin_name TEXT NOT NULL,
  sheet_name TEXT NOT NULL,
  sheet_ordinal INTEGER NOT NULL DEFAULT 0,
  headers TEXT NOT NULL,
  FOREIGN KEY (session_id, plugin_name) REFERENCES plugin_executions (session_id, plugin_name) ON DELETE CASCADE,
  PRIMARY KEY (session_id, plugin_name, sheet_name)
);

CREATE INDEX idx_sessions_scope_started ON sessions (scope_id, started_at);
CREATE INDEX idx_recommendation_results_resource ON recommendation_results (session_id, resource_id);
CREATE INDEX idx_recommendation_results_subscription ON recommendation_results (session_id, subscription_id);
CREATE INDEX idx_resources_session_subscription ON resources (session_id, subscription_id);
CREATE INDEX idx_resources_session_group ON resources (session_id, resource_group);
CREATE INDEX idx_resources_session_location ON resources (session_id, location);
CREATE INDEX idx_recommendation_catalog_impact ON recommendation_catalog (impact);
CREATE INDEX idx_recommendation_catalog_category ON recommendation_catalog (category);
CREATE INDEX idx_advisor_results_subscription ON advisor_results (session_id, subscription_id);
CREATE INDEX idx_advisor_results_impact ON advisor_results (session_id, impact);
CREATE INDEX idx_defender_results_subscription ON defender_results (session_id, subscription_id);
CREATE INDEX idx_defender_recommendations_subscription ON defender_recommendations (session_id, subscription_id);
CREATE INDEX idx_defender_recommendations_severity ON defender_recommendations (session_id, recommendation_severity);
CREATE INDEX idx_azure_policy_results_subscription ON azure_policy_results (session_id, subscription_id);
CREATE INDEX idx_azure_policy_results_state ON azure_policy_results (session_id, compliance_state);
CREATE INDEX idx_arc_sql_results_subscription ON arc_sql_results (session_id, subscription_id);
CREATE INDEX idx_cost_results_subscription ON cost_results (session_id, subscription_id);

-- +goose Down
DROP TABLE plugin_sheets;
DROP TABLE plugin_result_rows;
DROP TABLE plugin_executions;
DROP TABLE cost_results;
DROP TABLE arc_sql_results;
DROP TABLE azure_policy_results;
DROP TABLE defender_recommendations;
DROP TABLE defender_results;
DROP TABLE advisor_results;
DROP TABLE recommendation_results;
DROP TABLE recommendation_catalog;
DROP TABLE resources;
DROP TABLE session_stage_runs;
DROP TABLE sessions;

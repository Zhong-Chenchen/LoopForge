-- Generic Webhook triggers for published LOOPs (issue #1514).
-- The API may also create these tables through incremental AutoMigrate in tests;
-- production upgrades should apply this script before enabling the endpoint.
CREATE TABLE IF NOT EXISTS webhook_triggers (
  id varchar(64) NOT NULL PRIMARY KEY,
  project_id varchar(64) NOT NULL,
  workflow_id varchar(64) NOT NULL,
  secret_hash varchar(64) NOT NULL,
  payload json NOT NULL,
  created_at timestamp NULL,
  updated_at timestamp NULL,
  KEY idx_webhook_triggers_project (project_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS webhook_events (
  trigger_id varchar(64) NOT NULL,
  event_hash varchar(64) NOT NULL,
  event_id text NOT NULL,
  run_id varchar(64) NOT NULL,
  created_at timestamp NOT NULL,
  PRIMARY KEY (trigger_id, event_hash),
  KEY idx_webhook_events_run (run_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

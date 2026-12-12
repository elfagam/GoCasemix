-- ==============================================================================
-- Migration 000001 Rollback: Drop all 20 tables in reverse dependency order
-- ==============================================================================

BEGIN;

DROP TABLE IF EXISTS coder_workload;
DROP TABLE IF EXISTS audit_findings;
DROP TABLE IF EXISTS reconciliation_items;
DROP TABLE IF EXISTS reconciliations;
DROP TABLE IF EXISTS idrg_parallel_cases;
DROP TABLE IF EXISTS coding_audits;
DROP TABLE IF EXISTS dpjp_queries;
DROP TABLE IF EXISTS claim_disputes;
DROP TABLE IF EXISTS claim_pendings;
DROP TABLE IF EXISTS claims;
DROP TABLE IF EXISTS sync_logs;
DROP TABLE IF EXISTS sync_checkpoints;
DROP TABLE IF EXISTS watchlist_rules;
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS public_holidays;
DROP TABLE IF EXISTS master_lists;
DROP TABLE IF EXISTS system_settings;
DROP TABLE IF EXISTS user_refresh_tokens;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS roles;

COMMIT;

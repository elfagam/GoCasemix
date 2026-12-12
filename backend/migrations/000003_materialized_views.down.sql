-- ==============================================================================
-- Migration 000003 Rollback: Drop all 8 Materialized Views
-- ==============================================================================

BEGIN;

DROP MATERIALIZED VIEW IF EXISTS mv_d14_coder_productivity;
DROP MATERIALIZED VIEW IF EXISTS mv_d09_d11_cost_los_readmisi;
DROP MATERIALIZED VIEW IF EXISTS mv_d08_dpjp_query_summary;
DROP MATERIALIZED VIEW IF EXISTS mv_d06_d07_idrg_severity;
DROP MATERIALIZED VIEW IF EXISTS mv_d05_coding_accuracy;
DROP MATERIALIZED VIEW IF EXISTS mv_d04_claim_aging;
DROP MATERIALIZED VIEW IF EXISTS mv_d03_pending_summary;
DROP MATERIALIZED VIEW IF EXISTS mv_d01_d02_claim_monthly;

COMMIT;

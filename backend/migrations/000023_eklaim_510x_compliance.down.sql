BEGIN;

DROP INDEX IF EXISTS idx_claims_eklaim_audit_flags_gin;
DROP INDEX IF EXISTS idx_claims_idrg_ungroupable_code;

ALTER TABLE claims
    DROP COLUMN IF EXISTS bpjs_claim_status_synced_at,
    DROP COLUMN IF EXISTS bpjs_claim_status,
    DROP COLUMN IF EXISTS eklaim_audit_flags,
    DROP COLUMN IF EXISTS idrg_ungroupable_code,
    DROP COLUMN IF EXISTS idrg_topup_total_tarif,
    DROP COLUMN IF EXISTS idrg_total_cost_weight,
    DROP COLUMN IF EXISTS idrg_kris_cost_weight,
    DROP COLUMN IF EXISTS idrg_cost_weight;

COMMIT;

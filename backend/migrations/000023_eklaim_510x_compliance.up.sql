BEGIN;

ALTER TABLE claims
    ADD COLUMN IF NOT EXISTS idrg_cost_weight NUMERIC(10,4),
    ADD COLUMN IF NOT EXISTS idrg_kris_cost_weight NUMERIC(10,4),
    ADD COLUMN IF NOT EXISTS idrg_total_cost_weight NUMERIC(10,4),
    ADD COLUMN IF NOT EXISTS idrg_topup_total_tarif BIGINT NOT NULL DEFAULT 0 CHECK (idrg_topup_total_tarif >= 0),
    ADD COLUMN IF NOT EXISTS idrg_ungroupable_code VARCHAR(16),
    ADD COLUMN IF NOT EXISTS eklaim_audit_flags JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS bpjs_claim_status VARCHAR(32),
    ADD COLUMN IF NOT EXISTS bpjs_claim_status_synced_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_claims_idrg_ungroupable_code
    ON claims (idrg_ungroupable_code)
    WHERE idrg_ungroupable_code IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_claims_eklaim_audit_flags_gin
    ON claims USING GIN (eklaim_audit_flags);

COMMIT;

-- ==============================================================================
-- Migration 000009 Down: Rollback iDRG Coder Operational Toolkit Foundation
-- ==============================================================================

BEGIN;

-- 1. Remove seeded system_settings
DELETE FROM system_settings
WHERE key IN ('idrg_guideline_version', 'idrg_guideline_updated_at', 'idrg_guideline_notes');

-- 2. Remove seeded master_lists
DELETE FROM master_lists
WHERE list_type IN ('JENIS_PENDING', 'SUMBER_PENYEBAB', 'TITIK_PENCEGAHAN');

-- 3. Drop new tables
DROP TABLE IF EXISTS ri_document_checklists;
DROP TABLE IF EXISTS coding_self_audits;

-- 4. Revert dpjp_queries extensions
DROP INDEX IF EXISTS idx_dpjp_queries_format;
ALTER TABLE dpjp_queries
    DROP COLUMN IF EXISTS etika_netral_confirmed,
    DROP COLUMN IF EXISTS jawaban_dpjp,
    DROP COLUMN IF EXISTS opsi_jawaban,
    DROP COLUMN IF EXISTS fakta_klinis,
    DROP COLUMN IF EXISTS format_query;

-- 5. Revert claim_pendings extensions
DROP INDEX IF EXISTS idx_pendings_prevention;
ALTER TABLE claim_pendings
    DROP COLUMN IF EXISTS lama_penyelesaian_hari,
    DROP COLUMN IF EXISTS pelajaran_untuk_tim,
    DROP COLUMN IF EXISTS titik_pencegahan,
    DROP COLUMN IF EXISTS sumber_penyebab,
    DROP COLUMN IF EXISTS jenis_pending;

COMMIT;

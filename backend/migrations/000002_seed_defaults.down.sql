-- ==============================================================================
-- Migration 000002 Rollback: Remove seeded default rows
-- ==============================================================================

BEGIN;

DELETE FROM sync_checkpoints WHERE worker_name IN ('WORKER_A_SIMRS', 'WORKER_B_EKLAIM', 'WORKER_C_VKLAIM');

DELETE FROM watchlist_rules WHERE code IN (
    'PENDING_OVERDUE', 'AGING_GT_60', 'DISPUTE_GT_60',
    'QUERY_GT_48H', 'AR_OVERDUE', 'FINDING_DUE_SOON'
);

DELETE FROM master_lists WHERE list_type IN (
    'SMF', 'PENDING_CATEGORY', 'UNIT_ASAL',
    'PENDING_CAUSE', 'JENJANG_KODER', 'SUMBER_TEMUAN'
);

DELETE FROM system_settings WHERE key IN (
    'target_pending_ratio_max_pct', 'target_coding_accuracy_min_pct', 'target_resume_24h_min_pct',
    'sla_pending_admin_koding_bdays', 'sla_pending_medis_bdays', 'sla_dpjp_telaah_pending_bdays',
    'sla_dpjp_query_hours', 'payment_due_days_after_ba', 'claim_expiry_days',
    'd04_green_max_days', 'd04_yellow_max_days', 'd04_orange_max_days', 'd04_red_max_days',
    'long_los_threshold_days', 'early_warning_days', 'enable_idrg'
);

DELETE FROM roles WHERE code IN (
    'ADMIN_IT', 'DIREKSI', 'KEPALA_PENJAMINAN', 'KETUA_SMF',
    'KODER', 'VERIFIKATOR', 'KEUANGAN'
);

COMMIT;

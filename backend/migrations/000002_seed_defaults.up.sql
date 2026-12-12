-- ==============================================================================
-- Migration 000002: Seed Default Roles, Settings, Master Lists, Watchlist & Workers
-- ==============================================================================

BEGIN;

-- 1. Seed 7 Standard RSAS Roles
INSERT INTO roles (code, name, description) VALUES
    ('ADMIN_IT',          'Administrator IT / SIMRS',     'Manajemen user, RBAC, pengaturan sistem, dan trigger worker sinkronisasi.'),
    ('DIREKSI',           'Direksi RSAS',                 'Akses baca seluruh dashboard eksekutif, audit log, dan ekspor laporan.'),
    ('KEPALA_PENJAMINAN', 'Kepala Instalasi Penjaminan',  'Pengelola operasional Casemix, pengaturan parameter, dan approval akhir rekonsiliasi.'),
    ('KETUA_SMF',         'Ketua SMF',                    'Akses baca dashboard analitik terbatas pada SMF masing-masing (row-level isolation).'),
    ('KODER',             'Koder Casemix',                'Input operasional pending, dispute, query DPJP, dan koding paralel iDRG.'),
    ('VERIFIKATOR',       'Verifikator Internal Casemix', 'Audit koding, verifikasi klaim, temuan audit D13, produktivitas D14, dan draft rekonsiliasi.'),
    ('KEUANGAN',          'Bagian Keuangan',              'Input pembayaran & verifikasi keuangan pada alur rekonsiliasi piutang D10.')
ON CONFLICT (code) DO NOTHING;

-- 2. Seed 16 Locked Default System Settings (erd_postgres.md Section 3)
INSERT INTO system_settings (key, value, value_type, category, description) VALUES
    ('target_pending_ratio_max_pct',   '5.0',   'NUMERIC',      'TARGET',       'Target rasio pending maksimal <= 5%'),
    ('target_coding_accuracy_min_pct', '95.0',  'NUMERIC',      'TARGET',       'Target akurasi koding >= 95% (D05)'),
    ('target_resume_24h_min_pct',      '90.0',  'NUMERIC',      'TARGET',       'Target resume medis RI <= 24 jam >= 90% (D12)'),
    ('sla_pending_admin_koding_bdays', '3',     'INT',          'SLA',          'Tenggat internal pending Admin/Koding (3 hari kerja)'),
    ('sla_pending_medis_bdays',        '5',     'INT',          'SLA',          'Tenggat internal pending Medis (5 hari kerja, selaras telaah DPJP)'),
    ('sla_dpjp_telaah_pending_bdays',  '2',     'INT',          'SLA',          'Sub-SLA telaah medis DPJP FRM-016 (2 hari kerja pertama dari 5 hari kerja)'),
    ('sla_dpjp_query_hours',           '48',    'INT',          'SLA',          'Batas respons query DPJP (48 jam) (D08)'),
    ('payment_due_days_after_ba',      '15',    'INT',          'SLA',          'Jangka waktu pembayaran pasca BA (15 hari kalender, sesuai PKS BPJS)'),
    ('claim_expiry_days',              '180',   'INT',          'D04_AGING',    'Batas kedaluwarsa klaim belum terkirim (180 hari kalender)'),
    ('d04_green_max_days',             '30',    'INT',          'D04_AGING',    'Hijau: 0-30 hari kalender'),
    ('d04_yellow_max_days',            '60',    'INT',          'D04_AGING',    'Kuning: 31-60 hari kalender'),
    ('d04_orange_max_days',            '120',   'INT',          'D04_AGING',    'Oranye: 61-120 hari kalender'),
    ('d04_red_max_days',               '180',   'INT',          'D04_AGING',    'Merah: 121-180 hari kalender; Kedaluwarsa: > 180 hari kalender'),
    ('long_los_threshold_days',        '10',    'INT',          'TARGET',       'Ambang LOS panjang rawat inap (D11)'),
    ('early_warning_days',             '14',    'INT',          'SLA',          'Hari peringatan dini temuan mendekati tenggat (watchlist)'),
    ('enable_idrg',                    'false', 'BOOL',         'FEATURE_FLAG', 'Override runtime feature flag iDRG (sinkron dengan env ENABLE_IDRG)')
ON CONFLICT (key) DO NOTHING;

-- 3. Seed Reference Master Lists (LIST)
INSERT INTO master_lists (list_type, code, label, sort_order) VALUES
    -- SMF RSAS
    ('SMF', 'PENYAKIT_DALAM', 'SMF Penyakit Dalam', 10),
    ('SMF', 'BEDAH',          'SMF Bedah',          20),
    ('SMF', 'OBGYN',          'SMF Obstetri & Ginekologi', 30),
    ('SMF', 'ANAK',           'SMF Ilmu Kesehatan Anak',   40),
    ('SMF', 'SARAF',          'SMF Neurologi / Saraf',     50),
    ('SMF', 'JANTUNG',        'SMF Jantung & Pembuluh Darah', 60),
    ('SMF', 'PARU',           'SMF Pulmonologi / Paru',    70),
    ('SMF', 'MATA',           'SMF Mata',                  80),
    ('SMF', 'THT',            'SMF THT-KL',                90),
    ('SMF', 'ORTHOPEDI',      'SMF Orthopedi & Traumatologi', 100),
    -- Kategori Pending
    ('PENDING_CATEGORY', 'ADMINISTRASI', 'Administrasi & Kelengkapan Berkas', 10),
    ('PENDING_CATEGORY', 'KODING',       'Koding ICD-10 / ICD-9-CM / Grouping', 20),
    ('PENDING_CATEGORY', 'MEDIS',        'Konfirmasi / Telaah Medis DPJP', 30),
    -- Unit Asal
    ('UNIT_ASAL', 'IGD',        'Instalasi Gawat Darurat', 10),
    ('UNIT_ASAL', 'RAWAT_INAP', 'Instalasi Rawat Inap',    20),
    ('UNIT_ASAL', 'RAWAT_JALAN','Instalasi Rawat Jalan',   30),
    ('UNIT_ASAL', 'OK',         'Instalasi Bedah Sentral', 40),
    ('UNIT_ASAL', 'ICU',        'ICU / NICU / PICU',       50),
    ('UNIT_ASAL', 'PENUNJANG',  'Laboratorium & Radiologi',60),
    ('UNIT_ASAL', 'CASEMIX',    'Unit Casemix / Koder',    70),
    -- Penyebab Pending Umum
    ('PENDING_CAUSE', 'RESUME_TIDAK_LENGKAP', 'Resume medis belum lengkap / belum TTE', 10),
    ('PENDING_CAUSE', 'PENUNJANG_KURANG',     'Hasil penunjang diagnostik tidak terlampir', 20),
    ('PENDING_CAUSE', 'KODE_DIAGNOSIS',       'Ketidaksesuaian kode diagnosis utama/sekunder', 30),
    ('PENDING_CAUSE', 'KODE_PROSEDUR',        'Ketidaksesuaian kode prosedur / tindakan', 40),
    ('PENDING_CAUSE', 'SEP_RUJUKAN',          'Ketidaksesuaian SEP / surat rujukan / eligibilitas', 50),
    ('PENDING_CAUSE', 'INDIKASI_RANAP',       'Klarifikasi indikasi medis rawat inap / LOS', 60),
    -- Jenjang Koder (D14)
    ('JENJANG_KODER', 'JUNIOR',      'Koder Junior',      10),
    ('JENJANG_KODER', 'MADYA',       'Koder Madya',       20),
    ('JENJANG_KODER', 'SENIOR',      'Koder Senior',      30),
    ('JENJANG_KODER', 'KOORDINATOR', 'Koordinator Koder', 40),
    -- Sumber Temuan Audit (D13)
    ('SUMBER_TEMUAN', 'AUDIT_INTERNAL', 'Audit Internal Casemix', 10),
    ('SUMBER_TEMUAN', 'SPI',            'Satuan Pemeriksaan Internal (SPI)', 20),
    ('SUMBER_TEMUAN', 'BPKP',           'BPKP / Inspektorat', 30),
    ('SUMBER_TEMUAN', 'BPJS',           'Verifikasi / Audit BPJS Kesehatan', 40),
    ('SUMBER_TEMUAN', 'TIM_PK_JKN',     'Tim Pencegahan Kecurangan JKN', 50)
ON CONFLICT (list_type, code) DO NOTHING;

-- 4. Seed Default Watchlist Rules (Tab Ringkasan)
INSERT INTO watchlist_rules (code, name, severity, threshold_val, unit, is_enabled) VALUES
    ('PENDING_OVERDUE',  'Klaim pending melewati tenggat internal',             'CRITICAL', 0,  'BUSINESS_DAYS', TRUE),
    ('AGING_GT_60',      'Klaim belum terkirim berumur > 60 hari kalender',     'CRITICAL', 60, 'CALENDAR_DAYS', TRUE),
    ('DISPUTE_GT_60',    'Klaim dispute masih proses > 60 hari kalender',       'WARNING',  60, 'CALENDAR_DAYS', TRUE),
    ('QUERY_GT_48H',     'Query DPJP terbuka melewati batas 48 jam',            'WARNING',  48, 'HOURS',         TRUE),
    ('AR_OVERDUE',       'Piutang klaim melewati tanggal jatuh tempo BA',       'CRITICAL', 0,  'CALENDAR_DAYS', TRUE),
    ('FINDING_DUE_SOON', 'Temuan audit mendekati atau melewati tenggat (<=14h)','WARNING',  14, 'CALENDAR_DAYS', TRUE)
ON CONFLICT (code) DO NOTHING;

-- 5. Seed Initial Sync Checkpoints for 3 Independent Workers
INSERT INTO sync_checkpoints (worker_name, last_status) VALUES
    ('WORKER_A_SIMRS',  'IDLE'),
    ('WORKER_B_EKLAIM', 'IDLE'),
    ('WORKER_C_VKLAIM', 'IDLE')
ON CONFLICT (worker_name) DO NOTHING;

COMMIT;

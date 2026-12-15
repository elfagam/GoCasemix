package repository

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rsas/gocasemix/backend/internal/auth"
	"github.com/rsas/gocasemix/backend/internal/calendar"
	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/worker"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
	"github.com/rsas/gocasemix/backend/internal/worker/vklaim"
)

type memClaim struct {
	simrs.DPJPCodes
	NoSEP                   string
	TglPulang               time.Time
	JenisRawat              string
	SMFCode                 string
	KelasRawat              string
	KodeDPJP                string
	BiayaRiilRS             int64
	LOSHari                 int16
	IsResume24Jam           *bool
	ResumeSignedAt          *time.Time
	IsReadmisi30Hari        bool
	HariSejakPulangTerakhir *int16
	SIMRSUpdatedAt          time.Time
	KodeKoder               string
	KelompokKasus           string
	INACBGCode              string
	SeverityINACBG          string
	TarifINACBG             int64
	TglKirimKlaim           *time.Time
	SendDateSource          string
	EKlaimSyncedAt          *time.Time
	IDRGGrouping
	IDRGEKlaimSyncedAt      *time.Time
	EKlaimCoding            *EKlaimCodingDetail
	IDRGCostWeight          *string
	IDRGKRISCostWeight      *string
	IDRGTotalCostWeight     *string
	IDRGTopupTotalTarif     int64
	IDRGUngroupableCode     *string
	EKlaimAuditFlags        []eklaim.ClinicalAuditFlag
	BPJSClaimStatus         string
	BPJSClaimStatusSyncedAt *time.Time
	StatusKlaim             string
	NilaiDiajukan      int64
	PernahPendingBPJS  bool
	NilaiDisetujui     int64
	TglVerifikasiBPJS  *time.Time
	VKlaimSyncedAt     *time.Time
}

// MemoryRepository provides a clean, thread-safe in-memory Repository fallback
// for local development and automated testing when DATABASE_URL is not configured.
type MemoryRepository struct {
	mu                sync.RWMutex
	users             map[int64]*UserRecord
	usersByName       map[string]*UserRecord
	nextUserID        int64
	refreshTokens     map[string]*RefreshTokenRecord // keyed by token_hash
	nextTokID         int64
	settings          map[string]SystemSetting
	masterLists       []MasterListRecord
	publicHolidays    []time.Time
	d04Snapshots      map[d04SnapshotScope]D04Snapshot
	claims            map[string]*memClaim
	pendings          []ClaimPendingRecord
	disputes          []ClaimDisputeRecord
	dpjpQueries       []DPJPQueryRecord
	dpjpVerifications []DPJPQueryVerification
	codingAudits      []CodingAuditRecord
	codingAuditCases  map[string]CodingAuditCase
	codingSelfAudits  []CodingSelfAuditRecord
	riDocChecklists   []RIDocumentChecklistRecord
	idrgParallels     []IDRGParallelRecord
	reconciliations   []ReconciliationRecord
	auditFindings     []AuditFindingRecord
	fraudReviews      []FraudReview
	coderWorkloads    []CoderWorkloadRecord
	nextOpID          int64
	checkpoints       map[string]worker.Checkpoint
	syncLogs          []worker.SyncLog
	auditLogs         []middleware.AuditEntry
	mvRefreshes       int
}

// NewMemoryRepository initializes an in-memory repository with default dev users,
// RSAS locked settings, and realistic Zero-PII sample claims.
func NewMemoryRepository() *MemoryRepository {
	r := &MemoryRepository{
		users:         make(map[int64]*UserRecord),
		usersByName:   make(map[string]*UserRecord),
		refreshTokens: make(map[string]*RefreshTokenRecord),
		nextTokID:     1,
		nextOpID:      1,
		settings:      make(map[string]SystemSetting),
		claims:        make(map[string]*memClaim),
		checkpoints:   make(map[string]worker.Checkpoint),
	}
	r.seedDefaults()
	return r
}

func (r *MemoryRepository) seedDefaults() {
	now := time.Now().UTC()
	// Pre-hash a standard local dev password once so startup stays fast.
	devHash, _ := auth.HashPassword("CasemixRSAS2027!")
	smfPD := "PENYAKIT_DALAM"
	smfBedah := "BEDAH"

	seedUsers := []UserRecord{
		{ID: 1, Username: "admin_it", FullName: "Administrator IT RSAS", PasswordHash: devHash, RoleCode: auth.RoleAdminIT, IsActive: true},
		{ID: 2, Username: "direksi", FullName: "Direktur Utama RSAS", PasswordHash: devHash, RoleCode: auth.RoleDireksi, IsActive: true},
		{ID: 3, Username: "kepala_penjaminan", FullName: "Kepala Instalasi Penjaminan", PasswordHash: devHash, RoleCode: auth.RoleKepalaPenjaminan, IsActive: true},
		{ID: 4, Username: "ketua_pd", FullName: "Ketua SMF Penyakit Dalam", PasswordHash: devHash, RoleCode: auth.RoleKetuaSMF, SMFCode: &smfPD, IsActive: true},
		{ID: 5, Username: "ketua_bedah", FullName: "Ketua SMF Bedah", PasswordHash: devHash, RoleCode: auth.RoleKetuaSMF, SMFCode: &smfBedah, IsActive: true},
		{ID: 6, Username: "koder_01", FullName: "Koder Casemix 01", PasswordHash: devHash, RoleCode: auth.RoleKoder, IsActive: true},
		{ID: 7, Username: "keuangan", FullName: "Staf Keuangan RSAS", PasswordHash: devHash, RoleCode: auth.RoleKeuangan, IsActive: true},
		{ID: 8, Username: "spi", FullName: "Satuan Pemeriksaan Internal", PasswordHash: devHash, RoleCode: auth.RoleSPI, IsActive: true},
		{ID: 9, Username: "verifikator", FullName: "Verifikator Internal Casemix", PasswordHash: devHash, RoleCode: auth.RoleVerifikator, IsActive: true},
	}
	for i := range seedUsers {
		u := seedUsers[i]
		u.CreatedAt = now
		u.UpdatedAt = now
		r.users[u.ID] = &u
		r.usersByName[u.Username] = &u
		if u.ID >= r.nextUserID {
			r.nextUserID = u.ID + 1
		}
	}

	defaultSettings := []SystemSetting{
		{Key: "target_pending_ratio_max_pct", Value: "5.0", ValueType: "NUMERIC", Category: "TARGET", Description: "Target rasio pending maksimal <= 5%", UpdatedAt: now},
		{Key: "target_coding_accuracy_min_pct", Value: "95.0", ValueType: "NUMERIC", Category: "TARGET", Description: "Target akurasi koding >= 95% (D05)", UpdatedAt: now},
		{Key: "target_resume_24h_min_pct", Value: "90.0", ValueType: "NUMERIC", Category: "TARGET", Description: "Target resume medis RI <= 24 jam >= 90% (D12)", UpdatedAt: now},
		{Key: "long_los_threshold_days", Value: "10", ValueType: "INT", Category: "TARGET", Description: "Ambang LOS panjang rawat inap (D11)", UpdatedAt: now},
		{Key: "d04_green_max_days", Value: "30", ValueType: "INT", Category: "D04_AGING", Description: "Hijau: 0-30 hari kalender", UpdatedAt: now},
		{Key: "d04_yellow_max_days", Value: "60", ValueType: "INT", Category: "D04_AGING", Description: "Kuning: 31-60 hari kalender", UpdatedAt: now},
		{Key: "d04_orange_max_days", Value: "120", ValueType: "INT", Category: "D04_AGING", Description: "Oranye: 61-120 hari kalender", UpdatedAt: now},
		{Key: "d04_red_max_days", Value: "180", ValueType: "INT", Category: "D04_AGING", Description: "Merah: 121-180 hari kalender", UpdatedAt: now},
		{Key: "sla_pending_admin_koding_bdays", Value: "3", ValueType: "INT", Category: "SLA", Description: "Tenggat internal pending Admin/Koding (3 hari kerja)", UpdatedAt: now},
		{Key: "sla_pending_medis_bdays", Value: "5", ValueType: "INT", Category: "SLA", Description: "Tenggat internal pending Medis (5 hari kerja)", UpdatedAt: now},
		{Key: "sla_dpjp_telaah_pending_bdays", Value: "2", ValueType: "INT", Category: "SLA", Description: "Sub-SLA telaah medis DPJP FRM-016 (2 hari kerja)", UpdatedAt: now},
		{Key: "sla_dpjp_query_hours", Value: "48", ValueType: "INT", Category: "SLA", Description: "Batas respons query DPJP (48 jam) (D08)", UpdatedAt: now},
		{Key: "payment_due_days_after_ba", Value: "15", ValueType: "INT", Category: "SLA", Description: "Jangka waktu pembayaran pasca BA (15 hari kalender)", UpdatedAt: now},
		{Key: "early_warning_days", Value: "14", ValueType: "INT", Category: "SLA", Description: "Hari peringatan dini temuan mendekati tenggat (14 hari kalender)", UpdatedAt: now},
		{Key: "enable_idrg", Value: "false", ValueType: "BOOL", Category: "FEATURE_FLAG", Description: "Override runtime feature flag iDRG", UpdatedAt: now},
		{Key: "idrg_guideline_version", Value: "Pedoman Koding iDRG RS v1.0 (Adaptasi Kemenkes)", ValueType: "STRING", Category: "IDRG_REF", Description: "Versi pedoman koding iDRG RS yang berlaku saat ini (Modul E)", UpdatedAt: now},
		{Key: "idrg_guideline_updated_at", Value: "2026-01-01", ValueType: "STRING", Category: "IDRG_REF", Description: "Tanggal pembaruan terakhir pedoman koding iDRG RS", UpdatedAt: now},
		{Key: "idrg_guideline_notes", Value: "Gunakan Kamus IM & kesepakatan komite medik RS sebagai acuan harian.", ValueType: "STRING", Category: "IDRG_REF", Description: "Catatan singkat kebijakan koding iDRG internal RS", UpdatedAt: now},
	}
	for _, s := range defaultSettings {
		r.settings[s.Key] = s
	}

	r.masterLists = []MasterListRecord{
		{ListType: "SMF", Code: "PENYAKIT_DALAM", Label: "SMF Penyakit Dalam", SortOrder: 10, IsActive: true},
		{ListType: "SMF", Code: "BEDAH", Label: "SMF Bedah", SortOrder: 20, IsActive: true},
		{ListType: "SMF", Code: "OBGYN", Label: "SMF Obstetri & Ginekologi", SortOrder: 30, IsActive: true},
		{ListType: "SMF", Code: "ANAK", Label: "SMF Ilmu Kesehatan Anak", SortOrder: 40, IsActive: true},
		{ListType: "SMF", Code: "SARAF", Label: "SMF Neurologi / Saraf", SortOrder: 50, IsActive: true},
		{ListType: "SMF", Code: "JANTUNG", Label: "SMF Jantung & Pembuluh Darah", SortOrder: 60, IsActive: true},
		{ListType: "SMF", Code: "PARU", Label: "SMF Pulmonologi / Paru", SortOrder: 70, IsActive: true},
		{ListType: "SMF", Code: "MATA", Label: "SMF Mata", SortOrder: 80, IsActive: true},
		{ListType: "SMF", Code: "THT", Label: "SMF THT-KL", SortOrder: 90, IsActive: true},
		{ListType: "SMF", Code: "ORTHOPEDI", Label: "SMF Orthopedi & Traumatologi", SortOrder: 100, IsActive: true},
		{ListType: "SMF", Code: "BEDAH_ONKOLOGI", Label: "SMF Bedah Onkologi", SortOrder: 110, IsActive: true},
		{ListType: "SMF", Code: "BEDAH_SARAF", Label: "SMF Bedah Saraf", SortOrder: 120, IsActive: true},
		{ListType: "SMF", Code: "BEDAH_VASKULER", Label: "SMF Bedah Vaskuler", SortOrder: 130, IsActive: true},
		{ListType: "SMF", Code: "BTKV", Label: "SMF Bedah Thoraks Kardiovaskular", SortOrder: 140, IsActive: true},
		{ListType: "SMF", Code: "GIGI_BEDAH_MULUT", Label: "SMF Gigi & Bedah Mulut", SortOrder: 150, IsActive: true},
		{ListType: "SMF", Code: "HEMODIALISA", Label: "Unit Hemodialisa", SortOrder: 160, IsActive: true},
		{ListType: "SMF", Code: "IGD", Label: "Instalasi Gawat Darurat", SortOrder: 170, IsActive: true},
		{ListType: "SMF", Code: "JIWA", Label: "SMF Kesehatan Jiwa / Psikiatri", SortOrder: 180, IsActive: true},
		{ListType: "SMF", Code: "KULIT_KELAMIN", Label: "SMF Kulit & Kelamin", SortOrder: 190, IsActive: true},
		{ListType: "SMF", Code: "ONKOLOGI_GINEKOLOGI", Label: "SMF Onkologi Ginekologi", SortOrder: 200, IsActive: true},
		{ListType: "SMF", Code: "REHAB_MEDIK", Label: "SMF Rehabilitasi Medik", SortOrder: 210, IsActive: true},
		{ListType: "SMF", Code: "UROLOGI", Label: "SMF Urologi", SortOrder: 220, IsActive: true},
		{ListType: "SMF", Code: "UMUM", Label: "SMF Umum / Lainnya", SortOrder: 230, IsActive: true},
		{ListType: "UNIT_ASAL", Code: "IGD", Label: "Instalasi Gawat Darurat", SortOrder: 10, IsActive: true},
		{ListType: "UNIT_ASAL", Code: "RAWAT_INAP", Label: "Instalasi Rawat Inap", SortOrder: 20, IsActive: true},
		{ListType: "UNIT_ASAL", Code: "RAWAT_JALAN", Label: "Instalasi Rawat Jalan", SortOrder: 30, IsActive: true},
		{ListType: "UNIT_ASAL", Code: "OK", Label: "Instalasi Bedah Sentral", SortOrder: 40, IsActive: true},
		{ListType: "UNIT_ASAL", Code: "ICU", Label: "ICU / NICU / PICU", SortOrder: 50, IsActive: true},
		{ListType: "UNIT_ASAL", Code: "PENUNJANG", Label: "Laboratorium & Radiologi", SortOrder: 60, IsActive: true},
		{ListType: "UNIT_ASAL", Code: "CASEMIX", Label: "Unit Casemix / Koder", SortOrder: 70, IsActive: true},
		{ListType: "JENIS_PENDING", Code: "KEKURANGAN_DOKUMEN", Label: "Kekurangan Dokumen / Berkas", SortOrder: 10, IsActive: true},
		{ListType: "JENIS_PENDING", Code: "DIAGNOSIS", Label: "Ketidaksesuaian Diagnosis (DU/DS)", SortOrder: 20, IsActive: true},
		{ListType: "JENIS_PENDING", Code: "PROSEDUR", Label: "Ketidaksesuaian Prosedur / Tindakan", SortOrder: 30, IsActive: true},
		{ListType: "JENIS_PENDING", Code: "ADMINISTRASI", Label: "Administrasi / SEP / Eligibilitas", SortOrder: 40, IsActive: true},
		{ListType: "JENIS_PENDING", Code: "BEDA_TAFSIR", Label: "Beda Tafsir Klinis / Aturan Koding", SortOrder: 50, IsActive: true},
		{ListType: "SUMBER_PENYEBAB", Code: "INTERNAL", Label: "Internal Rumah Sakit", SortOrder: 10, IsActive: true},
		{ListType: "SUMBER_PENYEBAB", Code: "EKSTERNAL", Label: "Eksternal (BPJS / Regulasi / Pasien)", SortOrder: 20, IsActive: true},
		{ListType: "TITIK_PENCEGAHAN", Code: "CEK_KELENGKAPAN_BERKAS", Label: "Cek Kelengkapan Berkas Pre-Koding", SortOrder: 10, IsActive: true},
		{ListType: "TITIK_PENCEGAHAN", Code: "PEMILIHAN_DIAGNOSIS", Label: "Pemilihan Diagnosis Utama & Sekunder", SortOrder: 20, IsActive: true},
		{ListType: "TITIK_PENCEGAHAN", Code: "QUERY_DPJP", Label: "Klarifikasi / Query DPJP Netral", SortOrder: 30, IsActive: true},
		{ListType: "TITIK_PENCEGAHAN", Code: "KESEPAKATAN_TIM", Label: "Kesepakatan Tim Casemix & Komite Medik", SortOrder: 40, IsActive: true},
		{ListType: "TITIK_PENCEGAHAN", Code: "INPUT_SISTEM", Label: "Ketelitian Input Sistem / E-Klaim", SortOrder: 50, IsActive: true},
		{ListType: "TITIK_PENCEGAHAN", Code: "LAINNYA", Label: "Titik Pencegahan Lainnya", SortOrder: 60, IsActive: true},
	}

	for _, wn := range []string{worker.WorkerASIMRS, worker.WorkerBEKlaim, worker.WorkerCVKlaim} {
		r.checkpoints[wn] = worker.Checkpoint{WorkerName: wn, LastStatus: "IDLE"}
	}

	// Seed Zero-PII sample claims for current year so local Wave 1 dashboards render immediately.
	y := now.Year()
	tTrue, tFalse := true, false
	sent := time.Date(y, 1, 15, 0, 0, 0, 0, time.UTC)
	sampleClaims := []*memClaim{
		{
			NoSEP: "1801R0010127V000001", TglPulang: time.Date(y, 1, 10, 0, 0, 0, 0, time.UTC),
			JenisRawat: "RI", SMFCode: "PENYAKIT_DALAM", KelasRawat: "KELAS_2", KodeDPJP: "DPJP-PD-01",
			BiayaRiilRS: 7200000, LOSHari: 5, IsResume24Jam: &tTrue, IsReadmisi30Hari: false,
			KelompokKasus: "Infeksi & Penyakit Dalam", TarifINACBG: 8500000, TglKirimKlaim: &sent,
			StatusKlaim: "LAYAK", NilaiDiajukan: 8700000, NilaiDisetujui: 8500000, SIMRSUpdatedAt: now, VKlaimSyncedAt: &now,
		},
		{
			NoSEP: "1801R0010127V000002", TglPulang: time.Date(y, 1, 12, 0, 0, 0, 0, time.UTC),
			JenisRawat: "RI", SMFCode: "BEDAH", KelasRawat: "KELAS_1", KodeDPJP: "DPJP-BD-01",
			BiayaRiilRS: 15000000, LOSHari: 12, IsResume24Jam: &tFalse, IsReadmisi30Hari: true,
			KelompokKasus: "Prosedur Bedah Mayor", TarifINACBG: 12000000, TglKirimKlaim: &sent,
			StatusKlaim: "PENDING", NilaiDiajukan: 12000000, NilaiDisetujui: 0, SIMRSUpdatedAt: now, VKlaimSyncedAt: &now,
		},
		{
			NoSEP: "1801R0010127V000003", TglPulang: time.Date(y, 2, 5, 0, 0, 0, 0, time.UTC),
			JenisRawat: "RI", SMFCode: "ANAK", KelasRawat: "KELAS_3", KodeDPJP: "DPJP-AN-01",
			BiayaRiilRS: 4100000, LOSHari: 4, IsResume24Jam: &tTrue, IsReadmisi30Hari: false,
			KelompokKasus: "Pediatri Infeksi", TarifINACBG: 4800000, TglKirimKlaim: &sent,
			StatusKlaim: "LAYAK", NilaiDiajukan: 4900000, NilaiDisetujui: 4800000, SIMRSUpdatedAt: now, VKlaimSyncedAt: &now,
		},
	}
	for _, c := range sampleClaims {
		r.claims[c.NoSEP] = c
	}

	r.seedWave2Defaults(now)
	r.seedWave3Defaults(now)
}

func cloneUserRecord(u *UserRecord) UserRecord {
	cp := *u
	if u.WhatsAppNumber != nil {
		number := *u.WhatsAppNumber
		cp.WhatsAppNumber = &number
	}
	if u.WhatsAppVerifiedAt != nil {
		verifiedAt := *u.WhatsAppVerifiedAt
		cp.WhatsAppVerifiedAt = &verifiedAt
	}
	if u.KodeDokterKhanza != nil {
		code := *u.KodeDokterKhanza
		cp.KodeDokterKhanza = &code
	}
	if u.EmployeeCode != nil {
		v := *u.EmployeeCode
		cp.EmployeeCode = &v
	}
	if u.SMFCode != nil {
		v := *u.SMFCode
		cp.SMFCode = &v
	}
	if u.KodeKoder != nil {
		v := *u.KodeKoder
		cp.KodeKoder = &v
	}
	if u.FRM024Ref != nil {
		v := *u.FRM024Ref
		cp.FRM024Ref = &v
	}
	if u.LastLoginAt != nil {
		v := *u.LastLoginAt
		cp.LastLoginAt = &v
	}
	if u.LastAccessReviewAt != nil {
		v := *u.LastAccessReviewAt
		cp.LastAccessReviewAt = &v
	}
	return cp
}

func (r *MemoryRepository) GetUserByUsername(_ context.Context, username string) (*UserRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	u, ok := r.usersByName[username]
	if !ok {
		return nil, ErrNotFound
	}
	cp := cloneUserRecord(u)
	return &cp, nil
}

func (r *MemoryRepository) GetUserByID(_ context.Context, id int64) (*UserRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	u, ok := r.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := cloneUserRecord(u)
	return &cp, nil
}

func (r *MemoryRepository) UpdateUserLastLogin(_ context.Context, userID int64, ts time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u, ok := r.users[userID]; ok {
		t := ts
		u.LastLoginAt = &t
		u.UpdatedAt = time.Now().UTC()
	}
	return nil
}

func (r *MemoryRepository) ListUsers(_ context.Context, filter UserFilter) ([]UserRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	search := strings.ToLower(strings.TrimSpace(filter.Search))
	roleCode := strings.TrimSpace(filter.RoleCode)

	out := make([]UserRecord, 0, len(r.users))
	for _, u := range r.users {
		if roleCode != "" && u.RoleCode != roleCode {
			continue
		}
		if filter.IsActive != nil && u.IsActive != *filter.IsActive {
			continue
		}
		if search != "" {
			emp := ""
			if u.EmployeeCode != nil {
				emp = *u.EmployeeCode
			}
			ref := ""
			if u.FRM024Ref != nil {
				ref = *u.FRM024Ref
			}
			if !strings.Contains(strings.ToLower(u.Username), search) &&
				!strings.Contains(strings.ToLower(u.FullName), search) &&
				!strings.Contains(strings.ToLower(emp), search) &&
				!strings.Contains(strings.ToLower(ref), search) {
				continue
			}
		}
		out = append(out, cloneUserRecord(u))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (r *MemoryRepository) CreateUser(_ context.Context, input CreateUserInput) (*UserRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.usersByName[input.Username]; exists {
		return nil, ErrConflict
	}
	for existingName := range r.usersByName {
		if strings.EqualFold(existingName, input.Username) {
			return nil, ErrConflict
		}
	}

	if r.dpjpCodeInUse(input.RoleCode, input.KodeDokterKhanza, 0) {
		return nil, ErrConflict
	}

	now := time.Now().UTC()
	if r.nextUserID <= 0 {
		r.nextUserID = 1
	}
	u := &UserRecord{
		DPJPContact:      input.DPJPContact,
		ID:               r.nextUserID,
		Username:         input.Username,
		FullName:         input.FullName,
		EmployeeCode:     input.EmployeeCode,
		PasswordHash:     input.PasswordHash,
		RoleCode:         input.RoleCode,
		SMFCode:          input.SMFCode,
		KodeKoder:        input.KodeKoder,
		KodeDokterKhanza: input.KodeDokterKhanza,
		IsActive:         input.IsActive,
		FRM024Ref:        input.FRM024Ref,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	r.nextUserID++
	stored := cloneUserRecord(u)
	r.users[stored.ID] = &stored
	r.usersByName[stored.Username] = &stored

	cp := cloneUserRecord(&stored)
	return &cp, nil
}

func (r *MemoryRepository) UpdateUser(_ context.Context, id int64, input UpdateUserInput) (*UserRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	u, ok := r.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	if r.dpjpCodeInUse(input.RoleCode, input.KodeDokterKhanza, id) {
		return nil, ErrConflict
	}
	u.FullName = input.FullName
	u.DPJPContact = input.DPJPContact
	u.KodeDokterKhanza = input.KodeDokterKhanza
	if input.EmployeeCode != nil {
		v := *input.EmployeeCode
		u.EmployeeCode = &v
	} else {
		u.EmployeeCode = nil
	}
	u.RoleCode = input.RoleCode
	if input.SMFCode != nil {
		v := *input.SMFCode
		u.SMFCode = &v
	} else {
		u.SMFCode = nil
	}
	if input.KodeKoder != nil {
		v := *input.KodeKoder
		u.KodeKoder = &v
	} else {
		u.KodeKoder = nil
	}
	u.IsActive = input.IsActive
	if input.FRM024Ref != nil {
		v := *input.FRM024Ref
		u.FRM024Ref = &v
	} else {
		u.FRM024Ref = nil
	}
	if input.LastAccessReviewAt != nil {
		v := *input.LastAccessReviewAt
		u.LastAccessReviewAt = &v
	} else {
		u.LastAccessReviewAt = nil
	}
	u.UpdatedAt = time.Now().UTC()

	cp := cloneUserRecord(u)
	return &cp, nil
}

func (r *MemoryRepository) UpdateUserPassword(_ context.Context, id int64, newHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	u, ok := r.users[id]
	if !ok {
		return ErrNotFound
	}
	u.PasswordHash = newHash
	u.UpdatedAt = time.Now().UTC()
	return nil
}

func (r *MemoryRepository) CountActiveUsersByRole(_ context.Context, roleCode string) (int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	count := 0
	for _, u := range r.users {
		if u.RoleCode == roleCode && u.IsActive {
			count++
		}
	}
	return count, nil
}

func (r *MemoryRepository) CreateRefreshToken(_ context.Context, tok RefreshTokenRecord) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	tok.ID = r.nextTokID
	r.nextTokID++
	cp := tok
	r.refreshTokens[tok.TokenHash] = &cp
	return tok.ID, nil
}

func (r *MemoryRepository) GetRefreshTokenByHash(_ context.Context, tokenHash string) (*RefreshTokenRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.refreshTokens[tokenHash]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *rec
	return &cp, nil
}

func (r *MemoryRepository) RotateRefreshToken(_ context.Context, oldID int64, newTok RefreshTokenRecord) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	newTok.ID = r.nextTokID
	r.nextTokID++
	cp := newTok
	r.refreshTokens[newTok.TokenHash] = &cp

	now := time.Now().UTC()
	for _, rec := range r.refreshTokens {
		if rec.ID == oldID {
			rec.RevokedAt = &now
			rec.ReplacedByID = &newTok.ID
			break
		}
	}
	return newTok.ID, nil
}

func (r *MemoryRepository) RevokeRefreshTokenByHash(_ context.Context, tokenHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rec, ok := r.refreshTokens[tokenHash]; ok && rec.RevokedAt == nil {
		now := time.Now().UTC()
		rec.RevokedAt = &now
	}
	return nil
}

func (r *MemoryRepository) RevokeRefreshTokenFamily(_ context.Context, familyID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	for _, rec := range r.refreshTokens {
		if rec.TokenFamilyID == familyID && rec.RevokedAt == nil {
			rec.RevokedAt = &now
		}
	}
	return nil
}

func (r *MemoryRepository) RevokeAllUserRefreshTokens(_ context.Context, userID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	for _, rec := range r.refreshTokens {
		if rec.UserID == userID && rec.RevokedAt == nil {
			rec.RevokedAt = &now
		}
	}
	return nil
}

func (r *MemoryRepository) InsertAuditLog(_ context.Context, entry middleware.AuditEntry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.auditLogs = append(r.auditLogs, entry)
	return nil
}

// AuditLogsCount returns the number of recorded immutable audit entries (for tests).
func (r *MemoryRepository) AuditLogsCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.auditLogs)
}

// MVRefreshCount returns the number of MV refreshes invoked (for tests).
func (r *MemoryRepository) MVRefreshCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.mvRefreshes
}

func (r *MemoryRepository) UpsertClaimFromSIMRS(_ context.Context, ep simrs.SIMRSEpisode) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.claims[ep.NoSEP]
	if !ok {
		c = &memClaim{NoSEP: ep.NoSEP, StatusKlaim: "BELUM_KIRIM"}
		r.claims[ep.NoSEP] = c
	}
	c.TglPulang = ep.TglPulang
	c.JenisRawat = ep.JenisRawat
	c.SMFCode = ep.SMFCode
	c.KelasRawat = ep.KelasRawat
	if ep.SumberKodeDPJP != "" || c.KodeDPJP != ep.KodeDPJP {
		c.DPJPCodes = ep.DPJPCodes
	}
	c.KodeDPJP = ep.KodeDPJP
	c.BiayaRiilRS = ep.BiayaRiilRS
	c.LOSHari = ep.LOSHari
	c.IsResume24Jam = ep.IsResume24Jam
	c.ResumeSignedAt = ep.ResumeSignedAt
	c.IsReadmisi30Hari = ep.IsReadmisi30Hari
	c.HariSejakPulangTerakhir = ep.HariSejakPulangTerakhir
	c.SIMRSUpdatedAt = ep.SIMRSUpdatedAt
	return nil
}

func (r *MemoryRepository) ListPendingEKlaimSEPs(_ context.Context, limit int) ([]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if limit <= 0 {
		limit = 500
	}
	now := time.Now()
	earliestDischarge := calendar.DateKey(now.AddDate(0, 0, -eklaimDispatchRecheckDays))
	recheckBefore := now.Add(-eklaimDispatchRecheckAge)
	var pending, rechecks []*memClaim
	for _, c := range r.claims {
		if c.EKlaimSyncedAt == nil || c.SIMRSUpdatedAt.After(*c.EKlaimSyncedAt) {
			pending = append(pending, c)
		} else if !c.EKlaimSyncedAt.After(recheckBefore) && c.TglPulang.Format(time.DateOnly) >= earliestDischarge &&
			!c.hasBPJSMonitorRecord() && !c.hasBPJSSendDate() {
			rechecks = append(rechecks, c)
		}
	}
	newestFirst := func(a, b *memClaim) bool {
		if !a.TglPulang.Equal(b.TglPulang) {
			return a.TglPulang.After(b.TglPulang)
		}
		if !a.SIMRSUpdatedAt.Equal(b.SIMRSUpdatedAt) {
			return a.SIMRSUpdatedAt.After(b.SIMRSUpdatedAt)
		}
		return a.NoSEP < b.NoSEP
	}
	sort.Slice(pending, func(i, j int) bool { return newestFirst(pending[i], pending[j]) })
	sort.Slice(rechecks, func(i, j int) bool {
		a, b := rechecks[i], rechecks[j]
		if !a.EKlaimSyncedAt.Equal(*b.EKlaimSyncedAt) {
			return a.EKlaimSyncedAt.Before(*b.EKlaimSyncedAt)
		}
		return newestFirst(a, b)
	})
	pending = pending[:min(limit, len(pending))]
	recheckSlots := min(limit-len(pending), eklaimDispatchRecheckLimit, len(rechecks))
	out := make([]string, 0, len(pending)+recheckSlots)
	for _, c := range pending {
		out = append(out, c.NoSEP)
	}
	for _, c := range rechecks[:recheckSlots] {
		out = append(out, c.NoSEP)
	}
	return out, nil
}

func (r *MemoryRepository) UpdateClaimFromEKlaim(_ context.Context, res eklaim.EKlaimGroupingResult, enableIDRG bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.claims[res.NoSEP]
	if !ok {
		return nil
	}
	if v := truncateRunes(res.KodeKoder, 32); v != "" {
		c.KodeKoder = v
	}
	if v := truncateRunes(res.KelompokKasus, 120); v != "" {
		c.KelompokKasus = v
	}
	if v := truncateRunes(res.INACBGCode, 32); v != "" {
		c.INACBGCode = v
	}
	if v := strings.TrimSpace(res.SeverityINACBG); v != "" {
		c.SeverityINACBG = v
	}
	if res.TarifINACBG > 0 {
		c.TarifINACBG = res.TarifINACBG
	}
	if res.TglKirimKlaim != nil && (c.SendDateSource == "" || res.SendDateSource == eklaim.SendSourceBPJS ||
		(res.SendDateSource != "" && c.SendDateSource != eklaim.SendSourceBPJS)) {
		t := *res.TglKirimKlaim
		c.TglKirimKlaim = &t
		c.SendDateSource = res.SendDateSource
	}
	now := time.Now().UTC()
	if grouping := verifiedEKlaimIDRG(res, enableIDRG); grouping.IDRGCode != "" {
		c.IDRGGrouping = grouping
		c.IDRGEKlaimSyncedAt = &now
	}
	if res.TglKirimKlaim != nil && c.StatusKlaim == "BELUM_KIRIM" {
		c.StatusKlaim = "TERKIRIM"
	}
	mergeEKlaimCoding(c, res.Coding, now)
	if cols, err := extractEKlaim510xColumns(res, enableIDRG); err == nil {
		applyEKlaim510xColumnsToMemClaim(c, cols)
	}
	c.EKlaimSyncedAt = &now
	return nil
}

func (r *MemoryRepository) UpdateClaimFromVKlaim(_ context.Context, rec vklaim.VKlaimRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.claims[rec.NoSEP]
	if !ok {
		return nil
	}
	c.PernahPendingBPJS = c.PernahPendingBPJS || c.StatusKlaim == "PENDING" || rec.StatusKlaim == "PENDING" || rec.PernahPending
	c.StatusKlaim = rec.StatusKlaim
	if rec.NilaiDiajukan != nil {
		c.NilaiDiajukan = *rec.NilaiDiajukan
	}
	c.NilaiDisetujui = rec.NilaiDisetujui
	c.TglVerifikasiBPJS = rec.TglVerifikasiBPJS
	if c.EKlaimSyncedAt == nil && c.TarifINACBG == 0 && rec.TarifINACBG > 0 {
		c.TarifINACBG = rec.TarifINACBG
	}
	if c.INACBGCode == "" && strings.TrimSpace(rec.INACBGCode) != "" {
		c.INACBGCode = strings.TrimSpace(rec.INACBGCode)
	}
	now := time.Now().UTC()
	c.VKlaimSyncedAt = &now
	return nil
}

func (r *MemoryRepository) GetCheckpoint(_ context.Context, workerName string) (worker.Checkpoint, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if cp, ok := r.checkpoints[workerName]; ok {
		return cp, nil
	}
	return worker.Checkpoint{WorkerName: workerName, LastStatus: "IDLE"}, nil
}

func (r *MemoryRepository) SaveCheckpoint(_ context.Context, cp worker.Checkpoint) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checkpoints[cp.WorkerName] = cp
	return nil
}

func (r *MemoryRepository) CreateSyncLog(_ context.Context, l worker.SyncLog) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	l.ID = int64(len(r.syncLogs) + 1)
	r.syncLogs = append(r.syncLogs, l)
	return l.ID, nil
}

func (r *MemoryRepository) FinishSyncLog(_ context.Context, l worker.SyncLog) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.syncLogs {
		if r.syncLogs[i].ID == l.ID {
			r.syncLogs[i] = l
			return nil
		}
	}
	return nil
}

func (r *MemoryRepository) ListSyncCheckpoints(_ context.Context) ([]worker.Checkpoint, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]worker.Checkpoint, 0, len(r.checkpoints))
	for _, cp := range r.checkpoints {
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].WorkerName < out[j].WorkerName })
	return out, nil
}

func (r *MemoryRepository) ListRecentSyncLogs(_ context.Context, limit int) ([]worker.SyncLog, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if limit <= 0 {
		limit = 20
	}
	n := len(r.syncLogs)
	out := make([]worker.SyncLog, 0, limit)
	for i := n - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, r.syncLogs[i])
	}
	return out, nil
}

func (r *MemoryRepository) RefreshMaterializedViews(_ context.Context, _ []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mvRefreshes++
	return nil
}

func (r *MemoryRepository) ListSettings(_ context.Context) ([]SystemSetting, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]SystemSetting, 0, len(r.settings))
	for _, s := range r.settings {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (r *MemoryRepository) UpsertSettings(_ context.Context, updates map[string]string, _ *int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	for k, v := range updates {
		if s, ok := r.settings[k]; ok {
			s.Value = v
			s.UpdatedAt = now
			r.settings[k] = s
		}
	}
	return nil
}

func (r *MemoryRepository) ListMasterLists(_ context.Context, listType string) ([]MasterListRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	lt := strings.ToUpper(strings.TrimSpace(listType))
	out := make([]MasterListRecord, 0, len(r.masterLists))
	for _, item := range r.masterLists {
		if !item.IsActive {
			continue
		}
		if lt != "" && item.ListType != lt {
			continue
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ListType != out[j].ListType {
			return out[i].ListType < out[j].ListType
		}
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].Code < out[j].Code
	})
	return out, nil
}

func effectiveTarifINACBG(c *memClaim) int64 {
	if c.TarifINACBG > 0 {
		return c.TarifINACBG
	}
	return c.NilaiDisetujui
}

func matchesClaimFilter(c *memClaim, f DashboardFilter) bool {
	if f.Tahun > 0 && c.TglPulang.Year() != f.Tahun {
		return false
	}
	if f.Bulan != nil && int(c.TglPulang.Month()) != *f.Bulan {
		return false
	}
	if f.JenisRawat != "" && c.JenisRawat != f.JenisRawat {
		return false
	}
	if f.SMFCode != "" && c.SMFCode != f.SMFCode {
		return false
	}
	return true
}

func (c *memClaim) hasBPJSSendDate() bool {
	return c.TglKirimKlaim != nil && c.SendDateSource == eklaim.SendSourceBPJS
}

func (c *memClaim) hasBPJSMonitorRecord() bool {
	return c.VKlaimSyncedAt != nil && c.StatusKlaim != "BELUM_KIRIM"
}

func (c *memClaim) summaryStatus() string {
	switch {
	case c.hasBPJSMonitorRecord():
		return c.StatusKlaim
	case c.hasBPJSSendDate():
		return "TERKIRIM"
	case c.TglKirimKlaim != nil || c.StatusKlaim != "BELUM_KIRIM":
		return metrics.StatusUnconfirmedSubmission
	default:
		return "BELUM_KIRIM"
	}
}

func (r *MemoryRepository) QueryDashboardSummary(_ context.Context, filter DashboardFilter) (metrics.D01Input, []metrics.D02RawRow, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	today := time.Now().Format(time.DateOnly)
	registered := make(map[string]bool)
	feedbackRecorded := make(map[string]bool)
	for _, p := range r.pendings {
		registered[p.NoSEP] = true
		if p.TglUmpanBalik <= today {
			feedbackRecorded[p.NoSEP] = true
		}
	}
	var rows []metrics.D02RawRow
	for _, c := range r.claims {
		if !matchesClaimFilter(c, filter) {
			continue
		}
		status := c.summaryStatus()
		row := metrics.D02RawRow{
			Tahun: c.TglPulang.Year(), Bulan: int(c.TglPulang.Month()), StatusKlaim: status, Count: 1,
			Nominal: effectiveTarifINACBG(c), SubmittedNominal: c.NilaiDiajukan,
		}
		if c.hasBPJSMonitorRecord() {
			row.ApprovedNominal = c.NilaiDisetujui
		}
		if c.TglKirimKlaim != nil && c.SendDateSource == "" {
			row.UnknownSendDateSourceCount = 1
		}
		if c.NilaiDiajukan > 0 {
			row.SubmittedAmountCount = 1
		}
		if status == "TIDAK_LAYAK" || (status == "LAYAK" && c.NilaiDisetujui > 0) {
			row.FinalVerificationCount = 1
		}
		if status == "PENDING" && !registered[c.NoSEP] {
			row.PendingWithoutRegister = 1
		}
		if c.StatusKlaim == "PENDING" || c.PernahPendingBPJS || feedbackRecorded[c.NoSEP] {
			row.EverPendingCount = 1
		}
		if c.JenisRawat == "RI" {
			row.InpatientCount = 1
			if c.IsResume24Jam != nil {
				row.ResumeEligible = 1
				if *c.IsResume24Jam {
					row.ResumeOnTime = 1
				}
			}
		}
		rows = append(rows, row)
	}

	in := metrics.AggregateD01Claims(rows)
	for _, a := range r.codingAudits {
		if filter.Tahun > 0 && a.Tahun != filter.Tahun {
			continue
		}
		if filter.Bulan != nil && a.Bulan != *filter.Bulan {
			continue
		}
		if filter.SMFCode != "" && a.SMFCode != filter.SMFCode {
			continue
		}
		in.AuditSampel += int64(a.Sampel)
		in.AuditBenar += int64(a.Benar)
	}
	return in, rows, nil
}

func (r *MemoryRepository) QueryD11Rows(_ context.Context, filter DashboardFilter, longLOSThreshold int) ([]metrics.D11SMFInput, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if filter.JenisRawat == "RJ" {
		return nil, nil
	}
	asOf := costDate(filter.AsOfDate)
	riFilter := filter
	riFilter.JenisRawat = "RI"
	bySMF := make(map[string]*metrics.D11SMFInput)
	for _, c := range r.claims {
		if !matchesClaimFilter(c, riFilter) || c.TglPulang.Format(time.DateOnly) > asOf {
			continue
		}
		agg, ok := bySMF[c.SMFCode]
		if !ok {
			agg = &metrics.D11SMFInput{SMFCode: c.SMFCode}
			bySMF[c.SMFCode] = agg
		}
		agg.TotalRI++
		agg.SumLOSHari += int64(c.LOSHari)
		if int(c.LOSHari) > longLOSThreshold {
			agg.CountLOSPanjang++
		}
		if c.IsReadmisi30Hari {
			agg.CountReadmisi30++
		}
	}
	out := make([]metrics.D11SMFInput, 0, len(bySMF))
	for _, v := range bySMF {
		out = append(out, *v)
	}
	return out, nil
}

func (r *MemoryRepository) QueryD12Rows(_ context.Context, filter DashboardFilter) ([]metrics.D12SMFInput, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	riFilter := filter
	riFilter.JenisRawat = "RI"
	bySMF := make(map[string]*metrics.D12SMFInput)
	for _, c := range r.claims {
		if !matchesClaimFilter(c, riFilter) || c.IsResume24Jam == nil {
			continue
		}
		agg, ok := bySMF[c.SMFCode]
		if !ok {
			agg = &metrics.D12SMFInput{SMFCode: c.SMFCode}
			bySMF[c.SMFCode] = agg
		}
		agg.EligibleCount++
		if *c.IsResume24Jam {
			agg.Resume24hCount++
		}
	}
	out := make([]metrics.D12SMFInput, 0, len(bySMF))
	for _, v := range bySMF {
		out = append(out, *v)
	}
	return out, nil
}

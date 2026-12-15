package repository

import (
	"context"
	"errors"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/worker"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
)

var (
	ErrNotFound                   = errors.New("record not found")
	ErrConflict                   = errors.New("record conflict")
	ErrInvalidState               = errors.New("invalid state transition")
	ErrPaidReconciliationItem     = errors.New("paid reconciliation item is protected")
	ErrReconciliationItemIdentity = errors.New("invalid reconciliation item identity")
)

// DPJPContact identifies a verified staff WhatsApp recipient.
type DPJPContact struct {
	WhatsAppNumber     *string    `json:"whatsapp_number,omitempty"`
	WhatsAppVerifiedAt *time.Time `json:"whatsapp_verified_at,omitempty"`
}

// UserRecord represents a system account, including DPJP contact for user administration.
type UserRecord struct {
	DPJPContact
	ID                 int64      `json:"id"`
	Username           string     `json:"username"`
	FullName           string     `json:"full_name"`
	EmployeeCode       *string    `json:"employee_code,omitempty"`
	PasswordHash       string     `json:"-"`
	RoleCode           string     `json:"role_code"`
	SMFCode            *string    `json:"smf_code,omitempty"`
	KodeKoder          *string    `json:"kode_koder,omitempty"`
	KodeDokterKhanza   *string    `json:"kode_dokter_khanza,omitempty"`
	IsActive           bool       `json:"is_active"`
	FRM024Ref          *string    `json:"frm024_ref,omitempty"`
	LastLoginAt        *time.Time `json:"last_login_at,omitempty"`
	LastAccessReviewAt *time.Time `json:"last_access_review_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// UserFilter carries query filters for GET /api/v1/users.
type UserFilter struct {
	Search   string
	RoleCode string
	IsActive *bool
}

// CreateUserInput holds validated fields for creating a system user account (FRM-024/REG-024).
type CreateUserInput struct {
	DPJPContact
	Username         string
	FullName         string
	EmployeeCode     *string
	PasswordHash     string
	RoleCode         string
	SMFCode          *string
	KodeKoder        *string
	KodeDokterKhanza *string
	IsActive         bool
	FRM024Ref        *string
}

// UpdateUserInput holds normalized fields for updating a system user account.
type UpdateUserInput struct {
	DPJPContact
	FullName           string
	EmployeeCode       *string
	RoleCode           string
	SMFCode            *string
	KodeKoder          *string
	KodeDokterKhanza   *string
	IsActive           bool
	FRM024Ref          *string
	LastAccessReviewAt *time.Time
}

// RefreshTokenRecord represents a row in user_refresh_tokens (SHA-256 hashed).
type RefreshTokenRecord struct {
	ID            int64
	UserID        int64
	TokenFamilyID string
	TokenHash     string
	ExpiresAt     time.Time
	RevokedAt     *time.Time
	ReplacedByID  *int64
	UserAgent     string
	IPAddress     string
}

// SystemSetting represents a configurable parameter in system_settings.
type SystemSetting struct {
	Key         string    `json:"key"`
	Value       string    `json:"value"`
	ValueType   string    `json:"value_type"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// MasterListRecord represents an active reference item in master_lists (e.g., SMF, UNIT_ASAL).
type MasterListRecord struct {
	ListType  string `json:"list_type"`
	Code      string `json:"code"`
	Label     string `json:"label"`
	SortOrder int    `json:"sort_order"`
	IsActive  bool   `json:"is_active"`
}

// DashboardFilter carries global query parameters for Wave 1 & Wave 2 dashboard endpoints.
type DashboardFilter struct {
	AsOfDate   time.Time // WITA reference date for D09 and D11
	Tahun      int
	Bulan      *int
	JenisRawat string // optional: RI | RJ
	SMFCode    string // enforced for KETUA_SMF
}

// D03RegistrationCoverage compares current BPJS status with the operational register.
type D03RegistrationCoverage struct {
	PendingSEP         int64 `json:"pending_sep"`
	WithoutRegisterSEP int64 `json:"without_register_sep"`
}

// OperationalFilter carries query filters for Wave 2 operational CRUD endpoints.
type OperationalFilter struct {
	SMFCode string
	Status  string
	Tahun   int
	Bulan   *int
	NoSEP   string
}

// ClaimLookup holds non-PII claim attributes for operational auto-fill and validation.
type ClaimLookup struct {
	NoSEP          string
	SMFCode        string
	JenisRawat     string
	KodeDPJP       string
	INACBGCode     string
	SeverityINACBG string
	TarifINACBG    int64
	NilaiDiajukan  *int64
}

// PendingClaimOption contains synchronized claim data safe to show in the pending form.
type PendingClaimOption struct {
	NoSEP         string `json:"no_sep"`
	TglPulang     string `json:"tgl_pulang"`
	JenisRawat    string `json:"jenis_rawat"`
	SMFCode       string `json:"smf_code"`
	StatusKlaim   string `json:"status_klaim"`
	NilaiDiajukan *int64 `json:"nilai_diajukan"`
	HasRegister   bool   `json:"has_register"`
}

const PendingClaimSearchLimit = 15

func isSEPSuffix(query string) bool {
	if len(query) < 6 {
		return false
	}
	for _, digit := range query {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

// OperationalClaimOption is the episode context shared by Query DPJP and Self-Audit.
type OperationalClaimOption struct {
	NoSEP         string `json:"no_sep"`
	SMFCode       string `json:"smf_code"`
	JenisRawat    string `json:"jenis_rawat"`
	TglPulang     string `json:"tgl_pulang"`
	KodeDPJP      string `json:"kode_dpjp"`
	RIChecklistID *int64 `json:"ri_checklist_id,omitempty"`
}

// ClaimPendingRecord represents a row in claim_pendings (Zero PII, int64 rupiah).
type ClaimPendingRecord struct {
	ID                   int64     `json:"id"`
	NoSEP                string    `json:"no_sep"`
	SMFCode              string    `json:"smf_code"`
	TglUmpanBalik        string    `json:"tgl_umpan_balik"`
	Kategori             string    `json:"kategori"`
	Penyebab             string    `json:"penyebab"`
	UnitAsal             string    `json:"unit_asal"`
	NilaiKlaim           *int64    `json:"nilai_klaim"`
	PICUserID            *int64    `json:"pic_user_id,omitempty"`
	PICName              string    `json:"pic_name"`
	TenggatInternal      string    `json:"tenggat_internal"`
	TenggatTelaahDPJP    *string   `json:"tenggat_telaah_dpjp,omitempty"`
	TglSelesai           *string   `json:"tgl_selesai,omitempty"`
	Hasil                string    `json:"hasil"`
	Catatan              string    `json:"catatan,omitempty"`
	JenisPending         *string   `json:"jenis_pending,omitempty"`
	SumberPenyebab       *string   `json:"sumber_penyebab,omitempty"`
	TitikPencegahan      *string   `json:"titik_pencegahan,omitempty"`
	PelajaranUntukTim    string    `json:"pelajaran_untuk_tim,omitempty"`
	LamaPenyelesaianHari *int      `json:"lama_penyelesaian_hari,omitempty"`
	IsOverdue            bool      `json:"is_overdue"`
	CreatedBy            *int64    `json:"created_by,omitempty"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// ClaimDisputeRecord represents a row in claim_disputes (Zero PII, int64 rupiah).
type ClaimDisputeRecord struct {
	ID             int64     `json:"id"`
	NoSEP          *string   `json:"no_sep,omitempty"`
	TglAjukan      string    `json:"tgl_ajukan"`
	PokokPerbedaan string    `json:"pokok_perbedaan"`
	SMFCode        string    `json:"smf_code"`
	JumlahKasus    int       `json:"jumlah_kasus"`
	NilaiDiajukan  int64     `json:"nilai_diajukan"`
	Tingkat        string    `json:"tingkat"`
	Status         string    `json:"status"`
	NilaiDisetujui int64     `json:"nilai_disetujui"`
	TglKeputusan   *string   `json:"tgl_keputusan,omitempty"`
	CreatedBy      *int64    `json:"created_by,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// DPJPQueryRecord represents a row in dpjp_queries (Zero PII).
type DPJPQueryRecord struct {
	DPJPAssignment
	ParentQueryID        *int64                   `json:"parent_query_id,omitempty"`
	FollowUpQueryID      *int64                   `json:"follow_up_query_id,omitempty"`
	LatestVerification   *DPJPVerificationSummary `json:"latest_verification,omitempty"`
	JenisRawat           string                   `json:"jenis_rawat,omitempty"`
	OutsidePeriod        bool                     `json:"outside_period"`
	ID                   int64                    `json:"id"`
	NoSEP                string                   `json:"no_sep"`
	WaktuQuery           time.Time                `json:"waktu_query"`
	SMFCode              string                   `json:"smf_code"`
	KodeDPJP             string                   `json:"kode_dpjp"`
	Isu                  string                   `json:"isu"`
	FormatQuery          *string                  `json:"format_query,omitempty"`
	FaktaKlinis          *string                  `json:"fakta_klinis,omitempty"`
	OpsiJawaban          []string                 `json:"opsi_jawaban,omitempty"`
	JawabanDPJP          *string                  `json:"jawaban_dpjp,omitempty"`
	EtikaNetralConfirmed bool                     `json:"etika_netral_confirmed"`
	EthicsWarnings       []string                 `json:"ethics_warnings,omitempty"`
	WaktuJawab           *time.Time               `json:"waktu_jawab,omitempty"`
	KodeBerubah          *bool                    `json:"kode_berubah,omitempty"`
	DurasiJam            *float64                 `json:"durasi_jam,omitempty"`
	TepatWaktu48j        *bool                    `json:"tepat_waktu_48j,omitempty"`
	CreatedBy            *int64                   `json:"created_by,omitempty"`
	CreatedAt            time.Time                `json:"created_at"`
	UpdatedAt            time.Time                `json:"updated_at"`
}

// CodingAuditRecord represents a row in coding_audits (with required smf_code per C1).
type CodingAuditRecord struct {
	ID                  int64     `json:"id"`
	Tahun               int       `json:"tahun"`
	Bulan               int       `json:"bulan"`
	KodeKoder           string    `json:"kode_koder"`
	SMFCode             string    `json:"smf_code"`
	Sampel              int       `json:"sampel"`
	Benar               int       `json:"benar"`
	SalahBerdampakTarif int       `json:"salah_berdampak_tarif"`
	KesalahanUtama      string    `json:"kesalahan_utama,omitempty"`
	AuditedBy           *int64    `json:"audited_by,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
	Source              string    `json:"sumber"`
	DampakBelumDinilai  *int      `json:"dampak_belum_dinilai"`
}

// SelfAuditFilter carries query filters for 8-point pre-submit self-audit endpoints (Modul A).
type SelfAuditFilter struct {
	Tahun           int
	Bulan           *int
	SMFCode         string
	KodeKoder       string
	StatusPreSubmit string
	NoSEP           string
}

// CodingSelfAuditRecord represents a row in coding_self_audits (Modul A — Zero-PII).
type CodingSelfAuditRecord struct {
	ID                  int64     `json:"id"`
	NoSEP               string    `json:"no_sep"`
	TglAudit            string    `json:"tgl_audit"`
	Tahun               int       `json:"tahun"`
	Bulan               int       `json:"bulan"`
	SMFCode             string    `json:"smf_code"`
	KodeKoder           string    `json:"kode_koder"`
	CekDUKonsisten      string    `json:"cek_du_konsisten"`
	CekDSBerbukti       string    `json:"cek_ds_berbukti"`
	CekDSTidakTerlewat  string    `json:"cek_ds_tidak_terlewat"`
	CekSpesifikQuery    string    `json:"cek_spesifik_query"`
	DPJPQueryID         *int64    `json:"dpjp_query_id,omitempty"`
	CekKamusIMBenar     string    `json:"cek_kamus_im_benar"`
	CekProsedurSesuai   string    `json:"cek_prosedur_sesuai"`
	CekBerkasLengkap    string    `json:"cek_berkas_lengkap"`
	CekGrouperWajar     string    `json:"cek_grouper_wajar"`
	JumlahTemuan        int       `json:"jumlah_temuan"`
	CatatanPembelajaran string    `json:"catatan_pembelajaran,omitempty"`
	StatusPreSubmit     string    `json:"status_pre_submit"`
	AuditedBy           *int64    `json:"audited_by,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// RIChecklistFilter carries query filters for RI Pre-Coding Document Checklists (Modul D).
type RIChecklistFilter struct {
	Tahun        int
	Bulan        *int
	SMFCode      string
	StatusBerkas string // LENGKAP | KURANG | BELUM_DIPERIKSA
	NoSEP        string
}

type RIChecklistClaimOption struct {
	NoSEP         string     `json:"no_sep"`
	SMFCode       string     `json:"smf_code"`
	TglPulang     string     `json:"tgl_pulang"`
	LOSHari       int16      `json:"los_hari"`
	KelompokKasus string     `json:"kelompok_kasus,omitempty"`
	IsResume24Jam *bool      `json:"is_resume_24_jam"`
	ResumeSigned  *time.Time `json:"resume_signed_at"`
	ChecklistID   *int64     `json:"checklist_id,omitempty"`
}

// RIDocumentChecklistRecord represents a row in ri_document_checklists (Modul D — Zero-PII).
type RIDocumentChecklistRecord struct {
	ID                int64             `json:"id"`
	NoSEP             string            `json:"no_sep"`
	SMFCode           string            `json:"smf_code"`
	TglPulang         string            `json:"tgl_pulang,omitempty"`
	KelompokKasus     string            `json:"kelompok_kasus,omitempty"`
	DiperiksaOleh     string            `json:"diperiksa_oleh,omitempty"`
	TglPeriksa        string            `json:"tgl_periksa"`
	Tahun             int               `json:"tahun"`
	Bulan             int               `json:"bulan"`
	BagianAItems      map[string]string `json:"bagian_a_items"`
	KategoriKhusus    []string          `json:"kategori_khusus"`
	BagianBItems      map[string]string `json:"bagian_b_items"`
	JumlahKurang      int               `json:"jumlah_kurang"`
	StatusBerkas      string            `json:"status_berkas"`
	UnitTujuanKembali *string           `json:"unit_tujuan_kembali,omitempty"`
	TglDikembalikan   *string           `json:"tgl_dikembalikan,omitempty"`
	TglKembaliLengkap *string           `json:"tgl_kembali_lengkap,omitempty"`
	LamaKembaliHari   *int              `json:"lama_kembali_hari,omitempty"`
	Catatan           string            `json:"catatan,omitempty"`
	CheckedBy         *int64            `json:"checked_by,omitempty"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

const (
	IDRGParallelDraft = "DRAFT"
	IDRGParallelReady = "READY"
)

type IDRGParallelBaseline struct {
	NoSEP          string `json:"no_sep"`
	SMFCode        string `json:"smf_code"`
	JenisRawat     string `json:"jenis_rawat"`
	TglPulang      string `json:"tgl_pulang"`
	INACBGCode     string `json:"ina_cbg_code"`
	SeverityINACBG string `json:"severity_inacbg"`
	TarifINACBG    int64  `json:"tarif_inacbg"`
}

type IDRGGrouping struct {
	IDRGCode          string `json:"idrg_code"`
	SeverityIDRG      string `json:"severity_idrg"`
	TarifIDRGSimulasi *int64 `json:"tarif_idrg_simulasi"`
}

type IDRGEKlaimGrouping struct {
	IDRGGrouping
	SyncedAt time.Time `json:"synced_at"`
}

// IDRGParallelRecord is a saved coder entry with the current INA-CBG baseline.
type IDRGParallelRecord struct {
	IDRGParallelBaseline
	IDRGGrouping
	ID             int64     `json:"id"`
	Status         string    `json:"status"`
	SelisihTarif   *int64    `json:"selisih_tarif"`
	IsSeverityDrop bool      `json:"is_severity_drop"`
	PenyebabBeda   *string   `json:"penyebab_beda,omitempty"`
	Catatan        string    `json:"catatan,omitempty"`
	CodedBy        *int64    `json:"coded_by,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type EKlaimCodingDetail struct {
	eklaim.ClaimCoding
	ReadAt time.Time `json:"read_at"`
}

type IDRGParallelDetail struct {
	IDRGParallelBaseline
	Record          *IDRGParallelRecord        `json:"record"`
	EKlaim          *IDRGEKlaimGrouping        `json:"eklaim"`
	Coding          *EKlaimCodingDetail        `json:"coding"`
	AuditFlags      []eklaim.ClinicalAuditFlag `json:"audit_flags,omitempty"`
	UngroupableInfo *eklaim.UngroupableInfo    `json:"ungroupable_info,omitempty"`
}

func (r *IDRGParallelRecord) setComparisons() {
	r.SelisihTarif = nil
	r.IsSeverityDrop = false
	if r.Status != IDRGParallelReady {
		return
	}
	if r.TarifINACBG > 0 && r.TarifIDRGSimulasi != nil && *r.TarifIDRGSimulasi > 0 {
		difference := *r.TarifIDRGSimulasi - r.TarifINACBG
		r.SelisihTarif = &difference
	}
	r.IsSeverityDrop = metrics.IsSeverityDrop(r.SeverityINACBG, r.SeverityIDRG)
}

func (r *IDRGParallelRecord) canCompare() bool {
	_, validBaseline := metrics.SeverityOrdinal(r.SeverityINACBG)
	_, validSeverity := metrics.SeverityOrdinal(r.SeverityIDRG)
	return r.SelisihTarif != nil || (validBaseline && validSeverity)
}

// ReconciliationItemRecord represents a line item in reconciliation_items (int64 rupiah).
type ReconciliationItemRecord struct {
	ID                int64     `json:"id"`
	ReconciliationID  int64     `json:"reconciliation_id"`
	JenisRawat        string    `json:"jenis_rawat"` // RI | RJ
	NomorBA           string    `json:"nomor_ba,omitempty"`
	JumlahBerkas      int       `json:"jumlah_berkas"`
	NilaiDiajukan     int64     `json:"nilai_diajukan"`
	NilaiDisetujuiBA  int64     `json:"nilai_disetujui_ba"`
	NilaiDibayar      int64     `json:"nilai_dibayar"`
	PenjelasanSelisih string    `json:"penjelasan_selisih,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// ReconciliationRecord represents a monthly reconciliation header with its atomic line items.
type ReconciliationRecord struct {
	ID                int64                      `json:"id"`
	Tahun             int                        `json:"tahun"`
	BulanPelayanan    int                        `json:"bulan_pelayanan"`
	Status            string                     `json:"status"` // DRAFT | VERIFIED_KEU | APPROVED_CMX
	TotalDiajukan     int64                      `json:"total_diajukan"`
	TotalDisetujuiBA  int64                      `json:"total_disetujui_ba"`
	TglKirim          *string                    `json:"tgl_kirim,omitempty"`
	TglBA             *string                    `json:"tgl_ba,omitempty"`
	PenjelasanSelisih string                     `json:"penjelasan_selisih,omitempty"`
	TotalDibayar      int64                      `json:"total_dibayar"`
	TglBayar          *string                    `json:"tgl_bayar,omitempty"`
	TglJatuhTempo     *string                    `json:"tgl_jatuh_tempo,omitempty"`
	SelisihBA         int64                      `json:"selisih_ba"`
	Piutang           int64                      `json:"piutang"`
	KelebihanBayar    int64                      `json:"kelebihan_bayar"`
	VerifiedKeuBy     *int64                     `json:"verified_keu_by,omitempty"`
	VerifiedKeuAt     *time.Time                 `json:"verified_keu_at,omitempty"`
	ApprovedCmxBy     *int64                     `json:"approved_cmx_by,omitempty"`
	ApprovedCmxAt     *time.Time                 `json:"approved_cmx_at,omitempty"`
	CreatedBy         *int64                     `json:"created_by,omitempty"`
	CreatedAt         time.Time                  `json:"created_at"`
	UpdatedAt         time.Time                  `json:"updated_at"`
	Items             []ReconciliationItemRecord `json:"items"`
}

// KeuanganItemPayment represents a payment amount update for one reconciliation line item.
type KeuanganItemPayment struct {
	ItemID       int64
	NilaiDibayar int64
}

// AuditFindingRecord represents a row in audit_findings (DATA_TEMUAN / D13, Zero PII).
type AuditFindingRecord struct {
	ID          int64     `json:"id"`
	KodeTemuan  string    `json:"kode_temuan"`
	Tanggal     string    `json:"tanggal"`
	Sumber      string    `json:"sumber"`
	Temuan      string    `json:"temuan"`
	Kategori    string    `json:"kategori"`
	NilaiDampak int64     `json:"nilai_dampak"`
	PIC         string    `json:"pic"`
	Tenggat     string    `json:"tenggat"`
	Status      string    `json:"status"`
	TglSelesai  *string   `json:"tgl_selesai,omitempty"`
	IsOverdue   bool      `json:"is_overdue"`
	CreatedBy   *int64    `json:"created_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CoderWorkloadRecord represents a row in coder_workload (DATA_KODER / D14).
type CoderWorkloadRecord struct {
	ID             int64     `json:"id"`
	Tahun          int       `json:"tahun"`
	Bulan          int       `json:"bulan"`
	KodeKoder      string    `json:"kode_koder"`
	Jenjang        string    `json:"jenjang"`
	HariKerja      int       `json:"hari_kerja"`
	BerkasRI       int       `json:"berkas_ri"`
	BerkasRJ       int       `json:"berkas_rj"`
	PendingDijawab int       `json:"pending_dijawab"`
	JamLembur      float64   `json:"jam_lembur"`
	CreatedBy      *int64    `json:"created_by,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// ClaimSummaryExportRow holds strictly Zero-PII claim fields for CSV export.
type ClaimSummaryExportRow struct {
	simrs.DPJPCodes
	NoSEP          string
	TglPulang      string
	JenisRawat     string
	SMFCode        string
	KelasRawat     string
	KodeDPJP       string
	INACBGCode     string
	SeverityINACBG string
	TarifINACBG    int64
	BiayaRiilRS    int64
	NilaiDisetujui int64
	StatusKlaim    string
	LOSHari        int
}

// Repository unifies Auth, Settings, Sync Worker, Audit Log, Operational CRUD, and Wave 1 & 2 Dashboard data access.
type Repository interface {
	DPJPInboxRepository
	FraudReviewRepository
	worker.Store
	middleware.AuditRecorder

	// Auth & Sessions
	GetUserByUsername(ctx context.Context, username string) (*UserRecord, error)
	GetUserByID(ctx context.Context, id int64) (*UserRecord, error)
	UpdateUserLastLogin(ctx context.Context, userID int64, ts time.Time) error

	// User Management (FRM-024 / REG-024)
	ListUsers(ctx context.Context, filter UserFilter) ([]UserRecord, error)
	CreateUser(ctx context.Context, input CreateUserInput) (*UserRecord, error)
	UpdateUser(ctx context.Context, id int64, input UpdateUserInput) (*UserRecord, error)
	UpdateUserPassword(ctx context.Context, id int64, newHash string) error
	CountActiveUsersByRole(ctx context.Context, roleCode string) (int, error)

	CreateRefreshToken(ctx context.Context, tok RefreshTokenRecord) (int64, error)
	GetRefreshTokenByHash(ctx context.Context, tokenHash string) (*RefreshTokenRecord, error)
	RotateRefreshToken(ctx context.Context, oldID int64, newTok RefreshTokenRecord) (int64, error)
	RevokeRefreshTokenByHash(ctx context.Context, tokenHash string) error
	RevokeRefreshTokenFamily(ctx context.Context, familyID string) error
	RevokeAllUserRefreshTokens(ctx context.Context, userID int64) error

	// Settings & Calendar
	ListSettings(ctx context.Context) ([]SystemSetting, error)
	UpsertSettings(ctx context.Context, updates map[string]string, updatedBy *int64) error
	ListMasterLists(ctx context.Context, listType string) ([]MasterListRecord, error)
	ListPublicHolidays(ctx context.Context) ([]time.Time, error)
	UpsertPublicHoliday(ctx context.Context, date time.Time, description string, actorID *int64) error
	LookupClaimBySEP(ctx context.Context, noSEP string) (*ClaimLookup, error)
	SearchOperationalClaims(ctx context.Context, noSEP, smfScope string) ([]OperationalClaimOption, error)
	SearchPendingClaims(ctx context.Context, filter DashboardFilter, noSEP string) ([]PendingClaimOption, error)

	// Wave 1 Dashboard Queries (D01, D02, D09, D11, D12)
	QueryDashboardSummary(ctx context.Context, filter DashboardFilter) (metrics.D01Input, []metrics.D02RawRow, error)
	QueryEKlaim510xSummary(ctx context.Context, filter DashboardFilter) (EKlaim510xSummary, error)
	QueryEKlaim510xClaims(ctx context.Context, filter EKlaim510xClaimFilter) (EKlaim510xClaimList, error)
	QueryD09Rows(ctx context.Context, filter DashboardFilter) ([]metrics.D09GroupInput, error)
	QueryCostClaimDetails(ctx context.Context, filter CostClaimFilter) (CostClaimPage, error)
	QueryD11Rows(ctx context.Context, filter DashboardFilter, longLOSThreshold int) ([]metrics.D11SMFInput, error)
	QueryD12Rows(ctx context.Context, filter DashboardFilter) ([]metrics.D12SMFInput, error)

	// Wave 2 Dashboard Queries (D03, D04, D05, D06, D07, D08)
	QueryD03Inputs(ctx context.Context, filter DashboardFilter) ([]metrics.D03PendingItem, []metrics.D03DisputeItem, error)
	QueryD03RegistrationCoverage(ctx context.Context, filter DashboardFilter) (D03RegistrationCoverage, error)
	QueryD04Claims(ctx context.Context, filter DashboardFilter) ([]metrics.D04RawClaim, error)
	GetD04Snapshot(ctx context.Context, filter DashboardFilter) (*D04Snapshot, error)
	SaveD04Snapshot(ctx context.Context, filter DashboardFilter, snapshot D04Snapshot, actorID *int64) error
	QueryD04ClaimDetails(ctx context.Context, filter D04DetailFilter) (D04DetailPage, error)
	ListFraudClaims(ctx context.Context, year int, month time.Month, smf string) ([]metrics.FraudClaimInput, error)
	QueryD05Rows(ctx context.Context, filter DashboardFilter) ([]metrics.D05AuditRow, error)
	QueryD06D07Rows(ctx context.Context, filter DashboardFilter) ([]metrics.D06RowInput, []metrics.D07RowInput, error)
	QueryD08Queries(ctx context.Context, filter DashboardFilter) ([]metrics.D08QueryItem, error)

	// Wave 2 Operational CRUD
	ListClaimPendings(ctx context.Context, filter OperationalFilter, asOfDate time.Time) ([]ClaimPendingRecord, error)
	GetClaimPendingByID(ctx context.Context, id int64, asOfDate time.Time) (*ClaimPendingRecord, error)
	CreateClaimPending(ctx context.Context, rec ClaimPendingRecord) (ClaimPendingRecord, error)
	UpdateClaimPending(ctx context.Context, rec ClaimPendingRecord) (ClaimPendingRecord, error)

	ListClaimDisputes(ctx context.Context, filter OperationalFilter) ([]ClaimDisputeRecord, error)
	GetClaimDisputeByID(ctx context.Context, id int64) (*ClaimDisputeRecord, error)
	CreateClaimDispute(ctx context.Context, rec ClaimDisputeRecord) (ClaimDisputeRecord, error)
	UpdateClaimDispute(ctx context.Context, rec ClaimDisputeRecord) (ClaimDisputeRecord, error)

	ListDPJPQueries(ctx context.Context, filter OperationalFilter, slaHours int) ([]DPJPQueryRecord, error)
	GetDPJPQueryByID(ctx context.Context, id int64, slaHours int) (*DPJPQueryRecord, error)
	CreateDPJPQuery(ctx context.Context, rec DPJPQueryRecord, slaHours int) (DPJPQueryRecord, error)
	ListDPJPQueryVerifications(ctx context.Context, queryID int64) ([]DPJPQueryVerification, error)
	CreateDPJPQueryVerification(ctx context.Context, queryID int64, record DPJPQueryVerification, expectedUpdatedAt time.Time) (DPJPQueryVerification, bool, error)
	UpdateDPJPQuery(ctx context.Context, rec DPJPQueryRecord, slaHours int) (DPJPQueryRecord, error)

	ListCodingAudits(ctx context.Context, filter OperationalFilter) ([]CodingAuditRecord, error)
	CreateCodingAudit(ctx context.Context, rec CodingAuditRecord) (CodingAuditRecord, error)

	ListCodingAuditCases(ctx context.Context, filter OperationalFilter) ([]CodingAuditCase, error)
	GetCodingAuditCaseDetail(ctx context.Context, sep, scope string) (CodingAuditCaseDetail, error)
	UpsertCodingAuditCase(ctx context.Context, rec CodingAuditCase, scope string) (CodingAuditCase, error)

	ListIDRGParallelCases(ctx context.Context, filter DashboardFilter, noSEP string) ([]IDRGParallelRecord, error)
	GetIDRGParallelDetail(ctx context.Context, noSEP, smfScope string) (IDRGParallelDetail, error)
	UpsertIDRGParallelCase(ctx context.Context, rec IDRGParallelRecord, smfScope string) (IDRGParallelRecord, error)

	// Wave 3 Dashboard Queries (D10, D13, D14)
	QueryD10Periods(ctx context.Context, filter DashboardFilter) ([]metrics.D10PeriodInput, error)
	QueryD13Findings(ctx context.Context, filter DashboardFilter) ([]metrics.D13FindingInput, error)
	QueryD14Workloads(ctx context.Context, filter DashboardFilter) ([]metrics.D14WorkloadInput, error)

	// Wave 3 Reconciliation State Machine & Atomic Line Items
	ListReconciliations(ctx context.Context, tahun int) ([]ReconciliationRecord, error)
	GetReconciliationByID(ctx context.Context, id int64) (*ReconciliationRecord, error)
	CreateReconciliation(ctx context.Context, rec ReconciliationRecord) (ReconciliationRecord, error)
	UpdateReconciliationDraft(ctx context.Context, rec ReconciliationRecord) (ReconciliationRecord, error)
	ApplyReconciliationKeuanganInput(ctx context.Context, id int64, tglBayar *string, payments []KeuanganItemPayment) (ReconciliationRecord, error)
	TransitionReconciliationStatus(ctx context.Context, id int64, expectedStatus, newStatus string, actorID *int64, ts time.Time) (ReconciliationRecord, error)

	// Wave 3 Audit Findings (D13) & Coder Workload (D14)
	ListAuditFindings(ctx context.Context, filter OperationalFilter, asOfDate time.Time) ([]AuditFindingRecord, error)
	GetAuditFindingByID(ctx context.Context, id int64, asOfDate time.Time) (*AuditFindingRecord, error)
	CreateAuditFinding(ctx context.Context, rec AuditFindingRecord) (AuditFindingRecord, error)
	UpdateAuditFinding(ctx context.Context, rec AuditFindingRecord) (AuditFindingRecord, error)

	ListCoderWorkloads(ctx context.Context, filter OperationalFilter) ([]CoderWorkloadRecord, error)
	UpsertCoderWorkload(ctx context.Context, rec CoderWorkloadRecord) (CoderWorkloadRecord, error)

	// Wave 3 Export Queries (Zero PII)
	ListClaimsForExport(ctx context.Context, filter DashboardFilter) ([]ClaimSummaryExportRow, error)

	// iDRG Coder Toolkit — Modul A: Coding Self-Audit 8 Butir Pre-Submit (Zero PII)
	ListCodingSelfAudits(ctx context.Context, filter SelfAuditFilter) ([]CodingSelfAuditRecord, error)
	GetCodingSelfAuditByID(ctx context.Context, id int64) (*CodingSelfAuditRecord, error)
	UpsertCodingSelfAudit(ctx context.Context, rec CodingSelfAuditRecord) (CodingSelfAuditRecord, error)
	UpdateCodingSelfAudit(ctx context.Context, rec CodingSelfAuditRecord, changeDPJPEvidence bool) (CodingSelfAuditRecord, error)
	DeleteCodingSelfAudit(ctx context.Context, id int64) error
	QueryCodingSelfAuditSummary(ctx context.Context, filter SelfAuditFilter) (metrics.SelfAuditSummary, error)

	// iDRG Coder Toolkit — Modul D: RI Pre-Coding Document Checklists (Zero PII)
	ListRIDocumentChecklists(ctx context.Context, filter RIChecklistFilter) ([]RIDocumentChecklistRecord, error)
	SearchRIChecklistClaims(ctx context.Context, filter DashboardFilter, noSEP string) ([]RIChecklistClaimOption, error)
	GetRIDocumentChecklistByID(ctx context.Context, id int64) (*RIDocumentChecklistRecord, error)
	UpsertRIDocumentChecklist(ctx context.Context, rec RIDocumentChecklistRecord) (RIDocumentChecklistRecord, error)
	UpdateRIDocumentChecklist(ctx context.Context, rec RIDocumentChecklistRecord) (RIDocumentChecklistRecord, error)
	QueryRIDocumentChecklistSummary(ctx context.Context, filter RIChecklistFilter) (metrics.RIChecklistSummary, error)
}

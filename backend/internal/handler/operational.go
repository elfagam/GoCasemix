package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rsas/gocasemix/backend/internal/calendar"
	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/worker"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
)

// OperationalHandler serves Wave 2 operational CRUD endpoints with RBAC, SMF isolation, and audit logging.
type OperationalHandler struct {
	repo                    repository.Repository
	engine                  *worker.Engine
	enableIDRG              bool
	eklaimLive              bool
	enableEKlaimClaimStatus bool
}

func NewOperationalHandler(repo repository.Repository, engine *worker.Engine, enableIDRG, eklaimLive bool) *OperationalHandler {
	return &OperationalHandler{repo: repo, engine: engine, enableIDRG: enableIDRG, eklaimLive: eklaimLive}
}

func actorIDFromReq(r *http.Request) *int64 {
	if u, ok := middleware.AuthUserFromContext(r.Context()); ok {
		id := u.UserID
		return &id
	}
	return nil
}

func parsePathID(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.PathValue("id"))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

// --- 1. Claim Pendings ---

func (h *OperationalHandler) ListPendings(w http.ResponseWriter, r *http.Request) {
	filter, err := parseOperationalFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}
	items, err := h.repo.ListClaimPendings(r.Context(), filter, time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_ERROR", "Gagal memuat daftar klaim pending.", nil)
		return
	}
	enableIDRG := effectiveEnableIDRG(r.Context(), h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{"items": items}, enableIDRG, filter.SMFCode)
}

func (h *OperationalHandler) SearchOperationalClaims(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	noSEP := strings.Join(strings.Fields(r.Header.Get("X-Claim-SEP")), "")
	if len(noSEP) < 4 || len(noSEP) > 40 {
		writeError(w, http.StatusBadRequest, "INVALID_SEP", "Masukkan minimal 4 karakter awal atau 6 digit terakhir nomor SEP.", nil)
		return
	}
	ctx := r.Context()
	smfScope := middleware.SMFScopeFromContext(ctx)
	items, err := h.repo.SearchOperationalClaims(ctx, noSEP, smfScope)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LOOKUP_ERROR", "Gagal mencari data SEP.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items}, effectiveEnableIDRG(ctx, h.repo, h.enableIDRG), smfScope)
}

func (h *OperationalHandler) SearchPendingClaims(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}
	noSEP := strings.Join(strings.Fields(r.Header.Get("X-Claim-SEP")), "")
	if noSEP != "" && (len(noSEP) < 4 || len(noSEP) > 40) {
		writeError(w, http.StatusBadRequest, "INVALID_SEP", "Masukkan minimal 4 karakter awal atau 6 digit terakhir nomor SEP.", nil)
		return
	}
	ctx := r.Context()
	items, err := h.repo.SearchPendingClaims(ctx, filter, noSEP)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LOOKUP_ERROR", "Gagal mencari data SEP.", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items}, effectiveEnableIDRG(ctx, h.repo, h.enableIDRG), filter.SMFCode)
}

func normalizeJenisPending(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	v := strings.ToUpper(strings.TrimSpace(*raw))
	if v == "" {
		return nil, nil
	}
	switch v {
	case "KEKURANGAN_DOKUMEN", "DIAGNOSIS", "PROSEDUR", "ADMINISTRASI", "BEDA_TAFSIR":
		return &v, nil
	default:
		return nil, errors.New("jenis_pending tidak valid (KEKURANGAN_DOKUMEN, DIAGNOSIS, PROSEDUR, ADMINISTRASI, BEDA_TAFSIR)")
	}
}

func normalizeSumberPenyebab(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	v := strings.ToUpper(strings.TrimSpace(*raw))
	if v == "" {
		return nil, nil
	}
	switch v {
	case "INTERNAL", "EKSTERNAL":
		return &v, nil
	default:
		return nil, errors.New("sumber_penyebab harus INTERNAL atau EKSTERNAL")
	}
}

func normalizeTitikPencegahan(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	v := strings.ToUpper(strings.TrimSpace(*raw))
	if v == "" {
		return nil, nil
	}
	switch v {
	case "CEK_KELENGKAPAN_BERKAS", "PEMILIHAN_DIAGNOSIS", "QUERY_DPJP", "KESEPAKATAN_TIM", "INPUT_SISTEM", "LAINNYA":
		return &v, nil
	default:
		return nil, errors.New("titik_pencegahan tidak valid (CEK_KELENGKAPAN_BERKAS, PEMILIHAN_DIAGNOSIS, QUERY_DPJP, KESEPAKATAN_TIM, INPUT_SISTEM, LAINNYA)")
	}
}

type createPendingRequest struct {
	NoSEP             string  `json:"no_sep"`
	TglUmpanBalik     string  `json:"tgl_umpan_balik"` // YYYY-MM-DD
	Kategori          string  `json:"kategori"`        // ADMINISTRASI | KODING | MEDIS
	Penyebab          string  `json:"penyebab"`
	UnitAsal          string  `json:"unit_asal"`
	NilaiKlaim        *int64  `json:"nilai_klaim"`
	PICUserID         *int64  `json:"pic_user_id"`
	PICName           string  `json:"pic_name"`
	Catatan           string  `json:"catatan"`
	JenisPending      *string `json:"jenis_pending"`
	SumberPenyebab    *string `json:"sumber_penyebab"`
	TitikPencegahan   *string `json:"titik_pencegahan"`
	PelajaranUntukTim string  `json:"pelajaran_untuk_tim"`
}

func (h *OperationalHandler) CreatePending(w http.ResponseWriter, r *http.Request) {
	var req createPendingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload pending tidak valid.", nil)
		return
	}

	req.NoSEP = strings.TrimSpace(req.NoSEP)
	req.Kategori = strings.ToUpper(strings.TrimSpace(req.Kategori))
	req.Penyebab = strings.TrimSpace(req.Penyebab)
	req.UnitAsal = strings.TrimSpace(req.UnitAsal)
	req.PICName = strings.TrimSpace(req.PICName)

	if req.NoSEP == "" || req.Penyebab == "" || req.UnitAsal == "" || req.PICName == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "no_sep, penyebab, unit_asal, dan pic_name wajib diisi.", nil)
		return
	}
	if req.Kategori != "ADMINISTRASI" && req.Kategori != "KODING" && req.Kategori != "MEDIS" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "kategori harus ADMINISTRASI, KODING, atau MEDIS.", nil)
		return
	}

	jenisPending, err := normalizeJenisPending(req.JenisPending)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	sumberPenyebab, err := normalizeSumberPenyebab(req.SumberPenyebab)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	titikPencegahan, err := normalizeTitikPencegahan(req.TitikPencegahan)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	tglUmpanBalik, err := time.Parse("2006-01-02", strings.TrimSpace(req.TglUmpanBalik))
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_umpan_balik harus berformat YYYY-MM-DD.", nil)
		return
	}

	ctx := r.Context()
	claim, err := h.repo.LookupClaimBySEP(ctx, req.NoSEP)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "SEP_NOT_FOUND", "Nomor SEP tidak ditemukan pada data klaim.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "LOOKUP_ERROR", "Gagal mencari data SEP.", nil)
		return
	}

	nilaiKlaim := req.NilaiKlaim
	if nilaiKlaim != nil && *nilaiKlaim < 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "nilai_klaim tidak boleh negatif.", nil)
		return
	}
	if nilaiKlaim == nil {
		nilaiKlaim = claim.NilaiDiajukan
	}

	targets := loadTargets(ctx, h.repo)
	holidays, err := h.repo.ListPublicHolidays(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "HOLIDAY_CALENDAR_ERROR", "Gagal memuat kalender kerja untuk menghitung tenggat pending.", nil)
		return
	}
	cal := calendar.NewBusinessCalendar(holidays, nil)

	bdays := targets.SLAPendingAdminKodingDay
	var tenggatTelaah *string
	if req.Kategori == "MEDIS" {
		bdays = targets.SLAPendingMedisDay
		telaahStr := cal.AddBusinessDays(tglUmpanBalik, targets.SLADPJPTealahPendingDay).Format("2006-01-02")
		tenggatTelaah = &telaahStr
	}
	tenggatInternal := cal.AddBusinessDays(tglUmpanBalik, bdays).Format("2006-01-02")

	rec := repository.ClaimPendingRecord{
		NoSEP:             req.NoSEP,
		SMFCode:           claim.SMFCode,
		TglUmpanBalik:     tglUmpanBalik.Format("2006-01-02"),
		Kategori:          req.Kategori,
		Penyebab:          req.Penyebab,
		UnitAsal:          req.UnitAsal,
		NilaiKlaim:        nilaiKlaim,
		PICUserID:         req.PICUserID,
		PICName:           req.PICName,
		TenggatInternal:   tenggatInternal,
		TenggatTelaahDPJP: tenggatTelaah,
		Hasil:             "TERBUKA",
		Catatan:           strings.TrimSpace(req.Catatan),
		JenisPending:      jenisPending,
		SumberPenyebab:    sumberPenyebab,
		TitikPencegahan:   titikPencegahan,
		PelajaranUntukTim: strings.TrimSpace(req.PelajaranUntukTim),
		CreatedBy:         actorIDFromReq(r),
	}

	created, err := h.repo.CreateClaimPending(ctx, rec)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CREATE_ERROR", "Gagal menyimpan klaim pending.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "CREATE", "claim_pendings", strconv.FormatInt(created.ID, 10), nil, created, "Input klaim pending")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusCreated, created, enableIDRG, "")
}

type patchPendingRequest struct {
	TglSelesai        *string `json:"tgl_selesai"`
	Hasil             *string `json:"hasil"`
	Catatan           *string `json:"catatan"`
	PICName           *string `json:"pic_name"`
	Penyebab          *string `json:"penyebab"`
	UnitAsal          *string `json:"unit_asal"`
	JenisPending      *string `json:"jenis_pending"`
	SumberPenyebab    *string `json:"sumber_penyebab"`
	TitikPencegahan   *string `json:"titik_pencegahan"`
	PelajaranUntukTim *string `json:"pelajaran_untuk_tim"`
}

func (h *OperationalHandler) PatchPending(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID pending tidak valid.", nil)
		return
	}
	var req patchPendingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload pembaruan pending tidak valid.", nil)
		return
	}

	ctx := r.Context()
	existing, err := h.repo.GetClaimPendingByID(ctx, id, time.Now().UTC())
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Data pending tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "READ_ERROR", "Gagal memuat data pending.", nil)
		return
	}

	before := *existing
	if req.TglSelesai != nil {
		s := strings.TrimSpace(*req.TglSelesai)
		if s == "" {
			existing.TglSelesai = nil
		} else {
			if _, err := time.Parse("2006-01-02", s); err != nil {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_selesai harus berformat YYYY-MM-DD.", nil)
				return
			}
			existing.TglSelesai = &s
		}
	}
	if req.Hasil != nil {
		hasil := strings.ToUpper(strings.TrimSpace(*req.Hasil))
		switch hasil {
		case "TERBUKA":
			existing.Hasil = hasil
			existing.TglSelesai = nil
		case "LAYAK_PENUH", "LAYAK_SEBAGIAN", "DISPUTE", "TIDAK_LAYAK":
			existing.Hasil = hasil
		default:
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "hasil pending tidak valid.", nil)
			return
		}
	}
	if req.Catatan != nil {
		existing.Catatan = strings.TrimSpace(*req.Catatan)
	}
	if req.PICName != nil && strings.TrimSpace(*req.PICName) != "" {
		existing.PICName = strings.TrimSpace(*req.PICName)
	}
	if req.Penyebab != nil && strings.TrimSpace(*req.Penyebab) != "" {
		existing.Penyebab = strings.TrimSpace(*req.Penyebab)
	}
	if req.UnitAsal != nil && strings.TrimSpace(*req.UnitAsal) != "" {
		existing.UnitAsal = strings.TrimSpace(*req.UnitAsal)
	}
	if req.JenisPending != nil {
		jp, err := normalizeJenisPending(req.JenisPending)
		if err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		existing.JenisPending = jp
	}
	if req.SumberPenyebab != nil {
		sp, err := normalizeSumberPenyebab(req.SumberPenyebab)
		if err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		existing.SumberPenyebab = sp
	}
	if req.TitikPencegahan != nil {
		tp, err := normalizeTitikPencegahan(req.TitikPencegahan)
		if err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
		existing.TitikPencegahan = tp
	}
	if req.PelajaranUntukTim != nil {
		existing.PelajaranUntukTim = strings.TrimSpace(*req.PelajaranUntukTim)
	}

	updated, err := h.repo.UpdateClaimPending(ctx, *existing)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UPDATE_ERROR", "Gagal memperbarui klaim pending.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "UPDATE", "claim_pendings", strconv.FormatInt(updated.ID, 10), before, updated, "Update tindak lanjut pending")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, updated, enableIDRG, "")
}

// --- 2. Claim Disputes ---

func (h *OperationalHandler) ListDisputes(w http.ResponseWriter, r *http.Request) {
	filter, err := parseOperationalFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}
	items, err := h.repo.ListClaimDisputes(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_ERROR", "Gagal memuat daftar dispute.", nil)
		return
	}
	enableIDRG := effectiveEnableIDRG(r.Context(), h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{"items": items}, enableIDRG, filter.SMFCode)
}

type createDisputeRequest struct {
	NoSEP          *string `json:"no_sep"`
	TglAjukan      string  `json:"tgl_ajukan"`
	PokokPerbedaan string  `json:"pokok_perbedaan"`
	SMFCode        string  `json:"smf_code"`
	JumlahKasus    int     `json:"jumlah_kasus"`
	NilaiDiajukan  int64   `json:"nilai_diajukan"`
	Tingkat        string  `json:"tingkat"`
}

func (h *OperationalHandler) CreateDispute(w http.ResponseWriter, r *http.Request) {
	var req createDisputeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload dispute tidak valid.", nil)
		return
	}

	req.PokokPerbedaan = strings.TrimSpace(req.PokokPerbedaan)
	req.SMFCode = strings.ToUpper(strings.TrimSpace(req.SMFCode))
	req.Tingkat = strings.ToUpper(strings.TrimSpace(req.Tingkat))
	if req.JumlahKasus <= 0 {
		req.JumlahKasus = 1
	}

	if req.PokokPerbedaan == "" || req.SMFCode == "" || req.NilaiDiajukan < 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "pokok_perbedaan, smf_code, dan nilai_diajukan >= 0 wajib diisi.", nil)
		return
	}
	if _, err := time.Parse("2006-01-02", strings.TrimSpace(req.TglAjukan)); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_ajukan harus berformat YYYY-MM-DD.", nil)
		return
	}
	switch req.Tingkat {
	case "TKMKB_CABANG", "TKMKB_PROVINSI", "TKMKB_PUSAT", "KEMENKES":
	default:
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tingkat dispute tidak valid.", nil)
		return
	}

	rec := repository.ClaimDisputeRecord{
		NoSEP:          req.NoSEP,
		TglAjukan:      strings.TrimSpace(req.TglAjukan),
		PokokPerbedaan: req.PokokPerbedaan,
		SMFCode:        req.SMFCode,
		JumlahKasus:    req.JumlahKasus,
		NilaiDiajukan:  req.NilaiDiajukan,
		Tingkat:        req.Tingkat,
		Status:         "PROSES",
		CreatedBy:      actorIDFromReq(r),
	}

	ctx := r.Context()
	created, err := h.repo.CreateClaimDispute(ctx, rec)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CREATE_ERROR", "Gagal menyimpan klaim dispute.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "CREATE", "claim_disputes", strconv.FormatInt(created.ID, 10), nil, created, "Pengajuan klaim dispute")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusCreated, created, enableIDRG, "")
}

type patchDisputeRequest struct {
	Status         *string `json:"status"`
	NilaiDisetujui *int64  `json:"nilai_disetujui"`
	TglKeputusan   *string `json:"tgl_keputusan"`
	Tingkat        *string `json:"tingkat"`
}

func (h *OperationalHandler) PatchDispute(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID dispute tidak valid.", nil)
		return
	}
	var req patchDisputeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload pembaruan dispute tidak valid.", nil)
		return
	}

	ctx := r.Context()
	existing, err := h.repo.GetClaimDisputeByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Data dispute tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "READ_ERROR", "Gagal memuat data dispute.", nil)
		return
	}

	before := *existing
	if req.Status != nil {
		st := strings.ToUpper(strings.TrimSpace(*req.Status))
		switch st {
		case "PROSES":
			existing.Status = st
			existing.TglKeputusan = nil
		case "DISETUJUI_PENUH", "DISETUJUI_SEBAGIAN", "DITOLAK", "DICABUT":
			existing.Status = st
		default:
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "status dispute tidak valid.", nil)
			return
		}
	}
	if req.NilaiDisetujui != nil {
		if *req.NilaiDisetujui < 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "nilai_disetujui tidak boleh negatif.", nil)
			return
		}
		existing.NilaiDisetujui = *req.NilaiDisetujui
	}
	if req.TglKeputusan != nil {
		s := strings.TrimSpace(*req.TglKeputusan)
		if s == "" {
			existing.TglKeputusan = nil
		} else {
			if _, err := time.Parse("2006-01-02", s); err != nil {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_keputusan harus berformat YYYY-MM-DD.", nil)
				return
			}
			existing.TglKeputusan = &s
		}
	}
	if req.Tingkat != nil {
		t := strings.ToUpper(strings.TrimSpace(*req.Tingkat))
		switch t {
		case "TKMKB_CABANG", "TKMKB_PROVINSI", "TKMKB_PUSAT", "KEMENKES":
			existing.Tingkat = t
		default:
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tingkat dispute tidak valid.", nil)
			return
		}
	}

	if existing.Status == "PROSES" {
		existing.TglKeputusan = nil
	}

	updated, err := h.repo.UpdateClaimDispute(ctx, *existing)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UPDATE_ERROR", "Gagal memperbarui klaim dispute.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "UPDATE", "claim_disputes", strconv.FormatInt(updated.ID, 10), before, updated, "Update keputusan klaim dispute")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, updated, enableIDRG, "")
}

// --- 3. DPJP Queries ---

func (h *OperationalHandler) ListDPJPQueries(w http.ResponseWriter, r *http.Request) {
	filter, err := parseOperationalFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}
	if values := r.Header.Values("X-Claim-SEP"); len(values) > 0 {
		w.Header().Set("Cache-Control", "no-store")
		noSEP := strings.TrimSpace(values[0])
		if len(values) != 1 || noSEP == "" || len(noSEP) > 40 {
			writeError(w, http.StatusBadRequest, "INVALID_SEP", "Gunakan satu nomor SEP lengkap.", nil)
			return
		}
		filter.NoSEP, filter.Tahun, filter.Bulan = noSEP, 0, nil
	}
	targets := loadTargets(r.Context(), h.repo)
	items, err := h.repo.ListDPJPQueries(r.Context(), filter, targets.SLADPJPQueryHours)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_ERROR", "Gagal memuat daftar query DPJP.", nil)
		return
	}
	enableIDRG := effectiveEnableIDRG(r.Context(), h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{"items": items}, enableIDRG, filter.SMFCode)
}

type createDPJPQueryRequest struct {
	ParentQueryID        *int64     `json:"parent_query_id"`
	NoSEP                string     `json:"no_sep"`
	WaktuQuery           *time.Time `json:"waktu_query"`
	SMFCode              string     `json:"smf_code"`
	KodeDPJP             string     `json:"kode_dpjp"`
	Isu                  string     `json:"isu"`
	FormatQuery          *string    `json:"format_query"`
	FaktaKlinis          *string    `json:"fakta_klinis"`
	OpsiJawaban          []string   `json:"opsi_jawaban"`
	JawabanDPJP          *string    `json:"jawaban_dpjp"`
	EtikaNetralConfirmed bool       `json:"etika_netral_confirmed"`
	WaktuJawab           *time.Time `json:"waktu_jawab"`
	KodeBerubah          *bool      `json:"kode_berubah"`
}

func (h *OperationalHandler) CreateDPJPQuery(w http.ResponseWriter, r *http.Request) {
	var req createDPJPQueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload query DPJP tidak valid.", nil)
		return
	}

	req.NoSEP = strings.TrimSpace(req.NoSEP)
	req.Isu = strings.TrimSpace(req.Isu)
	if req.NoSEP == "" || req.Isu == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "no_sep dan isu wajib diisi.", nil)
		return
	}
	if req.ParentQueryID != nil && (*req.ParentQueryID <= 0 || req.WaktuJawab != nil || req.JawabanDPJP != nil) {
		writeError(w, http.StatusBadRequest, "INVALID_FOLLOW_UP", "Query lanjutan membutuhkan rujukan query awal dan respons baru dari DPJP.", nil)
		return
	}

	var formatQuery *string
	if req.FormatQuery != nil && strings.TrimSpace(*req.FormatQuery) != "" {
		fq := strings.ToUpper(strings.TrimSpace(*req.FormatQuery))
		if !metrics.IsValidDPJPFormatQuery(fq) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "format_query tidak valid. Gunakan FORMAT_A_TIDAK_SPESIFIK, FORMAT_B_TEMUAN_TANPA_DIAGNOSIS, atau FORMAT_C_BERTENTANGAN.", nil)
			return
		}
		formatQuery = &fq
	}

	if formatQuery != nil && !req.EtikaNetralConfirmed {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Konfirmasi etika netral (etika_netral_confirmed) wajib dicentang untuk query terstruktur Format A/B/C.", nil)
		return
	}

	var faktaKlinis *string
	faktaStr := ""
	if req.FaktaKlinis != nil && strings.TrimSpace(*req.FaktaKlinis) != "" {
		s := strings.TrimSpace(*req.FaktaKlinis)
		faktaKlinis = &s
		faktaStr = s
	}

	var jawabanDPJP *string
	if req.JawabanDPJP != nil && strings.TrimSpace(*req.JawabanDPJP) != "" {
		s := strings.TrimSpace(*req.JawabanDPJP)
		jawabanDPJP = &s
	}

	var opsiJawaban []string
	if len(req.OpsiJawaban) > 0 {
		opsiJawaban = metrics.EnsureNeutralOpsiJawaban(req.OpsiJawaban)
	}

	if warnings := metrics.LintQueryNeutrality(req.Isu, faktaStr, opsiJawaban); len(warnings) > 0 {
		writeError(w, http.StatusBadRequest, "LEADING_QUERY_DETECTED",
			"Query terdeteksi mengandung frasa tidak netral atau mengarah ke tarif/severity/klaim. Gunakan bahasa klinis yang netral dan objektif.",
			map[string]any{"ethics_warnings": warnings},
		)
		return
	}

	ctx := r.Context()
	claim, err := h.repo.LookupClaimBySEP(ctx, req.NoSEP)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "SEP_NOT_FOUND", "Nomor SEP tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "LOOKUP_ERROR", "Gagal mencari data SEP.", nil)
		return
	}

	smfCode := strings.ToUpper(strings.TrimSpace(req.SMFCode))
	if smfCode == "" || req.ParentQueryID != nil {
		smfCode = claim.SMFCode
	}
	kodeDPJP := strings.TrimSpace(req.KodeDPJP)
	if kodeDPJP == "" {
		kodeDPJP = claim.KodeDPJP
	}

	waktuQuery := time.Now().UTC()
	if req.WaktuQuery != nil && !req.WaktuQuery.IsZero() {
		waktuQuery = req.WaktuQuery.UTC()
	}
	if req.WaktuJawab != nil && req.WaktuJawab.Before(waktuQuery) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "waktu_jawab tidak boleh lebih awal dari waktu_query.", nil)
		return
	}

	rec := repository.DPJPQueryRecord{
		ParentQueryID:        req.ParentQueryID,
		NoSEP:                req.NoSEP,
		WaktuQuery:           waktuQuery,
		SMFCode:              smfCode,
		KodeDPJP:             kodeDPJP,
		Isu:                  req.Isu,
		FormatQuery:          formatQuery,
		FaktaKlinis:          faktaKlinis,
		OpsiJawaban:          opsiJawaban,
		JawabanDPJP:          jawabanDPJP,
		EtikaNetralConfirmed: req.EtikaNetralConfirmed,
		WaktuJawab:           req.WaktuJawab,
		KodeBerubah:          req.KodeBerubah,
		CreatedBy:            actorIDFromReq(r),
	}

	created, err := h.repo.CreateDPJPQuery(ctx, rec, loadTargets(ctx, h.repo).SLADPJPQueryHours)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrConflict):
			writeError(w, http.StatusConflict, "FOLLOW_UP_EXISTS", "Query lanjutan untuk rujukan ini sudah tercatat.", nil)
		case errors.Is(err, repository.ErrInvalidState):
			writeError(w, http.StatusConflict, "FOLLOW_UP_STATE_INVALID", "Query awal harus berstatus Perlu Klarifikasi Lanjutan.", nil)
		case errors.Is(err, repository.ErrNotFound):
			writeError(w, http.StatusNotFound, "FOLLOW_UP_PARENT_NOT_FOUND", "Query awal untuk SEP dan SMF ini tidak ditemukan.", nil)
		default:
			writeError(w, http.StatusInternalServerError, "CREATE_ERROR", "Gagal menyimpan query DPJP.", nil)
		}
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "CREATE", "dpjp_queries", strconv.FormatInt(created.ID, 10), nil, created, "Input query DPJP")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusCreated, created, enableIDRG, "")
}

type patchDPJPQueryRequest struct {
	WaktuJawab           *time.Time `json:"waktu_jawab"`
	KodeBerubah          *bool      `json:"kode_berubah"`
	Isu                  *string    `json:"isu"`
	FormatQuery          *string    `json:"format_query"`
	FaktaKlinis          *string    `json:"fakta_klinis"`
	OpsiJawaban          *[]string  `json:"opsi_jawaban"`
	JawabanDPJP          *string    `json:"jawaban_dpjp"`
	EtikaNetralConfirmed *bool      `json:"etika_netral_confirmed"`
}

func (h *OperationalHandler) PatchDPJPQuery(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID query DPJP tidak valid.", nil)
		return
	}
	var req patchDPJPQueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload pembaruan query DPJP tidak valid.", nil)
		return
	}

	ctx := r.Context()
	targets := loadTargets(ctx, h.repo)
	existing, err := h.repo.GetDPJPQueryByID(ctx, id, targets.SLADPJPQueryHours)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Data query DPJP tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "READ_ERROR", "Gagal memuat query DPJP.", nil)
		return
	}

	if existing.LatestVerification != nil && (req.WaktuJawab != nil || req.JawabanDPJP != nil ||
		req.Isu != nil || req.FormatQuery != nil || req.FaktaKlinis != nil || req.OpsiJawaban != nil || req.EtikaNetralConfirmed != nil) {
		writeError(w, http.StatusConflict, "DPJP_QUERY_REVIEWED", "Isi query dan respons telah ditelaah. Gunakan query lanjutan bila perlu klarifikasi.", nil)
		return
	}
	if existing.DPJPUserID != nil && (req.WaktuJawab != nil || req.JawabanDPJP != nil) {
		writeError(w, http.StatusConflict, "DPJP_INBOX_RESPONSE_REQUIRED", "Respons query yang sudah ditugaskan dicatat melalui kotak masuk DPJP.", nil)
		return
	}
	if existing.DPJPOpenedAt != nil && (req.Isu != nil || req.FormatQuery != nil || req.FaktaKlinis != nil ||
		req.OpsiJawaban != nil || req.EtikaNetralConfirmed != nil) {
		writeError(w, http.StatusConflict, "DPJP_QUERY_OPENED", "Isi query sudah dibuka oleh DPJP.", nil)
		return
	}

	before := *existing
	textMutated := false
	if req.WaktuJawab != nil {
		wj := req.WaktuJawab.UTC()
		if wj.Before(existing.WaktuQuery) {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "waktu_jawab tidak boleh lebih awal dari waktu_query.", nil)
			return
		}
		existing.WaktuJawab = &wj
	}
	if req.KodeBerubah != nil {
		existing.KodeBerubah = req.KodeBerubah
	}
	if req.Isu != nil && strings.TrimSpace(*req.Isu) != "" {
		existing.Isu = strings.TrimSpace(*req.Isu)
		textMutated = true
	}
	if req.FormatQuery != nil {
		fq := strings.ToUpper(strings.TrimSpace(*req.FormatQuery))
		if fq == "" {
			existing.FormatQuery = nil
		} else {
			if !metrics.IsValidDPJPFormatQuery(fq) {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "format_query tidak valid. Gunakan FORMAT_A_TIDAK_SPESIFIK, FORMAT_B_TEMUAN_TANPA_DIAGNOSIS, atau FORMAT_C_BERTENTANGAN.", nil)
				return
			}
			existing.FormatQuery = &fq
		}
	}
	if req.FaktaKlinis != nil {
		s := strings.TrimSpace(*req.FaktaKlinis)
		if s == "" {
			existing.FaktaKlinis = nil
		} else {
			existing.FaktaKlinis = &s
		}
		textMutated = true
	}
	if req.OpsiJawaban != nil {
		if len(*req.OpsiJawaban) == 0 {
			existing.OpsiJawaban = nil
		} else {
			existing.OpsiJawaban = metrics.EnsureNeutralOpsiJawaban(*req.OpsiJawaban)
		}
		textMutated = true
	}
	if req.JawabanDPJP != nil {
		s := strings.TrimSpace(*req.JawabanDPJP)
		if s == "" {
			existing.JawabanDPJP = nil
		} else {
			existing.JawabanDPJP = &s
		}
	}
	if req.EtikaNetralConfirmed != nil {
		existing.EtikaNetralConfirmed = *req.EtikaNetralConfirmed
	}

	if existing.FormatQuery != nil && !existing.EtikaNetralConfirmed {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Konfirmasi etika netral (etika_netral_confirmed) wajib dicentang untuk query terstruktur Format A/B/C.", nil)
		return
	}

	if textMutated {
		faktaStr := ""
		if existing.FaktaKlinis != nil {
			faktaStr = *existing.FaktaKlinis
		}
		if warnings := metrics.LintQueryNeutrality(existing.Isu, faktaStr, existing.OpsiJawaban); len(warnings) > 0 {
			writeError(w, http.StatusBadRequest, "LEADING_QUERY_DETECTED",
				"Query terdeteksi mengandung frasa tidak netral atau mengarah ke tarif/severity/klaim. Gunakan bahasa klinis yang netral dan objektif.",
				map[string]any{"ethics_warnings": warnings},
			)
			return
		}
	}

	updated, err := h.repo.UpdateDPJPQuery(ctx, *existing, targets.SLADPJPQueryHours)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UPDATE_ERROR", "Gagal memperbarui query DPJP.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "UPDATE", "dpjp_queries", strconv.FormatInt(updated.ID, 10), before, updated, "Update respons query DPJP")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, updated, enableIDRG, "")
}

// --- 4. Coding Audits (D05 — wajib smf_code sesuai C1) ---

func (h *OperationalHandler) ListCodingAudits(w http.ResponseWriter, r *http.Request) {
	filter, err := parseOperationalFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}
	items, err := h.repo.ListCodingAudits(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_ERROR", "Gagal memuat daftar audit koding.", nil)
		return
	}
	enableIDRG := effectiveEnableIDRG(r.Context(), h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{"items": items}, enableIDRG, filter.SMFCode)
}

type createCodingAuditRequest struct {
	Tahun               int    `json:"tahun"`
	Bulan               int    `json:"bulan"`
	KodeKoder           string `json:"kode_koder"`
	SMFCode             string `json:"smf_code"`
	Sampel              int    `json:"sampel"`
	Benar               int    `json:"benar"`
	SalahBerdampakTarif int    `json:"salah_berdampak_tarif"`
	KesalahanUtama      string `json:"kesalahan_utama"`
}

func (h *OperationalHandler) CreateCodingAudit(w http.ResponseWriter, r *http.Request) {
	var req createCodingAuditRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload audit koding tidak valid.", nil)
		return
	}

	req.KodeKoder = strings.ToUpper(strings.TrimSpace(req.KodeKoder))
	req.SMFCode = strings.ToUpper(strings.TrimSpace(req.SMFCode))
	scope := middleware.SMFScopeFromContext(r.Context())
	if scope != "" && req.SMFCode != scope {
		writeError(w, http.StatusForbidden, "SMF_SCOPE_FORBIDDEN", "SMF rekap berada di luar cakupan permintaan.", nil)
		return
	}
	if req.SMFCode == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "smf_code wajib diisi sesuai kontrak C1.", nil)
		return
	}
	if req.KodeKoder == "" || utf8.RuneCountInString(req.KodeKoder) > 32 || req.Tahun < 2020 || req.Bulan < 1 || req.Bulan > 12 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tahun, bulan (1-12), dan kode_koder wajib valid.", nil)
		return
	}
	if req.Sampel <= 0 || req.Benar < 0 || req.Benar > req.Sampel || req.SalahBerdampakTarif < 0 || req.SalahBerdampakTarif > (req.Sampel-req.Benar) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Nilai sampel, benar, dan salah_berdampak_tarif tidak konsisten.", nil)
		return
	}

	rec := repository.CodingAuditRecord{
		Tahun:               req.Tahun,
		Bulan:               req.Bulan,
		KodeKoder:           req.KodeKoder,
		SMFCode:             req.SMFCode,
		Sampel:              req.Sampel,
		Benar:               req.Benar,
		SalahBerdampakTarif: req.SalahBerdampakTarif,
		KesalahanUtama:      strings.TrimSpace(req.KesalahanUtama),
		AuditedBy:           actorIDFromReq(r),
	}

	ctx := r.Context()
	created, err := h.repo.CreateCodingAudit(ctx, rec)
	if errors.Is(err, repository.ErrCodingAuditMixedSource) {
		writeError(w, http.StatusConflict, "AUDIT_MIXED_SOURCE", "Rekap periode, koder, dan SMF ini dihitung dari telaah per SEP. Perbarui hasil melalui register Telaah SEP.", nil)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CREATE_ERROR", "Gagal menyimpan hasil audit koding.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "CREATE", "coding_audits", strconv.FormatInt(created.ID, 10), nil, created, "Input audit koding D05")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusCreated, created, enableIDRG, "")
}

// --- 5. iDRG Parallel Cases (D06, D07) ---

func (h *OperationalHandler) ListIDRGParallel(w http.ResponseWriter, r *http.Request) {
	filter, err := parseDashboardFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}
	items, err := h.repo.ListIDRGParallelCases(r.Context(), filter, strings.TrimSpace(r.URL.Query().Get("no_sep")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_ERROR", "Gagal memuat daftar koding paralel iDRG.", nil)
		return
	}
	enableIDRG := effectiveEnableIDRG(r.Context(), h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{"items": items}, enableIDRG, filter.SMFCode)
}

func (h *OperationalHandler) GetIDRGParallelDetail(w http.ResponseWriter, r *http.Request) {
	noSEP := strings.TrimSpace(r.Header.Get("X-Claim-SEP"))
	if noSEP == "" || utf8.RuneCountInString(noSEP) > 40 {
		writeError(w, http.StatusBadRequest, "INVALID_SEP", "Pilih nomor SEP yang valid.", nil)
		return
	}
	ctx := r.Context()
	scope := middleware.SMFScopeFromContext(ctx)
	detail, err := h.repo.GetIDRGParallelDetail(ctx, noSEP, scope)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "SEP_NOT_FOUND", "Nomor SEP tidak ditemukan pada cakupan klaim.", nil)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LOOKUP_ERROR", "Gagal memuat pembanding INA-CBG dan koding paralel.", nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, struct {
		repository.IDRGParallelDetail
		CanSyncEKlaim bool `json:"can_sync_eklaim"`
	}{detail, h.canSyncClaimIDRG()}, effectiveEnableIDRG(ctx, h.repo, h.enableIDRG), scope)
}

type createIDRGParallelRequest struct {
	NoSEP             string  `json:"no_sep"`
	IDRGCode          string  `json:"idrg_code"`
	SeverityIDRG      string  `json:"severity_idrg"`
	TarifIDRGSimulasi *int64  `json:"tarif_idrg_simulasi"`
	Status            string  `json:"status"`
	PenyebabBeda      *string `json:"penyebab_beda"`
	Catatan           string  `json:"catatan"`
}

func (h *OperationalHandler) CreateIDRGParallel(w http.ResponseWriter, r *http.Request) {
	var req createIDRGParallelRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Payload koding paralel iDRG tidak valid.", nil)
		return
	}

	req.NoSEP = strings.TrimSpace(req.NoSEP)
	req.IDRGCode = strings.ToUpper(strings.TrimSpace(req.IDRGCode))
	req.SeverityIDRG = strings.ToUpper(strings.TrimSpace(req.SeverityIDRG))

	req.Status = strings.ToUpper(strings.TrimSpace(req.Status))
	if req.Status == "" {
		req.Status = repository.IDRGParallelReady
	}
	if req.NoSEP == "" || utf8.RuneCountInString(req.NoSEP) > 40 || utf8.RuneCountInString(req.IDRGCode) > 32 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Pilih SEP yang valid dan gunakan maksimal 32 karakter untuk kode iDRG.", nil)
		return
	}
	if req.Status != repository.IDRGParallelDraft && req.Status != repository.IDRGParallelReady {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Status harus DRAFT atau READY.", nil)
		return
	}
	if req.Status == repository.IDRGParallelReady && req.IDRGCode == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Isi kode iDRG untuk menyimpan sampel.", nil)
		return
	}
	if req.Status == repository.IDRGParallelReady && eklaim.InvalidIDRGCode(req.IDRGCode) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Hasil iDRG ungroupable hanya dapat disimpan sebagai draf.", nil)
		return
	}
	if req.TarifIDRGSimulasi != nil && *req.TarifIDRGSimulasi <= 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Tarif iDRG harus lebih dari Rp0. Kosongkan jika belum tersedia.", nil)
		return
	}
	if _, ok := metrics.SeverityOrdinal(req.SeverityIDRG); req.SeverityIDRG != "" && !ok {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Severity iDRG harus salah satu dari 0, I, II, III.", nil)
		return
	}
	if req.PenyebabBeda != nil {
		pb := strings.ToUpper(strings.TrimSpace(*req.PenyebabBeda))
		if pb == "" {
			req.PenyebabBeda = nil
		} else if pb != "D" && pb != "S" && pb != "A" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "penyebab_beda harus D, S, atau A.", nil)
			return
		} else {
			req.PenyebabBeda = &pb
		}
	}

	ctx := r.Context()
	scope := middleware.SMFScopeFromContext(ctx)
	rec := repository.IDRGParallelRecord{
		IDRGParallelBaseline: repository.IDRGParallelBaseline{NoSEP: req.NoSEP},
		IDRGGrouping: repository.IDRGGrouping{
			IDRGCode: req.IDRGCode, SeverityIDRG: req.SeverityIDRG, TarifIDRGSimulasi: req.TarifIDRGSimulasi,
		},
		Status: req.Status, PenyebabBeda: req.PenyebabBeda,
		Catatan: strings.TrimSpace(req.Catatan), CodedBy: actorIDFromReq(r),
	}

	created, err := h.repo.UpsertIDRGParallelCase(ctx, rec, scope)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "SEP_NOT_FOUND", "Nomor SEP tidak ditemukan pada cakupan klaim.", nil)
		return
	}
	if errors.Is(err, repository.ErrInvalidState) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Sampel memerlukan pasangan tarif atau severity INA-CBG dan iDRG yang valid. Simpan draf jika belum tersedia.", nil)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CREATE_ERROR", "Gagal menyimpan koding paralel iDRG.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "CREATE", "idrg_parallel_cases", strconv.FormatInt(created.ID, 10), nil, created, "Input koding paralel iDRG")
	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusCreated, created, enableIDRG, scope)
}

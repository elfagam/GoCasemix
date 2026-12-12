package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/xlsxkit"
)

var (
	selfAuditCheckOptions  = []string{"YA", "TIDAK", "NA"}
	selfAuditStatusOptions = []string{"SIAP_KIRIM", "PERLU_REVISI", "SELESAI_REVISI"}
)

// SelfAuditHandler serves Modul A (Kit Self-Audit 8 Butir Pre-Submit & .xlsx) endpoints.
type SelfAuditHandler struct {
	repo       repository.Repository
	enableIDRG bool
}

// NewSelfAuditHandler constructs a handler for coding self-audit operations.
func NewSelfAuditHandler(repo repository.Repository, enableIDRG bool) *SelfAuditHandler {
	return &SelfAuditHandler{repo: repo, enableIDRG: enableIDRG}
}

func parseSelfAuditFilter(r *http.Request) (repository.SelfAuditFilter, error) {
	q := r.URL.Query()
	var f repository.SelfAuditFilter

	// SMF scope from context strictly overrides query parameter for KETUA_SMF.
	smfScope := middleware.SMFScopeFromContext(r.Context())
	if smfScope != "" {
		f.SMFCode = smfScope
	} else {
		f.SMFCode = strings.ToUpper(strings.TrimSpace(q.Get("smf_code")))
	}

	f.KodeKoder = strings.TrimSpace(q.Get("kode_koder"))
	f.NoSEP = strings.TrimSpace(q.Get("no_sep"))

	rawStatus := strings.ToUpper(strings.TrimSpace(q.Get("status_pre_submit")))
	if rawStatus == "" {
		rawStatus = strings.ToUpper(strings.TrimSpace(q.Get("status")))
	}
	if rawStatus != "" {
		if _, err := validateSelfAuditStatus(rawStatus); err != nil {
			return f, errInvalidParam("status_pre_submit")
		}
		f.StatusPreSubmit = rawStatus
	}

	if raw := strings.TrimSpace(q.Get("tahun")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 2020 || parsed > 2100 {
			return f, errInvalidParam("tahun")
		}
		f.Tahun = parsed
	}
	if raw := strings.TrimSpace(q.Get("bulan")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 12 {
			return f, errInvalidParam("bulan")
		}
		f.Bulan = &parsed
	}
	return f, nil
}

func validateSelfAuditCheck(field, raw string) (string, error) {
	v := strings.ToUpper(strings.TrimSpace(raw))
	if v == "" {
		return "YA", nil
	}
	switch v {
	case "YA", "Y":
		return "YA", nil
	case "TIDAK", "T":
		return "TIDAK", nil
	case "NA", "N/A":
		return "NA", nil
	default:
		return "", fmt.Errorf("%s harus bernilai YA, TIDAK, atau NA", field)
	}
}

func validateSelfAuditStatus(raw string) (string, error) {
	v := strings.ToUpper(strings.TrimSpace(raw))
	switch v {
	case "SIAP_KIRIM", "PERLU_REVISI", "SELESAI_REVISI":
		return v, nil
	default:
		return "", errors.New("status_pre_submit harus SIAP_KIRIM, PERLU_REVISI, atau SELESAI_REVISI")
	}
}

func defaultKodeKoderFromReq(r *http.Request, repo repository.Repository) string {
	u, ok := middleware.AuthUserFromContext(r.Context())
	if !ok {
		return ""
	}
	if dbUser, err := repo.GetUserByID(r.Context(), u.UserID); err == nil && dbUser != nil {
		if dbUser.KodeKoder != nil && strings.TrimSpace(*dbUser.KodeKoder) != "" {
			return strings.TrimSpace(*dbUser.KodeKoder)
		}
		if strings.TrimSpace(dbUser.Username) != "" {
			return strings.ToUpper(strings.TrimSpace(dbUser.Username))
		}
	}
	return strings.ToUpper(strings.TrimSpace(u.Username))
}

// List handles GET /api/v1/coding-self-audits and GET /api/v1/self-audits.
func (h *SelfAuditHandler) List(w http.ResponseWriter, r *http.Request) {
	filter, err := parseSelfAuditFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	items, err := h.repo.ListCodingSelfAudits(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_ERROR", "Gagal memuat daftar self-audit koding.", nil)
		return
	}
	summary, err := h.repo.QueryCodingSelfAuditSummary(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SUMMARY_ERROR", "Gagal menghitung ringkasan self-audit koding.", nil)
		return
	}

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{
		"items":   items,
		"summary": summary,
	}, enableIDRG, filter.SMFCode)
}

// Summary handles GET /api/v1/coding-self-audits/summary and GET /api/v1/self-audits/summary.
func (h *SelfAuditHandler) Summary(w http.ResponseWriter, r *http.Request) {
	filter, err := parseSelfAuditFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	summary, err := h.repo.QueryCodingSelfAuditSummary(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SUMMARY_ERROR", "Gagal menghitung ringkasan self-audit koding.", nil)
		return
	}

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, summary, enableIDRG, filter.SMFCode)
}

type upsertSelfAuditReq struct {
	NoSEP               string `json:"no_sep"`
	TglAudit            string `json:"tgl_audit"`
	KodeKoder           string `json:"kode_koder"`
	CekDUKonsisten      string `json:"cek_du_konsisten"`
	CekDSBerbukti       string `json:"cek_ds_berbukti"`
	CekDSTidakTerlewat  string `json:"cek_ds_tidak_terlewat"`
	CekSpesifikQuery    string `json:"cek_spesifik_query"`
	CekKamusIMBenar     string `json:"cek_kamus_im_benar"`
	CekProsedurSesuai   string `json:"cek_prosedur_sesuai"`
	CekBerkasLengkap    string `json:"cek_berkas_lengkap"`
	CekGrouperWajar     string `json:"cek_grouper_wajar"`
	CatatanPembelajaran string `json:"catatan_pembelajaran"`
	CatatanTemuan       string `json:"catatan_temuan"` // alias fallback
	StatusPreSubmit     string `json:"status_pre_submit"`
}

// Upsert handles POST /api/v1/coding-self-audits and POST /api/v1/self-audits.
func (h *SelfAuditHandler) Upsert(w http.ResponseWriter, r *http.Request) {
	var req upsertSelfAuditReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid.", nil)
		return
	}

	req.NoSEP = strings.TrimSpace(req.NoSEP)
	if req.NoSEP == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "no_sep wajib diisi.", nil)
		return
	}

	ctx := r.Context()
	claim, err := h.repo.LookupClaimBySEP(ctx, req.NoSEP)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "CLAIM_NOT_FOUND", "No. SEP tidak ditemukan pada tabel klaim.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "LOOKUP_ERROR", "Gagal memeriksa No. SEP.", nil)
		return
	}

	smfScope := middleware.SMFScopeFromContext(ctx)
	if smfScope != "" && claim.SMFCode != smfScope {
		writeError(w, http.StatusForbidden, "SMF_SCOPE_FORBIDDEN", "No. SEP berada di luar cakupan SMF akun Anda.", nil)
		return
	}

	tglAuditStr := strings.TrimSpace(req.TglAudit)
	if tglAuditStr == "" {
		tglAuditStr = time.Now().UTC().Format("2006-01-02")
	} else {
		parsedDate, dateErr := xlsxkit.ParseDateFlexible(tglAuditStr)
		if dateErr != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_audit tidak valid (gunakan YYYY-MM-DD).", nil)
			return
		}
		tglAuditStr = parsedDate.Format("2006-01-02")
	}

	kodeKoder := strings.TrimSpace(req.KodeKoder)
	if kodeKoder == "" {
		kodeKoder = defaultKodeKoderFromReq(r, h.repo)
	}
	if kodeKoder == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "kode_koder wajib diisi.", nil)
		return
	}

	cekDU, err := validateSelfAuditCheck("cek_du_konsisten", req.CekDUKonsisten)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	cekDSBerbukti, err := validateSelfAuditCheck("cek_ds_berbukti", req.CekDSBerbukti)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	cekDSTerlewat, err := validateSelfAuditCheck("cek_ds_tidak_terlewat", req.CekDSTidakTerlewat)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	cekSpesifik, err := validateSelfAuditCheck("cek_spesifik_query", req.CekSpesifikQuery)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	cekKamus, err := validateSelfAuditCheck("cek_kamus_im_benar", req.CekKamusIMBenar)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	cekProsedur, err := validateSelfAuditCheck("cek_prosedur_sesuai", req.CekProsedurSesuai)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	cekBerkas, err := validateSelfAuditCheck("cek_berkas_lengkap", req.CekBerkasLengkap)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}
	cekGrouper, err := validateSelfAuditCheck("cek_grouper_wajar", req.CekGrouperWajar)
	if err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
		return
	}

	temuan := metrics.CountSelfAuditFindings(
		cekDU, cekDSBerbukti, cekDSTerlewat, cekSpesifik,
		cekKamus, cekProsedur, cekBerkas, cekGrouper,
	)

	statusPre := strings.ToUpper(strings.TrimSpace(req.StatusPreSubmit))
	if statusPre == "" {
		if temuan > 0 {
			statusPre = "PERLU_REVISI"
		} else {
			statusPre = "SIAP_KIRIM"
		}
	} else {
		if statusPre, err = validateSelfAuditStatus(statusPre); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
			return
		}
	}

	catatan := strings.TrimSpace(req.CatatanPembelajaran)
	if catatan == "" {
		catatan = strings.TrimSpace(req.CatatanTemuan)
	}

	rec := repository.CodingSelfAuditRecord{
		NoSEP:               req.NoSEP,
		TglAudit:            tglAuditStr,
		SMFCode:             claim.SMFCode,
		KodeKoder:           kodeKoder,
		CekDUKonsisten:      cekDU,
		CekDSBerbukti:       cekDSBerbukti,
		CekDSTidakTerlewat:  cekDSTerlewat,
		CekSpesifikQuery:    cekSpesifik,
		CekKamusIMBenar:     cekKamus,
		CekProsedurSesuai:   cekProsedur,
		CekBerkasLengkap:    cekBerkas,
		CekGrouperWajar:     cekGrouper,
		JumlahTemuan:        temuan,
		CatatanPembelajaran: catatan,
		StatusPreSubmit:     statusPre,
		AuditedBy:           actorIDFromReq(r),
	}

	saved, err := h.repo.UpsertCodingSelfAudit(ctx, rec)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UPSERT_ERROR", "Gagal menyimpan self-audit koding.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "UPSERT", "coding_self_audits", strconv.FormatInt(saved.ID, 10), nil, map[string]any{
		"no_sep":            saved.NoSEP,
		"kode_koder":        saved.KodeKoder,
		"jumlah_temuan":     saved.JumlahTemuan,
		"status_pre_submit": saved.StatusPreSubmit,
	}, "Simpan self-audit 8 butir pre-submit")

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusCreated, saved, enableIDRG, claim.SMFCode)
}

type patchSelfAuditReq struct {
	TglAudit            *string `json:"tgl_audit"`
	KodeKoder           *string `json:"kode_koder"`
	CekDUKonsisten      *string `json:"cek_du_konsisten"`
	CekDSBerbukti       *string `json:"cek_ds_berbukti"`
	CekDSTidakTerlewat  *string `json:"cek_ds_tidak_terlewat"`
	CekSpesifikQuery    *string `json:"cek_spesifik_query"`
	CekKamusIMBenar     *string `json:"cek_kamus_im_benar"`
	CekProsedurSesuai   *string `json:"cek_prosedur_sesuai"`
	CekBerkasLengkap    *string `json:"cek_berkas_lengkap"`
	CekGrouperWajar     *string `json:"cek_grouper_wajar"`
	CatatanPembelajaran *string `json:"catatan_pembelajaran"`
	CatatanTemuan       *string `json:"catatan_temuan"`
	StatusPreSubmit     *string `json:"status_pre_submit"`
}

// Patch handles PATCH /api/v1/coding-self-audits/{id} and PATCH /api/v1/self-audits/{id}.
func (h *SelfAuditHandler) Patch(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID self-audit tidak valid.", nil)
		return
	}

	ctx := r.Context()
	existing, err := h.repo.GetCodingSelfAuditByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Data self-audit tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "READ_ERROR", "Gagal membaca data self-audit.", nil)
		return
	}

	smfScope := middleware.SMFScopeFromContext(ctx)
	if smfScope != "" && existing.SMFCode != smfScope {
		writeError(w, http.StatusForbidden, "SMF_SCOPE_FORBIDDEN", "Data self-audit berada di luar cakupan SMF akun Anda.", nil)
		return
	}

	var req patchSelfAuditReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "Format JSON tidak valid.", nil)
		return
	}

	updated := *existing
	if req.TglAudit != nil && strings.TrimSpace(*req.TglAudit) != "" {
		parsedDate, dateErr := xlsxkit.ParseDateFlexible(*req.TglAudit)
		if dateErr != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "tgl_audit tidak valid (gunakan YYYY-MM-DD).", nil)
			return
		}
		updated.TglAudit = parsedDate.Format("2006-01-02")
	}
	if req.KodeKoder != nil && strings.TrimSpace(*req.KodeKoder) != "" {
		updated.KodeKoder = strings.TrimSpace(*req.KodeKoder)
	}

	applyCheck := func(field string, ptr *string, dst *string) error {
		if ptr == nil {
			return nil
		}
		v, vErr := validateSelfAuditCheck(field, *ptr)
		if vErr != nil {
			return vErr
		}
		*dst = v
		return nil
	}

	for _, c := range []struct {
		field string
		ptr   *string
		dst   *string
	}{
		{"cek_du_konsisten", req.CekDUKonsisten, &updated.CekDUKonsisten},
		{"cek_ds_berbukti", req.CekDSBerbukti, &updated.CekDSBerbukti},
		{"cek_ds_tidak_terlewat", req.CekDSTidakTerlewat, &updated.CekDSTidakTerlewat},
		{"cek_spesifik_query", req.CekSpesifikQuery, &updated.CekSpesifikQuery},
		{"cek_kamus_im_benar", req.CekKamusIMBenar, &updated.CekKamusIMBenar},
		{"cek_prosedur_sesuai", req.CekProsedurSesuai, &updated.CekProsedurSesuai},
		{"cek_berkas_lengkap", req.CekBerkasLengkap, &updated.CekBerkasLengkap},
		{"cek_grouper_wajar", req.CekGrouperWajar, &updated.CekGrouperWajar},
	} {
		if cErr := applyCheck(c.field, c.ptr, c.dst); cErr != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", cErr.Error(), nil)
			return
		}
	}

	if req.CatatanPembelajaran != nil {
		updated.CatatanPembelajaran = strings.TrimSpace(*req.CatatanPembelajaran)
	} else if req.CatatanTemuan != nil {
		updated.CatatanPembelajaran = strings.TrimSpace(*req.CatatanTemuan)
	}

	if req.StatusPreSubmit != nil {
		st, stErr := validateSelfAuditStatus(*req.StatusPreSubmit)
		if stErr != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", stErr.Error(), nil)
			return
		}
		updated.StatusPreSubmit = st
	}

	updated.AuditedBy = actorIDFromReq(r)

	saved, err := h.repo.UpdateCodingSelfAudit(ctx, updated)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UPDATE_ERROR", "Gagal memperbarui self-audit koding.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "UPDATE", "coding_self_audits", strconv.FormatInt(saved.ID, 10),
		map[string]any{
			"jumlah_temuan":     existing.JumlahTemuan,
			"status_pre_submit": existing.StatusPreSubmit,
		},
		map[string]any{
			"jumlah_temuan":     saved.JumlahTemuan,
			"status_pre_submit": saved.StatusPreSubmit,
		},
		"Perbarui self-audit 8 butir pre-submit",
	)

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, saved, enableIDRG, saved.SMFCode)
}

// Delete handles DELETE /api/v1/coding-self-audits/{id} and DELETE /api/v1/self-audits/{id}.
func (h *SelfAuditHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "ID self-audit tidak valid.", nil)
		return
	}

	ctx := r.Context()
	existing, err := h.repo.GetCodingSelfAuditByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Data self-audit tidak ditemukan.", nil)
			return
		}
		writeError(w, http.StatusInternalServerError, "READ_ERROR", "Gagal membaca data self-audit.", nil)
		return
	}

	smfScope := middleware.SMFScopeFromContext(ctx)
	if smfScope != "" && existing.SMFCode != smfScope {
		writeError(w, http.StatusForbidden, "SMF_SCOPE_FORBIDDEN", "Data self-audit berada di luar cakupan SMF akun Anda.", nil)
		return
	}

	if err := h.repo.DeleteCodingSelfAudit(ctx, id); err != nil {
		writeError(w, http.StatusInternalServerError, "DELETE_ERROR", "Gagal menghapus data self-audit.", nil)
		return
	}

	middleware.RecordAudit(ctx, h.repo, r, "DELETE", "coding_self_audits", strconv.FormatInt(id, 10), map[string]any{
		"no_sep":            existing.NoSEP,
		"kode_koder":        existing.KodeKoder,
		"status_pre_submit": existing.StatusPreSubmit,
	}, nil, "Hapus self-audit 8 butir")

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, map[string]any{"deleted_id": id}, enableIDRG, existing.SMFCode)
}

// DownloadTemplateXLSX handles GET /api/v1/coding-self-audits/template.xlsx and /api/v1/self-audits/template.xlsx.
func (h *SelfAuditHandler) DownloadTemplateXLSX(w http.ResponseWriter, _ *http.Request) {
	petunjukSheet := xlsxkit.SheetSpec{
		Name:         "Petunjuk",
		FreezeHeader: true,
		Columns: []xlsxkit.ColumnSpec{
			{Header: "Bagian", Width: 26},
			{Header: "Panduan Kit Self-Audit 8 Butir Pre-Submit (Zero-PII)", Width: 90},
		},
		Rows: [][]any{
			{"Kebijakan Zero-PII", "Gunakan No. SEP sebagai satu-satunya kunci klaim. DILARANG mencantumkan No. RM, Nama Pasien, NIK, Tgl Lahir, Alamat, atau No. HP. Kolom PII akan otomatis dibuang saat impor."},
			{"Prinsip Non-Punitif", "Self-Audit 8 Butir adalah alat bantu belajar dan pencegahan sebelum klaim dikirim ke BPJS, bukan alat sanksi individu."},
			{"Sheet Data", "Isi data pada sheet 'Self-Audit' mulai baris ke-2. Jangan mengubah nama kolom header pada baris ke-1."},
			{"Format Tanggal", "Gunakan format YYYY-MM-DD (contoh: 2026-03-15) atau DD/MM/YYYY pada kolom Tgl Audit."},
			{"Nilai 8 Butir Cek", "Pilih YA (sesuai), TIDAK (ada temuan / perlu perbaikan), atau NA (tidak berlaku untuk kasus tersebut)."},
			{"Status Pre-Submit", "Pilih SIAP_KIRIM, PERLU_REVISI, atau SELESAI_REVISI. Jika dikosongkan, sistem otomatis menetapkan PERLU_REVISI bila ada butir bernilai TIDAK."},
			{"Batas Impor", "Maksimal ukuran file 5 MB dan maksimal 1.000 baris data. Baris dengan No. SEP yang sama akan diperbarui secara idempoten (upsert)."},
		},
	}

	selfAuditSheet := xlsxkit.SheetSpec{
		Name:           "Self-Audit",
		FreezeHeader:   true,
		ValidationRows: xlsxkit.DefaultMaxRows + 1,
		Columns: []xlsxkit.ColumnSpec{
			{Header: "No. SEP", Width: 24},
			{Header: "Tgl Audit", Width: 15},
			{Header: "Kode Koder", Width: 16},
			{Header: "1. DU Konsisten", Width: 18, Dropdown: selfAuditCheckOptions},
			{Header: "2. DS Berbukti", Width: 18, Dropdown: selfAuditCheckOptions},
			{Header: "3. Tidak Ada DS Terlewat", Width: 22, Dropdown: selfAuditCheckOptions},
			{Header: "4. Spesifik / Query DPJP", Width: 22, Dropdown: selfAuditCheckOptions},
			{Header: "5. Kamus IM Benar", Width: 18, Dropdown: selfAuditCheckOptions},
			{Header: "6. Prosedur Sesuai Laporan", Width: 24, Dropdown: selfAuditCheckOptions},
			{Header: "7. Berkas Lengkap", Width: 18, Dropdown: selfAuditCheckOptions},
			{Header: "8. Hasil Grouper Wajar", Width: 20, Dropdown: selfAuditCheckOptions},
			{Header: "Status Pre-Submit", Width: 18, Dropdown: selfAuditStatusOptions},
			{Header: "Catatan Pembelajaran", Width: 40},
		},
	}

	panduanSheet := xlsxkit.SheetSpec{
		Name:         "Panduan 8 Butir",
		FreezeHeader: true,
		Columns: []xlsxkit.ColumnSpec{
			{Header: "No", Width: 6},
			{Header: "Butir Pemeriksaan", Width: 34},
			{Header: "Pertanyaan Kunci Pre-Submit", Width: 72},
		},
		Rows: [][]any{
			{1, "DU Konsisten", "Apakah Diagnosis Utama konsisten dengan resume medis dan sebab utama pasien dirawat?"},
			{2, "DS Berbukti", "Apakah setiap Diagnosis Sekunder didukung bukti klinis, terapi, atau pemeriksaan penunjang?"},
			{3, "Tidak Ada DS Terlewat", "Apakah seluruh komorbiditas / komplikasi relevan yang ditata laksana sudah dikodekan?"},
			{4, "Spesifik / Query DPJP", "Apakah diagnosis sudah spesifik hingga digit terakhir atau sudah dikonfirmasi via query netral DPJP?"},
			{5, "Kamus IM Benar", "Apakah penggunaan Kamus IM / pedoman koding iDRG dan aturan kombinasi sudah tepat?"},
			{6, "Prosedur Sesuai Laporan", "Apakah kode prosedur ICD-9-CM sesuai dengan laporan operasi / tindakan medis?"},
			{7, "Berkas Lengkap", "Apakah berkas pendukung utama (resume, lab, radiologi, laporan OP) sudah lengkap?"},
			{8, "Hasil Grouper Wajar", "Apakah hasil grouper (CMG/severity/tarif) wajar terhadap gambaran klinis pasien?"},
		},
	}

	refSheet := xlsxkit.SheetSpec{
		Name:         "Referensi",
		FreezeHeader: true,
		Columns: []xlsxkit.ColumnSpec{
			{Header: "Dimensi", Width: 22},
			{Header: "Kode", Width: 20},
			{Header: "Keterangan", Width: 56},
		},
		Rows: [][]any{
			{"Pilihan Butir", "YA", "Sesuai standar koding iDRG, tidak ada temuan"},
			{"Pilihan Butir", "TIDAK", "Ditemukan ketidaksesuaian (dihitung sebagai 1 temuan)"},
			{"Pilihan Butir", "NA", "Tidak berlaku untuk kasus ini (tidak masuk pembagi temuan)"},
			{"Status Pre-Submit", "SIAP_KIRIM", "Berkas siap diajukan ke BPJS tanpa revisi"},
			{"Status Pre-Submit", "PERLU_REVISI", "Masih ada temuan yang perlu diperbaiki sebelum submit"},
			{"Status Pre-Submit", "SELESAI_REVISI", "Temuan telah direvisi dan berkas siap diajukan"},
		},
	}

	payload, err := xlsxkit.BuildWorkbook(petunjukSheet, selfAuditSheet, panduanSheet, refSheet)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TEMPLATE_ERROR", "Gagal membuat template Excel Self-Audit 8 Butir.", nil)
		return
	}

	w.Header().Set("Content-Type", xlsxContentType)
	w.Header().Set("Content-Disposition", `attachment; filename="template-self-audit-8-butir-idrg.xlsx"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

// ExportXLSX handles GET /api/v1/coding-self-audits/export.xlsx and /api/v1/self-audits/export.xlsx.
func (h *SelfAuditHandler) ExportXLSX(w http.ResponseWriter, r *http.Request) {
	filter, err := parseSelfAuditFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	items, err := h.repo.ListCodingSelfAudits(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal mengekspor data self-audit koding.", nil)
		return
	}
	summary, err := h.repo.QueryCodingSelfAuditSummary(ctx, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal menyusun rekap self-audit koding.", nil)
		return
	}

	dataRows := make([][]any, 0, len(items))
	for _, rec := range items {
		dataRows = append(dataRows, []any{
			rec.NoSEP,
			rec.TglAudit,
			rec.SMFCode,
			rec.KodeKoder,
			rec.CekDUKonsisten,
			rec.CekDSBerbukti,
			rec.CekDSTidakTerlewat,
			rec.CekSpesifikQuery,
			rec.CekKamusIMBenar,
			rec.CekProsedurSesuai,
			rec.CekBerkasLengkap,
			rec.CekGrouperWajar,
			rec.JumlahTemuan,
			rec.StatusPreSubmit,
			rec.CatatanPembelajaran,
		})
	}

	detailSheet := xlsxkit.SheetSpec{
		Name:         "Self-Audit",
		FreezeHeader: true,
		Columns: []xlsxkit.ColumnSpec{
			{Header: "No. SEP", Width: 24},
			{Header: "Tgl Audit", Width: 15},
			{Header: "SMF", Width: 18},
			{Header: "Kode Koder", Width: 16},
			{Header: "1. DU Konsisten", Width: 16},
			{Header: "2. DS Berbukti", Width: 16},
			{Header: "3. Tidak Ada DS Terlewat", Width: 22},
			{Header: "4. Spesifik / Query DPJP", Width: 22},
			{Header: "5. Kamus IM Benar", Width: 18},
			{Header: "6. Prosedur Sesuai Laporan", Width: 24},
			{Header: "7. Berkas Lengkap", Width: 18},
			{Header: "8. Hasil Grouper Wajar", Width: 20},
			{Header: "Jumlah Temuan", Width: 15},
			{Header: "Status Pre-Submit", Width: 18},
			{Header: "Catatan Pembelajaran", Width: 40},
		},
		Rows: dataRows,
	}

	katRows := make([][]any, 0, len(summary.ByKategori))
	for _, k := range summary.ByKategori {
		katRows = append(katRows, []any{
			k.Nomor,
			k.Label,
			k.YaCount,
			k.TidakCount,
			k.NACount,
			k.DiperiksaCount,
			k.TemuanPct,
		})
	}
	rekapKategoriSheet := xlsxkit.SheetSpec{
		Name:         "Rekap 8 Butir",
		FreezeHeader: true,
		Columns: []xlsxkit.ColumnSpec{
			{Header: "No", Width: 6},
			{Header: "Kategori Pemeriksaan", Width: 46},
			{Header: "YA", Width: 10},
			{Header: "TIDAK (Temuan)", Width: 16},
			{Header: "N/A", Width: 10},
			{Header: "Diperiksa", Width: 12},
			{Header: "Persentase Temuan (%)", Width: 22},
		},
		Rows: katRows,
	}

	koderRows := make([][]any, 0, len(summary.ByKoder))
	for _, kd := range summary.ByKoder {
		koderRows = append(koderRows, []any{
			kd.KodeKoder,
			kd.BerkasDiaudit,
			kd.ZeroFindingCount,
			kd.TotalTemuan,
			kd.AvgTemuan,
		})
	}
	rekapKoderSheet := xlsxkit.SheetSpec{
		Name:         "Rekap Koder",
		FreezeHeader: true,
		Columns: []xlsxkit.ColumnSpec{
			{Header: "Kode Koder", Width: 18},
			{Header: "Berkas Diaudit", Width: 16},
			{Header: "Nol Temuan", Width: 14},
			{Header: "Total Temuan", Width: 14},
			{Header: "Rata-rata Temuan/Berkas", Width: 24},
		},
		Rows: koderRows,
	}

	payload, err := xlsxkit.BuildWorkbook(detailSheet, rekapKategoriSheet, rekapKoderSheet)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal menyusun file Excel self-audit.", nil)
		return
	}

	filename := fmt.Sprintf("self-audit-8-butir-%s.xlsx", time.Now().UTC().Format("20060102"))
	w.Header().Set("Content-Type", xlsxContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)

	middleware.RecordAudit(ctx, h.repo, r, "EXPORT_XLSX", "coding_self_audits", filename, nil, map[string]any{
		"rows":      len(items),
		"smf_scope": filter.SMFCode,
	}, "Export self-audit 8 butir (.xlsx)")
}

// ImportXLSX handles POST /api/v1/coding-self-audits/import.xlsx and /api/v1/self-audits/import.xlsx.
func (h *SelfAuditHandler) ImportXLSX(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, xlsxkit.DefaultMaxUploadBytes+1024*1024)
	if err := r.ParseMultipartForm(xlsxkit.DefaultMaxUploadBytes); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_UPLOAD", "Gagal membaca unggahan multipart atau ukuran file melebihi batas 5 MB.", nil)
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	file, header, err := r.FormFile("file")
	if err != nil {
		file, header, err = r.FormFile("upload")
		if err != nil {
			writeError(w, http.StatusBadRequest, "MISSING_FILE", "File Excel (.xlsx) wajib diunggah pada field 'file'.", nil)
			return
		}
	}
	defer func() { _ = file.Close() }()

	if header != nil && header.Size > xlsxkit.DefaultMaxUploadBytes {
		writeError(w, http.StatusBadRequest, "FILE_TOO_LARGE", xlsxkit.ErrFileTooLarge.Error(), nil)
		return
	}

	rawBytes, err := io.ReadAll(io.LimitReader(file, xlsxkit.DefaultMaxUploadBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "READ_ERROR", "Gagal membaca isi file Excel.", nil)
		return
	}
	if int64(len(rawBytes)) > xlsxkit.DefaultMaxUploadBytes {
		writeError(w, http.StatusBadRequest, "FILE_TOO_LARGE", xlsxkit.ErrFileTooLarge.Error(), nil)
		return
	}

	// Prefer sheet "Self-Audit" from official template; fall back to first sheet.
	table, err := xlsxkit.ParseReader(bytes.NewReader(rawBytes), int64(len(rawBytes)), xlsxkit.ParseOptions{
		SheetName: "Self-Audit",
		MaxBytes:  xlsxkit.DefaultMaxUploadBytes,
		MaxRows:   xlsxkit.DefaultMaxRows,
	})
	if errors.Is(err, xlsxkit.ErrSheetNotFound) {
		table, err = xlsxkit.ParseReader(bytes.NewReader(rawBytes), int64(len(rawBytes)), xlsxkit.ParseOptions{
			SheetName: "",
			MaxBytes:  xlsxkit.DefaultMaxUploadBytes,
			MaxRows:   xlsxkit.DefaultMaxRows,
		})
	}
	if err != nil {
		code := "INVALID_XLSX"
		if errors.Is(err, xlsxkit.ErrFileTooLarge) {
			code = "FILE_TOO_LARGE"
		} else if errors.Is(err, xlsxkit.ErrTooManyRows) {
			code = "TOO_MANY_ROWS"
		}
		writeError(w, http.StatusBadRequest, code, err.Error(), nil)
		return
	}

	ctx := r.Context()
	smfScope := middleware.SMFScopeFromContext(ctx)
	actorID := actorIDFromReq(r)
	defaultKoder := defaultKodeKoderFromReq(r, h.repo)
	todayStr := time.Now().UTC().Format("2006-01-02")

	result := xlsxImportResult{
		PIIColumnsStripped: table.StrippedPIIColumns,
		RowErrors:          make([]xlsxRowError, 0),
	}
	if result.PIIColumnsStripped == nil {
		result.PIIColumnsStripped = make([]string, 0)
	}

	for _, row := range table.Rows {
		noSEP := firstNonEmptyCell(row.Values, "no sep", "nomor sep", "sep")
		if noSEP == "" {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{
				Row:     row.ExcelRow,
				Message: "Kolom No. SEP wajib diisi.",
			})
			continue
		}

		claim, lookupErr := h.repo.LookupClaimBySEP(ctx, noSEP)
		if lookupErr != nil {
			result.Skipped++
			if errors.Is(lookupErr, repository.ErrNotFound) {
				result.RowErrors = append(result.RowErrors, xlsxRowError{
					Row:     row.ExcelRow,
					Message: "No. SEP tidak ditemukan pada data klaim.",
				})
			} else {
				result.RowErrors = append(result.RowErrors, xlsxRowError{
					Row:     row.ExcelRow,
					Message: "Gagal memverifikasi No. SEP pada database.",
				})
			}
			continue
		}

		if smfScope != "" && claim.SMFCode != smfScope {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{
				Row:     row.ExcelRow,
				Message: "No. SEP berada di luar cakupan SMF akun Anda.",
			})
			continue
		}

		rawTglAudit := firstNonEmptyCell(row.Values, "tgl audit", "tanggal audit", "tanggal")
		tglAuditStr := todayStr
		if rawTglAudit != "" {
			parsedDate, dateErr := xlsxkit.ParseDateFlexible(rawTglAudit)
			if dateErr != nil {
				result.Skipped++
				result.RowErrors = append(result.RowErrors, xlsxRowError{
					Row:     row.ExcelRow,
					Message: "Tgl Audit tidak valid (gunakan YYYY-MM-DD atau DD/MM/YYYY).",
				})
				continue
			}
			tglAuditStr = parsedDate.Format("2006-01-02")
		}

		kodeKoder := firstNonEmptyCell(row.Values, "kode koder", "koder", "auditor koder")
		if kodeKoder == "" {
			kodeKoder = defaultKoder
		}
		if kodeKoder == "" {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{
				Row:     row.ExcelRow,
				Message: "Kode Koder wajib diisi.",
			})
			continue
		}

		cekDU, e1 := validateSelfAuditCheck("1. DU Konsisten", firstNonEmptyCell(row.Values, "1 du konsisten", "du konsisten", "cek du konsisten"))
		cekDSBerbukti, e2 := validateSelfAuditCheck("2. DS Berbukti", firstNonEmptyCell(row.Values, "2 ds berbukti", "ds berbukti", "cek ds berbukti"))
		cekDSTerlewat, e3 := validateSelfAuditCheck("3. Tidak Ada DS Terlewat", firstNonEmptyCell(row.Values, "3 tidak ada ds terlewat", "tidak ada ds terlewat", "cek ds tidak terlewat"))
		cekSpesifik, e4 := validateSelfAuditCheck("4. Spesifik / Query DPJP", firstNonEmptyCell(row.Values, "4 spesifik query dpjp", "spesifik atau query", "cek spesifik query"))
		cekKamus, e5 := validateSelfAuditCheck("5. Kamus IM Benar", firstNonEmptyCell(row.Values, "5 kamus im benar", "kamus im benar", "cek kamus im benar"))
		cekProsedur, e6 := validateSelfAuditCheck("6. Prosedur Sesuai Laporan", firstNonEmptyCell(row.Values, "6 prosedur sesuai laporan", "prosedur sesuai laporan", "cek prosedur sesuai"))
		cekBerkas, e7 := validateSelfAuditCheck("7. Berkas Lengkap", firstNonEmptyCell(row.Values, "7 berkas lengkap", "berkas lengkap", "cek berkas lengkap"))
		cekGrouper, e8 := validateSelfAuditCheck("8. Hasil Grouper Wajar", firstNonEmptyCell(row.Values, "8 hasil grouper wajar", "hasil grouper wajar", "cek grouper wajar"))

		var checkErr error
		for _, e := range []error{e1, e2, e3, e4, e5, e6, e7, e8} {
			if e != nil {
				checkErr = e
				break
			}
		}
		if checkErr != nil {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{
				Row:     row.ExcelRow,
				Message: checkErr.Error(),
			})
			continue
		}

		temuan := metrics.CountSelfAuditFindings(
			cekDU, cekDSBerbukti, cekDSTerlewat, cekSpesifik,
			cekKamus, cekProsedur, cekBerkas, cekGrouper,
		)

		rawStatus := firstNonEmptyCell(row.Values, "status pre submit", "status")
		statusPre := ""
		if rawStatus == "" {
			if temuan > 0 {
				statusPre = "PERLU_REVISI"
			} else {
				statusPre = "SIAP_KIRIM"
			}
		} else {
			normStatus := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(rawStatus), " ", "_"))
			var stErr error
			statusPre, stErr = validateSelfAuditStatus(normStatus)
			if stErr != nil {
				result.Skipped++
				result.RowErrors = append(result.RowErrors, xlsxRowError{
					Row:     row.ExcelRow,
					Message: stErr.Error(),
				})
				continue
			}
		}

		catatan := firstNonEmptyCell(row.Values, "catatan pembelajaran", "catatan temuan", "catatan")

		rec := repository.CodingSelfAuditRecord{
			NoSEP:               noSEP,
			TglAudit:            tglAuditStr,
			SMFCode:             claim.SMFCode,
			KodeKoder:           kodeKoder,
			CekDUKonsisten:      cekDU,
			CekDSBerbukti:       cekDSBerbukti,
			CekDSTidakTerlewat:  cekDSTerlewat,
			CekSpesifikQuery:    cekSpesifik,
			CekKamusIMBenar:     cekKamus,
			CekProsedurSesuai:   cekProsedur,
			CekBerkasLengkap:    cekBerkas,
			CekGrouperWajar:     cekGrouper,
			JumlahTemuan:        temuan,
			CatatanPembelajaran: catatan,
			StatusPreSubmit:     statusPre,
			AuditedBy:           actorID,
		}

		if _, upsertErr := h.repo.UpsertCodingSelfAudit(ctx, rec); upsertErr != nil {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{
				Row:     row.ExcelRow,
				Message: "Gagal menyimpan baris self-audit ke database.",
			})
			continue
		}
		result.Imported++
	}

	// Zero-PII audit log: never record stripped PII column values, only header counts/names.
	middleware.RecordAudit(ctx, h.repo, r, "IMPORT_XLSX", "coding_self_audits", "bulk-import", nil, map[string]any{
		"imported":             result.Imported,
		"skipped":              result.Skipped,
		"pii_columns_stripped": len(result.PIIColumnsStripped),
		"smf_scope":            smfScope,
	}, "Import massal self-audit 8 butir (.xlsx)")

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, result, enableIDRG, smfScope)
}

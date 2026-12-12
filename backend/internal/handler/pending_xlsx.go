package handler

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/calendar"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/xlsxkit"
)

const xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

var (
	pendingKategoriOptions = []string{"ADMINISTRASI", "KODING", "MEDIS"}
	pendingJenisOptions    = []string{"KEKURANGAN_DOKUMEN", "DIAGNOSIS", "PROSEDUR", "ADMINISTRASI", "BEDA_TAFSIR"}
	pendingSumberOptions   = []string{"INTERNAL", "EKSTERNAL"}
	pendingTitikOptions    = []string{
		"CEK_KELENGKAPAN_BERKAS",
		"PEMILIHAN_DIAGNOSIS",
		"QUERY_DPJP",
		"KESEPAKATAN_TIM",
		"INPUT_SISTEM",
		"LAINNYA",
	}
	pendingHasilOptions = []string{"TERBUKA", "LAYAK_PENUH", "LAYAK_SEBAGIAN", "DISPUTE", "TIDAK_LAYAK"}
)

type xlsxRowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

type xlsxImportResult struct {
	Imported           int            `json:"imported"`
	Skipped            int            `json:"skipped"`
	PIIColumnsStripped []string       `json:"pii_columns_stripped"`
	RowErrors          []xlsxRowError `json:"row_errors"`
}

// DownloadPendingTemplateXLSX handles GET /api/v1/pendings/template.xlsx (Bonus 2 Zero-PII template).
func (h *OperationalHandler) DownloadPendingTemplateXLSX(w http.ResponseWriter, r *http.Request) {
	petunjukSheet := xlsxkit.SheetSpec{
		Name:         "Petunjuk",
		FreezeHeader: true,
		Columns: []xlsxkit.ColumnSpec{
			{Header: "Bagian", Width: 26},
			{Header: "Panduan Operasional (Zero-PII)", Width: 88},
		},
		Rows: [][]any{
			{"Kebijakan Zero-PII", "Gunakan No. SEP sebagai satu-satunya kunci klaim. DILARANG mencantumkan No. RM, Nama Pasien, NIK, Tgl Lahir, Alamat, atau No. HP. Kolom PII akan otomatis dibuang saat impor."},
			{"Sheet Data", "Isi data pada sheet 'Tracker' mulai baris ke-2. Jangan mengubah nama kolom header pada baris ke-1."},
			{"Format Tanggal", "Gunakan format YYYY-MM-DD (contoh: 2026-03-15) atau DD/MM/YYYY."},
			{"Kolom Wajib", "No. SEP (harus terdaftar di data klaim), Tgl Umpan Balik, Kategori (ADMINISTRASI/KODING/MEDIS), Penyebab, Unit Asal, dan PIC."},
			{"Kolom Pencegahan (Bonus 2)", "Isi Jenis Pending, Sumber Penyebab (INTERNAL/EKSTERNAL), Titik Pencegahan, dan Pelajaran untuk Tim untuk analisis pencegahan hulu."},
			{"Batas Impor", "Maksimal ukuran file 5 MB dan maksimal 1.000 baris data per unggahan. Baris dengan No. SEP + Tgl Umpan Balik yang sama akan diperbarui (upsert)."},
		},
	}

	trackerSheet := xlsxkit.SheetSpec{
		Name:           "Tracker",
		FreezeHeader:   true,
		ValidationRows: xlsxkit.DefaultMaxRows + 1,
		Columns: []xlsxkit.ColumnSpec{
			{Header: "No. SEP", Width: 24},
			{Header: "Tgl Umpan Balik", Width: 16},
			{Header: "Kategori", Width: 16, Dropdown: pendingKategoriOptions},
			{Header: "Jenis Pending", Width: 22, Dropdown: pendingJenisOptions},
			{Header: "Penyebab", Width: 30},
			{Header: "Sumber Penyebab", Width: 18, Dropdown: pendingSumberOptions},
			{Header: "Unit Asal", Width: 18},
			{Header: "Nilai Klaim", Width: 16},
			{Header: "PIC", Width: 22},
			{Header: "Titik Pencegahan", Width: 26, Dropdown: pendingTitikOptions},
			{Header: "Tgl Selesai", Width: 16},
			{Header: "Hasil", Width: 18, Dropdown: pendingHasilOptions},
			{Header: "Pelajaran untuk Tim", Width: 38},
			{Header: "Catatan", Width: 32},
		},
	}

	rekapSheet := xlsxkit.SheetSpec{
		Name:         "Rekap",
		FreezeHeader: true,
		Columns: []xlsxkit.ColumnSpec{
			{Header: "Dimensi", Width: 22},
			{Header: "Kode Referensi", Width: 28},
			{Header: "Keterangan", Width: 48},
		},
		Rows: [][]any{
			{"Jenis Pending", "KEKURANGAN_DOKUMEN", "Kekurangan Dokumen / Berkas"},
			{"Jenis Pending", "DIAGNOSIS", "Ketidaksesuaian Diagnosis (DU/DS)"},
			{"Jenis Pending", "PROSEDUR", "Ketidaksesuaian Prosedur / Tindakan"},
			{"Jenis Pending", "ADMINISTRASI", "Administrasi / SEP / Eligibilitas"},
			{"Jenis Pending", "BEDA_TAFSIR", "Beda Tafsir Klinis / Aturan Koding"},
			{"Sumber Penyebab", "INTERNAL", "Internal Rumah Sakit"},
			{"Sumber Penyebab", "EKSTERNAL", "Eksternal (BPJS / Regulasi / Pasien)"},
			{"Titik Pencegahan", "CEK_KELENGKAPAN_BERKAS", "Cek Kelengkapan Berkas Pre-Koding"},
			{"Titik Pencegahan", "PEMILIHAN_DIAGNOSIS", "Pemilihan Diagnosis Utama & Sekunder"},
			{"Titik Pencegahan", "QUERY_DPJP", "Klarifikasi / Query DPJP Netral"},
			{"Titik Pencegahan", "KESEPAKATAN_TIM", "Kesepakatan Tim Casemix & Komite Medik"},
			{"Titik Pencegahan", "INPUT_SISTEM", "Ketelitian Input Sistem / E-Klaim"},
			{"Titik Pencegahan", "LAINNYA", "Titik Pencegahan Lainnya"},
		},
	}

	payload, err := xlsxkit.BuildWorkbook(petunjukSheet, trackerSheet, rekapSheet)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "TEMPLATE_ERROR", "Gagal membuat template Excel tracker pending.", nil)
		return
	}

	w.Header().Set("Content-Type", xlsxContentType)
	w.Header().Set("Content-Disposition", `attachment; filename="template-tracker-pending-idrg.xlsx"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

// ExportPendingsXLSX handles GET /api/v1/pendings/export.xlsx (Bonus 2 Zero-PII export with OWASP formula neutralization).
func (h *OperationalHandler) ExportPendingsXLSX(w http.ResponseWriter, r *http.Request) {
	filter, err := parseOperationalFilter(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FILTER", err.Error(), nil)
		return
	}

	ctx := r.Context()
	items, err := h.repo.ListClaimPendings(ctx, filter, time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal mengekspor data tracker pending.", nil)
		return
	}

	trackerRows := make([][]any, 0, len(items))
	titikCounts := make(map[string]int64)
	sumberCounts := make(map[string]int64)
	jenisCounts := make(map[string]int64)
	var openCount, overdueCount int64

	for _, rec := range items {
		if rec.TglSelesai == nil {
			openCount++
		}
		if rec.IsOverdue {
			overdueCount++
		}
		if rec.TitikPencegahan != nil && *rec.TitikPencegahan != "" {
			titikCounts[*rec.TitikPencegahan]++
		}
		if rec.SumberPenyebab != nil && *rec.SumberPenyebab != "" {
			sumberCounts[*rec.SumberPenyebab]++
		}
		if rec.JenisPending != nil && *rec.JenisPending != "" {
			jenisCounts[*rec.JenisPending]++
		}

		var nilaiCell any = ""
		if rec.NilaiKlaim != nil {
			nilaiCell = *rec.NilaiKlaim
		}
		var lamaCell any = ""
		if rec.LamaPenyelesaianHari != nil {
			lamaCell = *rec.LamaPenyelesaianHari
		}
		statusTenggat := "DALAM_TENGGAT"
		if rec.TglSelesai != nil {
			statusTenggat = "SELESAI"
		} else if rec.IsOverdue {
			statusTenggat = "LEWAT_TENGGAT"
		}

		trackerRows = append(trackerRows, []any{
			rec.NoSEP,
			rec.SMFCode,
			rec.TglUmpanBalik,
			rec.Kategori,
			derefStr(rec.JenisPending),
			rec.Penyebab,
			derefStr(rec.SumberPenyebab),
			rec.UnitAsal,
			nilaiCell,
			rec.PICName,
			derefStr(rec.TitikPencegahan),
			rec.TenggatInternal,
			derefStr(rec.TglSelesai),
			lamaCell,
			rec.Hasil,
			statusTenggat,
			rec.PelajaranUntukTim,
			rec.Catatan,
		})
	}

	trackerSheet := xlsxkit.SheetSpec{
		Name:         "Tracker",
		FreezeHeader: true,
		Columns: []xlsxkit.ColumnSpec{
			{Header: "No. SEP", Width: 24},
			{Header: "SMF", Width: 18},
			{Header: "Tgl Umpan Balik", Width: 16},
			{Header: "Kategori", Width: 16},
			{Header: "Jenis Pending", Width: 22},
			{Header: "Penyebab", Width: 30},
			{Header: "Sumber Penyebab", Width: 18},
			{Header: "Unit Asal", Width: 18},
			{Header: "Nilai Klaim", Width: 16},
			{Header: "PIC", Width: 22},
			{Header: "Titik Pencegahan", Width: 26},
			{Header: "Tenggat Internal", Width: 16},
			{Header: "Tgl Selesai", Width: 16},
			{Header: "Lama Selesai (Hari)", Width: 18},
			{Header: "Hasil", Width: 18},
			{Header: "Status Tenggat", Width: 16},
			{Header: "Pelajaran untuk Tim", Width: 38},
			{Header: "Catatan", Width: 32},
		},
		Rows: trackerRows,
	}

	rekapRows := [][]any{
		{"Ringkasan", "Total Pending", len(items)},
		{"Ringkasan", "Pending Terbuka", openCount},
		{"Ringkasan", "Pending Lewat Tenggat", overdueCount},
	}
	appendCountMap := func(dim string, m map[string]int64) {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			rekapRows = append(rekapRows, []any{dim, k, m[k]})
		}
	}
	appendCountMap("Titik Pencegahan", titikCounts)
	appendCountMap("Sumber Penyebab", sumberCounts)
	appendCountMap("Jenis Pending", jenisCounts)

	rekapSheet := xlsxkit.SheetSpec{
		Name:         "Rekap",
		FreezeHeader: true,
		Columns: []xlsxkit.ColumnSpec{
			{Header: "Dimensi", Width: 22},
			{Header: "Kategori / Kode", Width: 30},
			{Header: "Jumlah Kasus", Width: 16},
		},
		Rows: rekapRows,
	}

	payload, err := xlsxkit.BuildWorkbook(trackerSheet, rekapSheet)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "EXPORT_ERROR", "Gagal menyusun file Excel tracker pending.", nil)
		return
	}

	filename := fmt.Sprintf("tracker-pending-%s.xlsx", time.Now().UTC().Format("20060102"))
	w.Header().Set("Content-Type", xlsxContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)

	middleware.RecordAudit(ctx, h.repo, r, "EXPORT_XLSX", "claim_pendings", filename, nil, map[string]any{
		"rows":      len(items),
		"smf_scope": filter.SMFCode,
		"status":    filter.Status,
	}, "Export tracker pending (.xlsx)")
}

// ImportPendingsXLSX handles POST /api/v1/pendings/import.xlsx (max 5 MB, 1,000 rows, Zero-PII auto-strip).
func (h *OperationalHandler) ImportPendingsXLSX(w http.ResponseWriter, r *http.Request) {
	// Cap total multipart body slightly above the 5 MB file limit to allow multipart framing overhead.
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

	// Prefer sheet "Tracker" (Bonus 2 template); fall back to first sheet if absent.
	table, err := xlsxkit.ParseReader(bytes.NewReader(rawBytes), int64(len(rawBytes)), xlsxkit.ParseOptions{
		SheetName: "Tracker",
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
	targets := loadTargets(ctx, h.repo)
	holidays, err := h.repo.ListPublicHolidays(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "HOLIDAY_CALENDAR_ERROR", "Gagal memuat kalender kerja untuk menghitung tenggat pending.", nil)
		return
	}
	cal := calendar.NewBusinessCalendar(holidays, nil)
	actorID := actorIDFromReq(r)
	now := time.Now().UTC()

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

		rawTglUmpan := firstNonEmptyCell(row.Values, "tgl umpan balik", "tanggal umpan balik", "tgl pending", "tanggal pending", "tanggal")
		tglUmpanBalik, dateErr := xlsxkit.ParseDateFlexible(rawTglUmpan)
		if dateErr != nil {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{
				Row:     row.ExcelRow,
				Message: "Tgl Umpan Balik tidak valid (gunakan YYYY-MM-DD atau DD/MM/YYYY).",
			})
			continue
		}
		tglUmpanStr := tglUmpanBalik.Format("2006-01-02")

		kategori := strings.ToUpper(firstNonEmptyCell(row.Values, "kategori", "kategori pending"))
		if kategori != "ADMINISTRASI" && kategori != "KODING" && kategori != "MEDIS" {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{
				Row:     row.ExcelRow,
				Message: "Kategori harus ADMINISTRASI, KODING, atau MEDIS.",
			})
			continue
		}

		penyebab := firstNonEmptyCell(row.Values, "penyebab", "penyebab pending", "akar masalah")
		unitAsal := firstNonEmptyCell(row.Values, "unit asal", "unit", "asal unit")
		picName := firstNonEmptyCell(row.Values, "pic", "pic name", "nama pic", "penanggung jawab")
		if penyebab == "" || unitAsal == "" || picName == "" {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{
				Row:     row.ExcelRow,
				Message: "Kolom Penyebab, Unit Asal, dan PIC wajib diisi.",
			})
			continue
		}

		jenisPending, jErr := parseOptionalJenisPending(firstNonEmptyCell(row.Values, "jenis pending", "jenis"))
		if jErr != nil {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{Row: row.ExcelRow, Message: jErr.Error()})
			continue
		}
		sumberPenyebab, sErr := parseOptionalSumberPenyebab(firstNonEmptyCell(row.Values, "sumber penyebab", "penyebab internal eksternal", "sumber"))
		if sErr != nil {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{Row: row.ExcelRow, Message: sErr.Error()})
			continue
		}
		titikPencegahan, tErr := parseOptionalTitikPencegahan(firstNonEmptyCell(row.Values, "titik pencegahan", "pencegahan"))
		if tErr != nil {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{Row: row.ExcelRow, Message: tErr.Error()})
			continue
		}

		var nilaiKlaim *int64
		if rawNilai := firstNonEmptyCell(row.Values, "nilai klaim", "nominal", "nilai"); rawNilai != "" {
			parsedNilai, nErr := parseOptionalRupiah(rawNilai)
			if nErr != nil {
				result.Skipped++
				result.RowErrors = append(result.RowErrors, xlsxRowError{Row: row.ExcelRow, Message: nErr.Error()})
				continue
			}
			nilaiKlaim = &parsedNilai
		} else {
			nilaiKlaim = claim.NilaiDiajukan
		}

		var tglSelesai *string
		if rawSelesai := firstNonEmptyCell(row.Values, "tgl selesai", "tanggal selesai"); rawSelesai != "" {
			ts, tsErr := xlsxkit.ParseDateFlexible(rawSelesai)
			if tsErr != nil {
				result.Skipped++
				result.RowErrors = append(result.RowErrors, xlsxRowError{
					Row:     row.ExcelRow,
					Message: "Tgl Selesai tidak valid (gunakan YYYY-MM-DD atau DD/MM/YYYY).",
				})
				continue
			}
			s := ts.Format("2006-01-02")
			tglSelesai = &s
		}

		hasil := strings.ToUpper(firstNonEmptyCell(row.Values, "hasil", "status hasil", "status"))
		if hasil == "" {
			hasil = "TERBUKA"
		}
		switch hasil {
		case "TERBUKA":
			tglSelesai = nil
		case "LAYAK_PENUH", "LAYAK_SEBAGIAN", "DISPUTE", "TIDAK_LAYAK":
		default:
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{
				Row:     row.ExcelRow,
				Message: "Hasil pending tidak valid (TERBUKA, LAYAK_PENUH, LAYAK_SEBAGIAN, DISPUTE, TIDAK_LAYAK).",
			})
			continue
		}

		pelajaran := firstNonEmptyCell(row.Values, "pelajaran untuk tim", "pelajaran tim", "pelajaran")
		catatan := firstNonEmptyCell(row.Values, "catatan", "keterangan")

		// Check for existing pending on the same (no_sep, tgl_umpan_balik) for idempotent upsert.
		existingList, listErr := h.repo.ListClaimPendings(ctx, repository.OperationalFilter{NoSEP: noSEP}, now)
		if listErr != nil {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{
				Row:     row.ExcelRow,
				Message: "Gagal memeriksa data pending eksisting.",
			})
			continue
		}
		var match *repository.ClaimPendingRecord
		for i := range existingList {
			if existingList[i].TglUmpanBalik == tglUmpanStr {
				match = &existingList[i]
				break
			}
		}

		if match != nil {
			match.Penyebab = penyebab
			match.UnitAsal = unitAsal
			match.PICName = picName
			match.TglSelesai = tglSelesai
			match.Hasil = hasil
			match.Catatan = catatan
			if jenisPending != nil {
				match.JenisPending = jenisPending
			}
			if sumberPenyebab != nil {
				match.SumberPenyebab = sumberPenyebab
			}
			if titikPencegahan != nil {
				match.TitikPencegahan = titikPencegahan
			}
			if pelajaran != "" {
				match.PelajaranUntukTim = pelajaran
			}
			if _, upErr := h.repo.UpdateClaimPending(ctx, *match); upErr != nil {
				result.Skipped++
				result.RowErrors = append(result.RowErrors, xlsxRowError{
					Row:     row.ExcelRow,
					Message: "Gagal memperbarui baris pending eksisting.",
				})
				continue
			}
			result.Imported++
			continue
		}

		bdays := targets.SLAPendingAdminKodingDay
		var tenggatTelaah *string
		if kategori == "MEDIS" {
			bdays = targets.SLAPendingMedisDay
			telaahStr := cal.AddBusinessDays(tglUmpanBalik, targets.SLADPJPTealahPendingDay).Format("2006-01-02")
			tenggatTelaah = &telaahStr
		}
		tenggatInternal := cal.AddBusinessDays(tglUmpanBalik, bdays).Format("2006-01-02")

		rec := repository.ClaimPendingRecord{
			NoSEP:             noSEP,
			SMFCode:           claim.SMFCode,
			TglUmpanBalik:     tglUmpanStr,
			Kategori:          kategori,
			Penyebab:          penyebab,
			UnitAsal:          unitAsal,
			NilaiKlaim:        nilaiKlaim,
			PICName:           picName,
			TenggatInternal:   tenggatInternal,
			TenggatTelaahDPJP: tenggatTelaah,
			TglSelesai:        tglSelesai,
			Hasil:             hasil,
			Catatan:           catatan,
			JenisPending:      jenisPending,
			SumberPenyebab:    sumberPenyebab,
			TitikPencegahan:   titikPencegahan,
			PelajaranUntukTim: pelajaran,
			CreatedBy:         actorID,
		}
		if _, crErr := h.repo.CreateClaimPending(ctx, rec); crErr != nil {
			result.Skipped++
			result.RowErrors = append(result.RowErrors, xlsxRowError{
				Row:     row.ExcelRow,
				Message: "Gagal menyimpan baris pending ke database.",
			})
			continue
		}
		result.Imported++
	}

	middleware.RecordAudit(ctx, h.repo, r, "IMPORT_XLSX", "claim_pendings", table.SheetName, nil, map[string]any{
		"imported":             result.Imported,
		"skipped":              result.Skipped,
		"pii_columns_stripped": result.PIIColumnsStripped,
	}, "Import tracker pending (.xlsx)")

	enableIDRG := effectiveEnableIDRG(ctx, h.repo, h.enableIDRG)
	writeJSON(w, http.StatusOK, result, enableIDRG, smfScope)
}

func firstNonEmptyCell(vals map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(vals[k]); v != "" {
			return v
		}
	}
	return ""
}

func parseOptionalRupiah(raw string) (int64, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(cleaned, "Rp")
	cleaned = strings.TrimPrefix(cleaned, "RP")
	cleaned = strings.TrimPrefix(cleaned, "rp")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	cleaned = strings.ReplaceAll(cleaned, ".", "")
	cleaned = strings.ReplaceAll(cleaned, ",", "")
	if cleaned == "" {
		return 0, errors.New("Nilai Klaim tidak valid")
	}
	v, err := strconv.ParseInt(cleaned, 10, 64)
	if err != nil || v < 0 {
		return 0, errors.New("Nilai Klaim harus berupa angka non-negatif")
	}
	return v, nil
}

func parseOptionalJenisPending(raw string) (*string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	norm := strings.ToUpper(strings.ReplaceAll(s, " ", "_"))
	switch norm {
	case "KEKURANGAN_DOKUMEN", "DIAGNOSIS", "PROSEDUR", "ADMINISTRASI", "BEDA_TAFSIR":
		return &norm, nil
	}
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "dokumen") || strings.Contains(lower, "berkas"):
		v := "KEKURANGAN_DOKUMEN"
		return &v, nil
	case strings.Contains(lower, "diagnosis"):
		v := "DIAGNOSIS"
		return &v, nil
	case strings.Contains(lower, "prosedur") || strings.Contains(lower, "tindakan"):
		v := "PROSEDUR"
		return &v, nil
	case strings.Contains(lower, "admin") || strings.Contains(lower, "sep"):
		v := "ADMINISTRASI"
		return &v, nil
	case strings.Contains(lower, "tafsir"):
		v := "BEDA_TAFSIR"
		return &v, nil
	}
	return normalizeJenisPending(&s)
}

func parseOptionalSumberPenyebab(raw string) (*string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "internal") {
		v := "INTERNAL"
		return &v, nil
	}
	if strings.HasPrefix(lower, "eksternal") || strings.HasPrefix(lower, "external") {
		v := "EKSTERNAL"
		return &v, nil
	}
	return normalizeSumberPenyebab(&s)
}

func parseOptionalTitikPencegahan(raw string) (*string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	norm := strings.ToUpper(strings.ReplaceAll(s, " ", "_"))
	switch norm {
	case "CEK_KELENGKAPAN_BERKAS", "PEMILIHAN_DIAGNOSIS", "QUERY_DPJP", "KESEPAKATAN_TIM", "INPUT_SISTEM", "LAINNYA":
		return &norm, nil
	}
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "kelengkapan") || strings.Contains(lower, "berkas"):
		v := "CEK_KELENGKAPAN_BERKAS"
		return &v, nil
	case strings.Contains(lower, "diagnosis"):
		v := "PEMILIHAN_DIAGNOSIS"
		return &v, nil
	case strings.Contains(lower, "query") || strings.Contains(lower, "dpjp"):
		v := "QUERY_DPJP"
		return &v, nil
	case strings.Contains(lower, "kesepakatan") || strings.Contains(lower, "tim"):
		v := "KESEPAKATAN_TIM"
		return &v, nil
	case strings.Contains(lower, "input") || strings.Contains(lower, "sistem"):
		v := "INPUT_SISTEM"
		return &v, nil
	case strings.Contains(lower, "lain"):
		v := "LAINNYA"
		return &v, nil
	}
	return normalizeTitikPencegahan(&s)
}

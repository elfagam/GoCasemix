package repository

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/middleware"
)

func strPtrCopy(s *string) *string {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}

func timePtrCopy(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}

func int64PtrCopy(v *int64) *int64 {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func parseDateStrPtr(s *string) *time.Time {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(*s))
	if err != nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func recomputeReconciliationTotals(rec *ReconciliationRecord) {
	var diajukan, disetujui, dibayar int64
	for _, it := range rec.Items {
		diajukan += it.NilaiDiajukan
		disetujui += it.NilaiDisetujuiBA
		dibayar += it.NilaiDibayar
	}
	rec.TotalDiajukan = diajukan
	rec.TotalDisetujuiBA = disetujui
	rec.TotalDibayar = dibayar
	setReconciliationBalance(rec)
}

func cloneReconciliation(src ReconciliationRecord) ReconciliationRecord {
	cp := src
	cp.TglKirim = strPtrCopy(src.TglKirim)
	cp.TglBA = strPtrCopy(src.TglBA)
	cp.TglBayar = strPtrCopy(src.TglBayar)
	cp.TglJatuhTempo = strPtrCopy(src.TglJatuhTempo)
	cp.VerifiedKeuBy = int64PtrCopy(src.VerifiedKeuBy)
	cp.VerifiedKeuAt = timePtrCopy(src.VerifiedKeuAt)
	cp.ApprovedCmxBy = int64PtrCopy(src.ApprovedCmxBy)
	cp.ApprovedCmxAt = timePtrCopy(src.ApprovedCmxAt)
	cp.CreatedBy = int64PtrCopy(src.CreatedBy)
	cp.Items = make([]ReconciliationItemRecord, len(src.Items))
	copy(cp.Items, src.Items)
	return cp
}

func (r *MemoryRepository) seedWave3Defaults(now time.Time) {
	y := now.Year()

	// Seed 2 realistic reconciliations:
	// 1. Month 1: APPROVED_CMX (Lunas)
	// 2. Month 2: DRAFT (partial payment, overdue receivable)
	m1Kirim := time.Date(y, 2, 3, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	m1BA := time.Date(y, 2, 10, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	m1Due := time.Date(y, 2, 25, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	m1Bayar := time.Date(y, 2, 22, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	keuID := int64(7)
	kpID := int64(3)
	m1VerAt := now.AddDate(0, 0, -25)
	m1AppAt := now.AddDate(0, 0, -24)

	rec1ID := r.nextID()
	rec1 := ReconciliationRecord{
		ID:                rec1ID,
		Tahun:             y,
		BulanPelayanan:    1,
		Status:            "APPROVED_CMX",
		TglKirim:          &m1Kirim,
		TglBA:             &m1BA,
		TglJatuhTempo:     &m1Due,
		TglBayar:          &m1Bayar,
		PenjelasanSelisih: "Koreksi 2 berkas pending administrasi telah disepakati pada BA",
		VerifiedKeuBy:     &keuID,
		VerifiedKeuAt:     &m1VerAt,
		ApprovedCmxBy:     &kpID,
		ApprovedCmxAt:     &m1AppAt,
		CreatedBy:         &kpID,
		CreatedAt:         now,
		UpdatedAt:         now,
		Items: []ReconciliationItemRecord{
			{
				ID: r.nextID(), ReconciliationID: rec1ID, JenisRawat: "RI",
				NomorBA: "BA-RSAS-01-RI", JumlahBerkas: 140,
				NilaiDiajukan: 1_200_000_000, NilaiDisetujuiBA: 1_180_000_000, NilaiDibayar: 1_180_000_000,
				CreatedAt: now, UpdatedAt: now,
			},
			{
				ID: r.nextID(), ReconciliationID: rec1ID, JenisRawat: "RJ",
				NomorBA: "BA-RSAS-01-RJ", JumlahBerkas: 620,
				NilaiDiajukan: 320_000_000, NilaiDisetujuiBA: 320_000_000, NilaiDibayar: 320_000_000,
				CreatedAt: now, UpdatedAt: now,
			},
		},
	}
	recomputeReconciliationTotals(&rec1)

	m2Kirim := now.AddDate(0, 0, -35).Format("2006-01-02")
	m2BA := now.AddDate(0, 0, -25).Format("2006-01-02")
	m2Due := now.AddDate(0, 0, -10).Format("2006-01-02")
	m2Bayar := now.AddDate(0, 0, -5).Format("2006-01-02")
	rec2ID := r.nextID()
	rec2 := ReconciliationRecord{
		ID:                rec2ID,
		Tahun:             y,
		BulanPelayanan:    2,
		Status:            "DRAFT",
		TglKirim:          &m2Kirim,
		TglBA:             &m2BA,
		TglJatuhTempo:     &m2Due,
		TglBayar:          &m2Bayar,
		PenjelasanSelisih: "Selisih 5 berkas pending medis sedang dalam proses klarifikasi DPJP",
		CreatedBy:         &kpID,
		CreatedAt:         now,
		UpdatedAt:         now,
		Items: []ReconciliationItemRecord{
			{
				ID: r.nextID(), ReconciliationID: rec2ID, JenisRawat: "RI",
				NomorBA: "BA-RSAS-02-RI", JumlahBerkas: 132,
				NilaiDiajukan: 1_050_000_000, NilaiDisetujuiBA: 1_000_000_000, NilaiDibayar: 600_000_000,
				CreatedAt: now, UpdatedAt: now,
			},
			{
				ID: r.nextID(), ReconciliationID: rec2ID, JenisRawat: "RJ",
				NomorBA: "BA-RSAS-02-RJ", JumlahBerkas: 580,
				NilaiDiajukan: 290_000_000, NilaiDisetujuiBA: 290_000_000, NilaiDibayar: 290_000_000,
				CreatedAt: now, UpdatedAt: now,
			},
		},
	}
	recomputeReconciliationTotals(&rec2)
	r.reconciliations = []ReconciliationRecord{rec1, rec2}

	// Seed audit_findings (D13): 1 overdue TERBUKA (SPI), 1 early-warning PROSES (BPJS), 1 SELESAI (INTERNAL)
	selesaiDate := now.AddDate(0, 0, -3).Format("2006-01-02")
	r.auditFindings = []AuditFindingRecord{
		{
			ID:          r.nextID(),
			KodeTemuan:  "TMN-2027-001",
			Tanggal:     now.AddDate(0, 0, -25).Format("2006-01-02"),
			Sumber:      "SPI",
			Temuan:      "Ketidaksesuaian kode diagnosis sekunder pada 4 berkas rawat inap Penyakit Dalam",
			Kategori:    "KODING",
			NilaiDampak: 18_500_000,
			PIC:         "Koordinator Koder Casemix",
			Tenggat:     now.AddDate(0, 0, -4).Format("2006-01-02"),
			Status:      "TERBUKA",
			CreatedBy:   &kpID,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          r.nextID(),
			KodeTemuan:  "TMN-2027-002",
			Tanggal:     now.AddDate(0, 0, -10).Format("2006-01-02"),
			Sumber:      "BPJS",
			Temuan:      "Indikasi readmisi berulang < 30 hari pada kelompok kasus bedah minor perlu telaah komite medik",
			Kategori:    "SINYAL_FRAUD",
			NilaiDampak: 12_000_000,
			PIC:         "Tim PK-JKN RSAS",
			Tenggat:     now.AddDate(0, 0, 7).Format("2006-01-02"),
			Status:      "PROSES",
			CreatedBy:   &kpID,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID:          r.nextID(),
			KodeTemuan:  "TMN-2027-003",
			Tanggal:     now.AddDate(0, 0, -30).Format("2006-01-02"),
			Sumber:      "INTERNAL",
			Temuan:      "Keterlambatan pengunggahan resume medis TTE di ruang rawat inap kelas 2",
			Kategori:    "DOKUMENTASI",
			NilaiDampak: 6_400_000,
			PIC:         "Kepala Instalasi Rawat Inap",
			Tenggat:     now.AddDate(0, 0, -5).Format("2006-01-02"),
			Status:      "SELESAI",
			TglSelesai:  &selesaiDate,
			CreatedBy:   &kpID,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	}

	// Seed coder_workload (D14)
	r.coderWorkloads = []CoderWorkloadRecord{
		{
			ID: r.nextID(), Tahun: y, Bulan: 1, KodeKoder: "KDR-01", Jenjang: "SENIOR",
			HariKerja: 21, BerkasRI: 135, BerkasRJ: 410, PendingDijawab: 18, JamLembur: 8.5,
			CreatedBy: &kpID, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: r.nextID(), Tahun: y, Bulan: 1, KodeKoder: "KDR-02", Jenjang: "MADYA",
			HariKerja: 20, BerkasRI: 110, BerkasRJ: 360, PendingDijawab: 14, JamLembur: 5.0,
			CreatedBy: &kpID, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: r.nextID(), Tahun: y, Bulan: 1, KodeKoder: "KDR-03", Jenjang: "JUNIOR",
			HariKerja: 22, BerkasRI: 88, BerkasRJ: 330, PendingDijawab: 9, JamLembur: 2.5,
			CreatedBy: &kpID, CreatedAt: now, UpdatedAt: now,
		},
	}
}

// --- Wave 3 Dashboard Queries (D10, D13, D14) ---

func (r *MemoryRepository) QueryD10Periods(_ context.Context, filter DashboardFilter) ([]metrics.D10PeriodInput, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]metrics.D10PeriodInput, 0, len(r.reconciliations))
	for _, rec := range r.reconciliations {
		if filter.Tahun > 0 && rec.Tahun != filter.Tahun {
			continue
		}
		if filter.Bulan != nil && rec.BulanPelayanan != *filter.Bulan {
			continue
		}
		out = append(out, metrics.D10PeriodInput{
			ID:                rec.ID,
			Tahun:             rec.Tahun,
			Bulan:             rec.BulanPelayanan,
			Status:            rec.Status,
			TglKirim:          parseDateStrPtr(rec.TglKirim),
			TglBA:             parseDateStrPtr(rec.TglBA),
			TglJatuhTempo:     parseDateStrPtr(rec.TglJatuhTempo),
			TglBayar:          parseDateStrPtr(rec.TglBayar),
			TotalDiajukan:     rec.TotalDiajukan,
			TotalDisetujuiBA:  rec.TotalDisetujuiBA,
			TotalDibayar:      rec.TotalDibayar,
			PenjelasanSelisih: rec.PenjelasanSelisih,
		})
	}
	return out, nil
}

func (r *MemoryRepository) QueryD13Findings(_ context.Context, filter DashboardFilter) ([]metrics.D13FindingInput, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]metrics.D13FindingInput, 0, len(r.auditFindings))
	for _, f := range r.auditFindings {
		tgl, err := time.Parse("2006-01-02", f.Tanggal)
		if err != nil {
			continue
		}
		if filter.Tahun > 0 && tgl.Year() != filter.Tahun {
			continue
		}
		if filter.Bulan != nil && int(tgl.Month()) != *filter.Bulan {
			continue
		}
		tenggat, _ := time.Parse("2006-01-02", f.Tenggat)
		out = append(out, metrics.D13FindingInput{
			ID:          f.ID,
			KodeTemuan:  f.KodeTemuan,
			Tanggal:     tgl.UTC(),
			Sumber:      f.Sumber,
			Kategori:    f.Kategori,
			NilaiDampak: f.NilaiDampak,
			Tenggat:     tenggat.UTC(),
			Status:      f.Status,
		})
	}
	return out, nil
}

func (r *MemoryRepository) QueryD14Workloads(_ context.Context, filter DashboardFilter) ([]metrics.D14WorkloadInput, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	type d14Key struct {
		tahun     int
		bulan     int
		kodeKoder string
	}
	type claimAgg struct {
		berkasRI    int64
		berkasRJ    int64
		activeDates map[string]struct{}
	}

	claimMap := make(map[d14Key]*claimAgg)
	for _, c := range r.claims {
		koder := strings.TrimSpace(c.KodeKoder)
		if koder == "" {
			continue
		}
		tahun := c.TglPulang.UTC().Year()
		bulan := int(c.TglPulang.UTC().Month())
		if filter.Tahun > 0 && tahun != filter.Tahun {
			continue
		}
		if filter.Bulan != nil && *filter.Bulan >= 1 && *filter.Bulan <= 12 && bulan != *filter.Bulan {
			continue
		}
		k := d14Key{tahun: tahun, bulan: bulan, kodeKoder: koder}
		agg, ok := claimMap[k]
		if !ok {
			agg = &claimAgg{activeDates: make(map[string]struct{})}
			claimMap[k] = agg
		}
		switch c.JenisRawat {
		case "RI":
			agg.berkasRI++
		case "RJ":
			agg.berkasRJ++
		}
		activeDate := c.TglPulang.UTC().Format("2006-01-02")
		if c.TglKirimKlaim != nil {
			activeDate = c.TglKirimKlaim.UTC().Format("2006-01-02")
		}
		agg.activeDates[activeDate] = struct{}{}
	}

	manualMap := make(map[d14Key]CoderWorkloadRecord)
	for _, w := range r.coderWorkloads {
		if filter.Tahun > 0 && w.Tahun != filter.Tahun {
			continue
		}
		if filter.Bulan != nil && *filter.Bulan >= 1 && *filter.Bulan <= 12 && w.Bulan != *filter.Bulan {
			continue
		}
		k := d14Key{tahun: w.Tahun, bulan: w.Bulan, kodeKoder: strings.TrimSpace(w.KodeKoder)}
		manualMap[k] = w
	}

	keySet := make(map[d14Key]struct{}, len(claimMap)+len(manualMap))
	for k := range claimMap {
		keySet[k] = struct{}{}
	}
	for k := range manualMap {
		keySet[k] = struct{}{}
	}

	keys := make([]d14Key, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].kodeKoder != keys[j].kodeKoder {
			return keys[i].kodeKoder < keys[j].kodeKoder
		}
		if keys[i].tahun != keys[j].tahun {
			return keys[i].tahun < keys[j].tahun
		}
		return keys[i].bulan < keys[j].bulan
	})

	out := make([]metrics.D14WorkloadInput, 0, len(keys))
	for _, k := range keys {
		m, hasManual := manualMap[k]
		c, hasClaim := claimMap[k]

		jenjang := "Koder E-Klaim"
		if hasManual && strings.TrimSpace(m.Jenjang) != "" {
			jenjang = strings.TrimSpace(m.Jenjang)
		}

		hariKerja := 1
		if hasManual && m.HariKerja > 0 {
			hariKerja = m.HariKerja
		} else if hasClaim && len(c.activeDates) > 0 {
			hariKerja = len(c.activeDates)
		}

		var berkasRI, berkasRJ int64
		if hasManual && (m.BerkasRI > 0 || m.BerkasRJ > 0) {
			berkasRI = int64(m.BerkasRI)
			berkasRJ = int64(m.BerkasRJ)
		} else if hasClaim {
			berkasRI = c.berkasRI
			berkasRJ = c.berkasRJ
		} else if hasManual {
			berkasRI = int64(m.BerkasRI)
			berkasRJ = int64(m.BerkasRJ)
		}

		var pendingDijawab int64
		var jamLembur float64
		if hasManual {
			pendingDijawab = int64(m.PendingDijawab)
			jamLembur = m.JamLembur
		}

		out = append(out, metrics.D14WorkloadInput{
			KodeKoder:      k.kodeKoder,
			Jenjang:        jenjang,
			HariKerja:      hariKerja,
			BerkasRI:       berkasRI,
			BerkasRJ:       berkasRJ,
			PendingDijawab: pendingDijawab,
			JamLembur:      jamLembur,
		})
	}
	return out, nil
}

// --- Wave 3 Reconciliations CRUD & State Machine ---

func (r *MemoryRepository) ListReconciliations(_ context.Context, tahun int) ([]ReconciliationRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ReconciliationRecord, 0, len(r.reconciliations))
	for _, rec := range r.reconciliations {
		if tahun > 0 && rec.Tahun != tahun {
			continue
		}
		out = append(out, cloneReconciliation(rec))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tahun != out[j].Tahun {
			return out[i].Tahun > out[j].Tahun
		}
		return out[i].BulanPelayanan < out[j].BulanPelayanan
	})
	return out, nil
}

func (r *MemoryRepository) GetReconciliationByID(_ context.Context, id int64) (*ReconciliationRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, rec := range r.reconciliations {
		if rec.ID == id {
			cp := cloneReconciliation(rec)
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (r *MemoryRepository) CreateReconciliation(_ context.Context, rec ReconciliationRecord) (ReconciliationRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, existing := range r.reconciliations {
		if existing.Tahun == rec.Tahun && existing.BulanPelayanan == rec.BulanPelayanan {
			return ReconciliationRecord{}, ErrConflict
		}
	}

	now := time.Now().UTC()
	rec.ID = r.nextID()
	rec.Status = "DRAFT"
	rec.CreatedAt = now
	rec.UpdatedAt = now

	items := make([]ReconciliationItemRecord, len(rec.Items))
	for i, it := range rec.Items {
		it.ID = r.nextID()
		it.ReconciliationID = rec.ID
		it.NilaiDibayar = 0 // Casemix cannot set payment amounts on creation
		it.CreatedAt = now
		it.UpdatedAt = now
		items[i] = it
	}
	rec.Items = items
	rec.TglBayar = nil
	recomputeReconciliationTotals(&rec)

	r.reconciliations = append(r.reconciliations, cloneReconciliation(rec))
	return cloneReconciliation(rec), nil
}

func (r *MemoryRepository) UpdateReconciliationDraft(_ context.Context, rec ReconciliationRecord) (ReconciliationRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.reconciliations {
		if r.reconciliations[i].ID != rec.ID {
			continue
		}
		existing := &r.reconciliations[i]
		if existing.Status != "DRAFT" {
			return ReconciliationRecord{}, ErrInvalidState
		}

		if _, err := validateDraftItems(existing.Items, rec, existing.TglBA); err != nil {
			return ReconciliationRecord{}, err
		}
		existingItems := make(map[int64]ReconciliationItemRecord, len(existing.Items))
		for _, oldIt := range existing.Items {
			existingItems[oldIt.ID] = oldIt
		}

		now := time.Now().UTC()
		existing.TglKirim = strPtrCopy(rec.TglKirim)
		existing.TglBA = strPtrCopy(rec.TglBA)
		existing.TglJatuhTempo = strPtrCopy(rec.TglJatuhTempo)
		existing.PenjelasanSelisih = rec.PenjelasanSelisih
		existing.UpdatedAt = now

		if len(rec.Items) > 0 {
			newItems := make([]ReconciliationItemRecord, len(rec.Items))
			for idx, it := range rec.Items {
				if it.ID == 0 {
					it.ID = r.nextID()
					it.CreatedAt = now
					it.NilaiDibayar = 0
				} else {
					old := existingItems[it.ID]
					it.NilaiDibayar = old.NilaiDibayar
					it.CreatedAt = old.CreatedAt
				}
				it.ReconciliationID = existing.ID
				it.UpdatedAt = now
				newItems[idx] = it
			}
			existing.Items = newItems
		}
		recomputeReconciliationTotals(existing)
		return cloneReconciliation(*existing), nil
	}
	return ReconciliationRecord{}, ErrNotFound
}

func (r *MemoryRepository) ApplyReconciliationKeuanganInput(_ context.Context, id int64, tglBayar *string, payments []KeuanganItemPayment) (ReconciliationRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.reconciliations {
		if r.reconciliations[i].ID != id {
			continue
		}
		existing := &r.reconciliations[i]
		if existing.Status != "DRAFT" {
			return ReconciliationRecord{}, ErrInvalidState
		}

		payMap := make(map[int64]int64, len(payments))
		for _, p := range payments {
			payMap[p.ItemID] = p.NilaiDibayar
		}

		// Validate all requested item IDs belong to this reconciliation
		matched := 0
		for _, it := range existing.Items {
			if _, ok := payMap[it.ID]; ok {
				matched++
			}
		}
		if matched != len(payMap) {
			return ReconciliationRecord{}, ErrNotFound
		}

		now := time.Now().UTC()
		if tglBayar != nil {
			existing.TglBayar = strPtrCopy(tglBayar)
		}
		for idx := range existing.Items {
			if val, ok := payMap[existing.Items[idx].ID]; ok {
				existing.Items[idx].NilaiDibayar = val
				existing.Items[idx].UpdatedAt = now
			}
		}
		existing.UpdatedAt = now
		recomputeReconciliationTotals(existing)
		return cloneReconciliation(*existing), nil
	}
	return ReconciliationRecord{}, ErrNotFound
}

func (r *MemoryRepository) TransitionReconciliationStatus(_ context.Context, id int64, expectedStatus, newStatus string, actorID *int64, ts time.Time) (ReconciliationRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.reconciliations {
		if r.reconciliations[i].ID != id {
			continue
		}
		existing := &r.reconciliations[i]
		if existing.Status != expectedStatus {
			return ReconciliationRecord{}, ErrInvalidState
		}
		existing.Status = newStatus
		existing.UpdatedAt = ts
		switch newStatus {
		case "VERIFIED_KEU":
			existing.VerifiedKeuBy = int64PtrCopy(actorID)
			existing.VerifiedKeuAt = timePtrCopy(&ts)
		case "APPROVED_CMX":
			existing.ApprovedCmxBy = int64PtrCopy(actorID)
			existing.ApprovedCmxAt = timePtrCopy(&ts)
		case "DRAFT":
			existing.VerifiedKeuBy = nil
			existing.VerifiedKeuAt = nil
			existing.ApprovedCmxBy = nil
			existing.ApprovedCmxAt = nil
		}
		return cloneReconciliation(*existing), nil
	}
	return ReconciliationRecord{}, ErrNotFound
}

// --- Wave 3 Audit Findings (D13) ---

func computeFindingOverdue(f AuditFindingRecord, asOfDate time.Time) bool {
	if f.Status == "SELESAI" {
		return false
	}
	tenggat, err := time.Parse("2006-01-02", f.Tenggat)
	if err != nil {
		return false
	}
	a := time.Date(asOfDate.UTC().Year(), asOfDate.UTC().Month(), asOfDate.UTC().Day(), 0, 0, 0, 0, time.UTC)
	return a.After(tenggat.UTC())
}

func (r *MemoryRepository) ListAuditFindings(_ context.Context, filter OperationalFilter, asOfDate time.Time) ([]AuditFindingRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]AuditFindingRecord, 0, len(r.auditFindings))
	for _, f := range r.auditFindings {
		if filter.Status != "" && f.Status != filter.Status {
			continue
		}
		if filter.Tahun > 0 || filter.Bulan != nil {
			tgl, err := time.Parse("2006-01-02", f.Tanggal)
			if err != nil {
				continue
			}
			if filter.Tahun > 0 && tgl.Year() != filter.Tahun {
				continue
			}
			if filter.Bulan != nil && int(tgl.Month()) != *filter.Bulan {
				continue
			}
		}
		cp := f
		cp.TglSelesai = strPtrCopy(f.TglSelesai)
		cp.IsOverdue = computeFindingOverdue(cp, asOfDate)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func (r *MemoryRepository) GetAuditFindingByID(_ context.Context, id int64, asOfDate time.Time) (*AuditFindingRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, f := range r.auditFindings {
		if f.ID == id {
			cp := f
			cp.TglSelesai = strPtrCopy(f.TglSelesai)
			cp.IsOverdue = computeFindingOverdue(cp, asOfDate)
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (r *MemoryRepository) CreateAuditFinding(_ context.Context, rec AuditFindingRecord) (AuditFindingRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, f := range r.auditFindings {
		if strings.EqualFold(f.KodeTemuan, rec.KodeTemuan) {
			return AuditFindingRecord{}, ErrConflict
		}
	}
	now := time.Now().UTC()
	rec.ID = r.nextID()
	rec.CreatedAt = now
	rec.UpdatedAt = now
	rec.IsOverdue = computeFindingOverdue(rec, now)
	r.auditFindings = append(r.auditFindings, rec)
	return rec, nil
}

func (r *MemoryRepository) UpdateAuditFinding(_ context.Context, rec AuditFindingRecord) (AuditFindingRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.auditFindings {
		if r.auditFindings[i].ID == rec.ID {
			rec.UpdatedAt = time.Now().UTC()
			rec.IsOverdue = computeFindingOverdue(rec, rec.UpdatedAt)
			r.auditFindings[i] = rec
			return rec, nil
		}
	}
	return AuditFindingRecord{}, ErrNotFound
}

// --- Wave 3 Coder Workload (D14) ---

func (r *MemoryRepository) ListCoderWorkloads(_ context.Context, filter OperationalFilter) ([]CoderWorkloadRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]CoderWorkloadRecord, 0, len(r.coderWorkloads))
	for _, w := range r.coderWorkloads {
		if filter.Tahun > 0 && w.Tahun != filter.Tahun {
			continue
		}
		if filter.Bulan != nil && w.Bulan != *filter.Bulan {
			continue
		}
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tahun != out[j].Tahun {
			return out[i].Tahun > out[j].Tahun
		}
		if out[i].Bulan != out[j].Bulan {
			return out[i].Bulan > out[j].Bulan
		}
		return out[i].KodeKoder < out[j].KodeKoder
	})
	return out, nil
}

func (r *MemoryRepository) UpsertCoderWorkload(_ context.Context, rec CoderWorkloadRecord) (CoderWorkloadRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now().UTC()
	for i := range r.coderWorkloads {
		existing := &r.coderWorkloads[i]
		if existing.Tahun == rec.Tahun && existing.Bulan == rec.Bulan && existing.KodeKoder == rec.KodeKoder {
			existing.Jenjang = rec.Jenjang
			existing.HariKerja = rec.HariKerja
			existing.BerkasRI = rec.BerkasRI
			existing.BerkasRJ = rec.BerkasRJ
			existing.PendingDijawab = rec.PendingDijawab
			existing.JamLembur = rec.JamLembur
			existing.UpdatedAt = now
			return *existing, nil
		}
	}
	rec.ID = r.nextID()
	rec.CreatedAt = now
	rec.UpdatedAt = now
	r.coderWorkloads = append(r.coderWorkloads, rec)
	return rec, nil
}

// --- Wave 3 Zero-PII Export Queries ---

func (r *MemoryRepository) ListClaimsForExport(_ context.Context, filter DashboardFilter) ([]ClaimSummaryExportRow, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ClaimSummaryExportRow, 0, len(r.claims))
	for _, c := range r.claims {
		if filter.Tahun > 0 && c.TglPulang.UTC().Year() != filter.Tahun {
			continue
		}
		if filter.Bulan != nil && int(c.TglPulang.UTC().Month()) != *filter.Bulan {
			continue
		}
		if filter.JenisRawat != "" && c.JenisRawat != filter.JenisRawat {
			continue
		}
		if filter.SMFCode != "" && !strings.EqualFold(c.SMFCode, filter.SMFCode) {
			continue
		}
		out = append(out, ClaimSummaryExportRow{
			NoSEP:          c.NoSEP,
			TglPulang:      c.TglPulang.UTC().Format("2006-01-02"),
			JenisRawat:     c.JenisRawat,
			SMFCode:        c.SMFCode,
			KelasRawat:     c.KelasRawat,
			KodeDPJP:       c.KodeDPJP,
			DPJPCodes:      c.DPJPCodes,
			INACBGCode:     c.INACBGCode,
			SeverityINACBG: c.SeverityINACBG,
			TarifINACBG:    c.TarifINACBG,
			BiayaRiilRS:    c.BiayaRiilRS,
			NilaiDisetujui: c.NilaiDisetujui,
			StatusKlaim:    c.StatusKlaim,
			LOSHari:        int(c.LOSHari),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].NoSEP < out[j].NoSEP
	})
	return out, nil
}

// AuditLogsSnapshot returns a copy of all recorded audit entries (for verification tests).
func (r *MemoryRepository) AuditLogsSnapshot() []middleware.AuditEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cp := make([]middleware.AuditEntry, len(r.auditLogs))
	copy(cp, r.auditLogs)
	return cp
}

package repository

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
)

func normalizeSelfAuditCheck(v string) string {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "TIDAK":
		return "TIDAK"
	case "NA", "N/A":
		return "NA"
	default:
		return "YA"
	}
}

func enrichSelfAuditRecord(rec CodingSelfAuditRecord) CodingSelfAuditRecord {
	rec.CekDUKonsisten = normalizeSelfAuditCheck(rec.CekDUKonsisten)
	rec.CekDSBerbukti = normalizeSelfAuditCheck(rec.CekDSBerbukti)
	rec.CekDSTidakTerlewat = normalizeSelfAuditCheck(rec.CekDSTidakTerlewat)
	rec.CekSpesifikQuery = normalizeSelfAuditCheck(rec.CekSpesifikQuery)
	rec.CekKamusIMBenar = normalizeSelfAuditCheck(rec.CekKamusIMBenar)
	rec.CekProsedurSesuai = normalizeSelfAuditCheck(rec.CekProsedurSesuai)
	rec.CekBerkasLengkap = normalizeSelfAuditCheck(rec.CekBerkasLengkap)
	rec.CekGrouperWajar = normalizeSelfAuditCheck(rec.CekGrouperWajar)

	rec.JumlahTemuan = metrics.CountSelfAuditFindings(
		rec.CekDUKonsisten,
		rec.CekDSBerbukti,
		rec.CekDSTidakTerlewat,
		rec.CekSpesifikQuery,
		rec.CekKamusIMBenar,
		rec.CekProsedurSesuai,
		rec.CekBerkasLengkap,
		rec.CekGrouperWajar,
	)

	if t, ok := parseDateStr(rec.TglAudit); ok {
		rec.TglAudit = t.Format("2006-01-02")
		rec.Tahun = t.Year()
		rec.Bulan = int(t.Month())
	}

	if rec.StatusPreSubmit == "" {
		if rec.JumlahTemuan > 0 {
			rec.StatusPreSubmit = "PERLU_REVISI"
		} else {
			rec.StatusPreSubmit = "SIAP_KIRIM"
		}
	}
	return rec
}

func selfAuditRecordsToMetricInputs(records []CodingSelfAuditRecord) []metrics.SelfAuditItemInput {
	inputs := make([]metrics.SelfAuditItemInput, 0, len(records))
	for _, rec := range records {
		inputs = append(inputs, metrics.SelfAuditItemInput{
			KodeKoder:          rec.KodeKoder,
			CekDUKonsisten:     rec.CekDUKonsisten,
			CekDSBerbukti:      rec.CekDSBerbukti,
			CekDSTidakTerlewat: rec.CekDSTidakTerlewat,
			CekSpesifikQuery:   rec.CekSpesifikQuery,
			CekKamusIMBenar:    rec.CekKamusIMBenar,
			CekProsedurSesuai:  rec.CekProsedurSesuai,
			CekBerkasLengkap:   rec.CekBerkasLengkap,
			CekGrouperWajar:    rec.CekGrouperWajar,
			StatusPreSubmit:    rec.StatusPreSubmit,
			JumlahTemuan:       rec.JumlahTemuan,
		})
	}
	return inputs
}

func (r *MemoryRepository) ListCodingSelfAudits(_ context.Context, filter SelfAuditFilter) ([]CodingSelfAuditRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]CodingSelfAuditRecord, 0, len(r.codingSelfAudits))
	for _, rec := range r.codingSelfAudits {
		enriched := enrichSelfAuditRecord(rec)
		if filter.SMFCode != "" && enriched.SMFCode != filter.SMFCode {
			continue
		}
		if filter.Tahun > 0 && enriched.Tahun != filter.Tahun {
			continue
		}
		if filter.Bulan != nil && enriched.Bulan != *filter.Bulan {
			continue
		}
		if filter.KodeKoder != "" && !strings.EqualFold(enriched.KodeKoder, filter.KodeKoder) {
			continue
		}
		if filter.StatusPreSubmit != "" && !strings.EqualFold(enriched.StatusPreSubmit, filter.StatusPreSubmit) {
			continue
		}
		if filter.NoSEP != "" && enriched.NoSEP != filter.NoSEP {
			continue
		}
		out = append(out, enriched)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].TglAudit != out[j].TglAudit {
			return out[i].TglAudit > out[j].TglAudit
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func (r *MemoryRepository) GetCodingSelfAuditByID(_ context.Context, id int64) (*CodingSelfAuditRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, rec := range r.codingSelfAudits {
		if rec.ID == id {
			cp := enrichSelfAuditRecord(rec)
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (r *MemoryRepository) UpsertCodingSelfAudit(_ context.Context, rec CodingSelfAuditRecord) (CodingSelfAuditRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now().UTC()
	if rec.SMFCode == "" {
		if c, ok := r.claims[rec.NoSEP]; ok {
			rec.SMFCode = c.SMFCode
		}
	}
	rec = enrichSelfAuditRecord(rec)

	for i := range r.codingSelfAudits {
		if r.codingSelfAudits[i].NoSEP == rec.NoSEP {
			rec.ID = r.codingSelfAudits[i].ID
			rec.CreatedAt = r.codingSelfAudits[i].CreatedAt
			rec.UpdatedAt = now
			r.codingSelfAudits[i] = rec
			return rec, nil
		}
	}

	rec.ID = r.nextID()
	rec.CreatedAt = now
	rec.UpdatedAt = now
	r.codingSelfAudits = append(r.codingSelfAudits, rec)
	return rec, nil
}

func (r *MemoryRepository) UpdateCodingSelfAudit(_ context.Context, rec CodingSelfAuditRecord) (CodingSelfAuditRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now().UTC()
	for i := range r.codingSelfAudits {
		if r.codingSelfAudits[i].ID == rec.ID {
			rec.NoSEP = r.codingSelfAudits[i].NoSEP
			if rec.SMFCode == "" {
				rec.SMFCode = r.codingSelfAudits[i].SMFCode
			}
			rec = enrichSelfAuditRecord(rec)
			rec.CreatedAt = r.codingSelfAudits[i].CreatedAt
			rec.UpdatedAt = now
			r.codingSelfAudits[i] = rec
			return rec, nil
		}
	}
	return CodingSelfAuditRecord{}, ErrNotFound
}

func (r *MemoryRepository) DeleteCodingSelfAudit(_ context.Context, id int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.codingSelfAudits {
		if r.codingSelfAudits[i].ID == id {
			r.codingSelfAudits = append(r.codingSelfAudits[:i], r.codingSelfAudits[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

func (r *MemoryRepository) QueryCodingSelfAuditSummary(ctx context.Context, filter SelfAuditFilter) (metrics.SelfAuditSummary, error) {
	items, err := r.ListCodingSelfAudits(ctx, filter)
	if err != nil {
		return metrics.SelfAuditSummary{}, err
	}
	return metrics.ComputeSelfAuditSummary(selfAuditRecordsToMetricInputs(items)), nil
}

// -----------------------------------------------------------------------------
// Modul D: RI Pre-Coding Document Checklists (Zero-PII)
// -----------------------------------------------------------------------------

func normalizeRIChecklistItemVal(v string) string {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "KURANG":
		return "KURANG"
	case "NA", "N/A":
		return "NA"
	default:
		return "ADA"
	}
}

func cloneStringMapNormalized(src map[string]string) map[string]string {
	out := make(map[string]string, len(src))
	for k, v := range src {
		trimmedKey := strings.TrimSpace(k)
		if trimmedKey == "" {
			continue
		}
		out[trimmedKey] = normalizeRIChecklistItemVal(v)
	}
	return out
}

func cloneNonNilStringSlice(src []string) []string {
	if len(src) == 0 {
		return []string{}
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}

func cloneStringPtr(src *string) *string {
	if src == nil {
		return nil
	}
	v := strings.TrimSpace(*src)
	if v == "" {
		return nil
	}
	return &v
}

func cloneIntPtr(src *int) *int {
	if src == nil {
		return nil
	}
	v := *src
	return &v
}

func enrichRIChecklistRecord(rec RIDocumentChecklistRecord) RIDocumentChecklistRecord {
	rec.BagianAItems = cloneStringMapNormalized(rec.BagianAItems)
	rec.BagianBItems = metrics.ActiveRIChecklistBItems(metrics.NormalizeRIChecklistBItems(cloneStringMapNormalized(rec.BagianBItems)), rec.KategoriKhusus)
	rec.KategoriKhusus = cloneNonNilStringSlice(rec.KategoriKhusus)
	rec.UnitTujuanKembali = cloneStringPtr(rec.UnitTujuanKembali)
	rec.TglDikembalikan = cloneStringPtr(rec.TglDikembalikan)
	rec.TglKembaliLengkap = cloneStringPtr(rec.TglKembaliLengkap)

	rec.StatusBerkas, rec.JumlahKurang, _ = metrics.EvaluateRIChecklist(rec.BagianAItems, rec.BagianBItems, rec.KategoriKhusus)

	if t, ok := parseDateStr(rec.TglPeriksa); ok {
		rec.TglPeriksa = t.Format("2006-01-02")
		rec.Tahun = t.Year()
		rec.Bulan = int(t.Month())
	}

	rec.LamaKembaliHari = nil
	if rec.TglDikembalikan != nil {
		if tSend, ok := parseDateStr(*rec.TglDikembalikan); ok {
			formatted := tSend.Format("2006-01-02")
			rec.TglDikembalikan = &formatted
			if rec.TglKembaliLengkap != nil {
				if tRet, okRet := parseDateStr(*rec.TglKembaliLengkap); okRet {
					formattedRet := tRet.Format("2006-01-02")
					rec.TglKembaliLengkap = &formattedRet
					days := int(tRet.Sub(tSend).Hours() / 24)
					if days >= 0 {
						rec.LamaKembaliHari = &days
					}
				}
			}
		}
	} else if rec.TglKembaliLengkap != nil {
		if tRet, okRet := parseDateStr(*rec.TglKembaliLengkap); okRet {
			formattedRet := tRet.Format("2006-01-02")
			rec.TglKembaliLengkap = &formattedRet
		}
	}

	return rec
}

func riChecklistRecordsToMetricInputs(records []RIDocumentChecklistRecord) []metrics.RIChecklistItemInput {
	inputs := make([]metrics.RIChecklistItemInput, 0, len(records))
	for _, rec := range records {
		inputs = append(inputs, metrics.RIChecklistItemInput{
			SMFCode:           rec.SMFCode,
			BagianAItems:      rec.BagianAItems,
			KategoriKhusus:    rec.KategoriKhusus,
			BagianBItems:      rec.BagianBItems,
			JumlahKurang:      rec.JumlahKurang,
			StatusBerkas:      rec.StatusBerkas,
			TglDikembalikan:   cloneStringPtr(rec.TglDikembalikan),
			TglKembaliLengkap: cloneStringPtr(rec.TglKembaliLengkap),
			LamaKembaliHari:   cloneIntPtr(rec.LamaKembaliHari),
		})
	}
	return inputs
}

func (r *MemoryRepository) SearchRIChecklistClaims(_ context.Context, filter DashboardFilter, noSEP string) ([]RIChecklistClaimOption, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	registered := make(map[string]int64, len(r.riDocChecklists))
	for _, rec := range r.riDocChecklists {
		registered[rec.NoSEP] = rec.ID
	}
	items := make([]RIChecklistClaimOption, 0)
	for _, c := range r.claims {
		if c.JenisRawat != "RI" || (filter.SMFCode != "" && c.SMFCode != filter.SMFCode) {
			continue
		}
		id, hasChecklist := registered[c.NoSEP]
		if noSEP == "" {
			if hasChecklist || c.TglPulang.Year() != filter.Tahun ||
				(filter.Bulan != nil && int(c.TglPulang.Month()) != *filter.Bulan) {
				continue
			}
		} else if !strings.HasPrefix(c.NoSEP, noSEP) {
			continue
		}
		item := RIChecklistClaimOption{
			NoSEP: c.NoSEP, SMFCode: c.SMFCode, TglPulang: c.TglPulang.Format(time.DateOnly), LOSHari: c.LOSHari,
			KelompokKasus: c.KelompokKasus,
		}
		if c.IsResume24Jam != nil {
			value := *c.IsResume24Jam
			item.IsResume24Jam = &value
		}
		if c.ResumeSignedAt != nil {
			value := *c.ResumeSignedAt
			item.ResumeSigned = &value
		}
		if hasChecklist {
			item.ChecklistID = &id
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if (items[i].NoSEP == noSEP) != (items[j].NoSEP == noSEP) {
			return items[i].NoSEP == noSEP
		}
		if items[i].TglPulang != items[j].TglPulang {
			return items[i].TglPulang > items[j].TglPulang
		}
		return items[i].NoSEP < items[j].NoSEP
	})
	return items[:min(len(items), PendingClaimSearchLimit)], nil
}

func (r *MemoryRepository) riChecklistWithReferences(rec RIDocumentChecklistRecord) RIDocumentChecklistRecord {
	if claim := r.claims[rec.NoSEP]; claim != nil {
		rec.TglPulang = claim.TglPulang.Format(time.DateOnly)
		rec.KelompokKasus = claim.KelompokKasus
	}
	if rec.CheckedBy != nil {
		if user := r.users[*rec.CheckedBy]; user != nil {
			rec.DiperiksaOleh = user.Username
			if user.KodeKoder != nil && *user.KodeKoder != "" {
				rec.DiperiksaOleh = *user.KodeKoder
			}
		}
	}
	return rec
}

func (r *MemoryRepository) ListRIDocumentChecklists(_ context.Context, filter RIChecklistFilter) ([]RIDocumentChecklistRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]RIDocumentChecklistRecord, 0, len(r.riDocChecklists))
	for _, rec := range r.riDocChecklists {
		enriched := enrichRIChecklistRecord(rec)
		if filter.SMFCode != "" && enriched.SMFCode != filter.SMFCode {
			continue
		}
		if filter.Tahun > 0 && enriched.Tahun != filter.Tahun {
			continue
		}
		if filter.Bulan != nil && enriched.Bulan != *filter.Bulan {
			continue
		}
		if filter.StatusBerkas != "" && !strings.EqualFold(enriched.StatusBerkas, filter.StatusBerkas) {
			continue
		}
		if filter.NoSEP != "" && enriched.NoSEP != filter.NoSEP {
			continue
		}
		out = append(out, r.riChecklistWithReferences(enriched))
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].TglPeriksa != out[j].TglPeriksa {
			return out[i].TglPeriksa > out[j].TglPeriksa
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

func (r *MemoryRepository) GetRIDocumentChecklistByID(_ context.Context, id int64) (*RIDocumentChecklistRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, rec := range r.riDocChecklists {
		if rec.ID == id {
			cp := r.riChecklistWithReferences(enrichRIChecklistRecord(rec))
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (r *MemoryRepository) UpsertRIDocumentChecklist(_ context.Context, rec RIDocumentChecklistRecord) (RIDocumentChecklistRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now().UTC()
	if rec.SMFCode == "" {
		if c, ok := r.claims[rec.NoSEP]; ok {
			rec.SMFCode = c.SMFCode
		}
	}
	rec = enrichRIChecklistRecord(rec)

	for i := range r.riDocChecklists {
		if r.riDocChecklists[i].NoSEP == rec.NoSEP {
			rec.ID = r.riDocChecklists[i].ID
			rec.CreatedAt = r.riDocChecklists[i].CreatedAt
			rec.UpdatedAt = now
			r.riDocChecklists[i] = rec
			return enrichRIChecklistRecord(rec), nil
		}
	}

	rec.ID = r.nextID()
	rec.CreatedAt = now
	rec.UpdatedAt = now
	r.riDocChecklists = append(r.riDocChecklists, rec)
	return enrichRIChecklistRecord(rec), nil
}

func (r *MemoryRepository) UpdateRIDocumentChecklist(_ context.Context, rec RIDocumentChecklistRecord) (RIDocumentChecklistRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now().UTC()
	for i := range r.riDocChecklists {
		if r.riDocChecklists[i].ID == rec.ID {
			rec.NoSEP = r.riDocChecklists[i].NoSEP
			if rec.SMFCode == "" {
				rec.SMFCode = r.riDocChecklists[i].SMFCode
			}
			rec = enrichRIChecklistRecord(rec)
			rec.CreatedAt = r.riDocChecklists[i].CreatedAt
			rec.UpdatedAt = now
			r.riDocChecklists[i] = rec
			return enrichRIChecklistRecord(rec), nil
		}
	}
	return RIDocumentChecklistRecord{}, ErrNotFound
}

func (r *MemoryRepository) QueryRIDocumentChecklistSummary(ctx context.Context, filter RIChecklistFilter) (metrics.RIChecklistSummary, error) {
	items, err := r.ListRIDocumentChecklists(ctx, filter)
	if err != nil {
		return metrics.RIChecklistSummary{}, err
	}
	return metrics.ComputeRIChecklistSummary(riChecklistRecordsToMetricInputs(items)), nil
}

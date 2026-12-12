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

package repository

import (
	"context"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
)

// UngroupableParetoItem summarizes one iDRG 36xxxxx ungroupable code in Pareto order.
type UngroupableParetoItem struct {
	Code           string `json:"code"`
	Title          string `json:"title"`
	Count          int    `json:"count"`
	Recommendation string `json:"recommendation"`
}

// AuditFlagCodeSummary aggregates occurrences of a single clinical audit flag code.
type AuditFlagCodeSummary struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Category string `json:"category"`
	Count    int    `json:"count"`
}

// AuditFlagSummary aggregates Zero-PII clinical audit flags by severity and code.
type AuditFlagSummary struct {
	CriticalCount int                    `json:"critical_count"`
	WarningCount  int                    `json:"warning_count"`
	InfoCount     int                    `json:"info_count"`
	TBUnvalidated int                    `json:"tb_unvalidated_count"`
	ByCode        []AuditFlagCodeSummary `json:"by_code"`
}

// TopupKRISBySMF summarizes KRIS weights and whole-IDR iDRG top-up totals per SMF.
type TopupKRISBySMF struct {
	SMFCode           string   `json:"smf_code"`
	ClaimsWithTopup   int      `json:"claims_with_topup"`
	TotalTopupTarif   int64    `json:"total_topup_tarif"`
	AvgCostWeight     *float64 `json:"avg_cost_weight,omitempty"`
	AvgKRISCostWeight *float64 `json:"avg_kris_cost_weight,omitempty"`
}

// TopupKRISSummary summarizes overall KRIS/cost weights and whole-IDR top-up contribution.
type TopupKRISSummary struct {
	ClaimsWithTopup    int              `json:"claims_with_topup"`
	TotalTopupTarif    int64            `json:"total_topup_tarif"`
	AvgCostWeight      *float64         `json:"avg_cost_weight,omitempty"`
	AvgKRISCostWeight  *float64         `json:"avg_kris_cost_weight,omitempty"`
	AvgTotalCostWeight *float64         `json:"avg_total_cost_weight,omitempty"`
	BySMF              []TopupKRISBySMF `json:"by_smf"`
}

// EKlaim510xSummary is the lightweight Zero-PII aggregate returned by GET /api/v1/dashboard/eklaim-510x-summary.
type EKlaim510xSummary struct {
	TotalSyncedClaims int                     `json:"total_synced_claims"`
	UngroupableTotal  int                     `json:"ungroupable_total"`
	UngroupablePareto []UngroupableParetoItem `json:"ungroupable_pareto"`
	AuditFlagSummary  AuditFlagSummary        `json:"audit_flag_summary"`
	TopupKRISSummary  TopupKRISSummary        `json:"topup_kris_summary"`
}

func newEmptyEKlaim510xSummary() EKlaim510xSummary {
	return EKlaim510xSummary{
		UngroupablePareto: []UngroupableParetoItem{},
		AuditFlagSummary: AuditFlagSummary{
			ByCode: []AuditFlagCodeSummary{},
		},
		TopupKRISSummary: TopupKRISSummary{
			BySMF: []TopupKRISBySMF{},
		},
	}
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func avgPtr(sum float64, count int) *float64 {
	if count == 0 {
		return nil
	}
	v := round4(sum / float64(count))
	return &v
}

func enrichUngroupablePareto(counts map[string]int) []UngroupableParetoItem {
	out := make([]UngroupableParetoItem, 0, len(counts))
	for code, cnt := range counts {
		if cnt <= 0 {
			continue
		}
		item := UngroupableParetoItem{
			Code:           code,
			Title:          "iDRG Ungroupable (" + code + ")",
			Count:          cnt,
			Recommendation: "Periksa kesesuaian diagnosis utama, usia/jenis kelamin, dan kode prosedur penyerta.",
		}
		if info, ok := eklaim.LookupIDRGUngroupable(code); ok {
			item.Title = info.Title
			item.Recommendation = info.Recommendation
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Code < out[j].Code
	})
	if len(out) > 10 {
		out = out[:10]
	}
	return out
}

func sortAuditFlagCodes(m map[string]*AuditFlagCodeSummary) []AuditFlagCodeSummary {
	out := make([]AuditFlagCodeSummary, 0, len(m))
	for _, v := range m {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Code < out[j].Code
	})
	return out
}

// QueryEKlaim510xSummary aggregates E-Klaim 5.10.x risk signals, ungroupable Pareto,
// and KRIS/Top-Up financial contribution from PostgreSQL (Migration 000023 columns).
func (r *PostgresRepository) QueryEKlaim510xSummary(ctx context.Context, filter DashboardFilter) (EKlaim510xSummary, error) {
	out := newEmptyEKlaim510xSummary()
	where, args := buildClaimFilterClause(filter, "EXTRACT(YEAR FROM tgl_pulang)", "EXTRACT(MONTH FROM tgl_pulang)")
	syncCond := "(eklaim_synced_at IS NOT NULL OR eklaim_coding_read_at IS NOT NULL OR idrg_eklaim_synced_at IS NOT NULL)"
	if where == "" {
		where = " WHERE " + syncCond
	} else {
		where += " AND " + syncCond
	}

	// 1. Overall totals & KRIS / Top-Up financial summary
	var avgCW, avgKRIS, avgTotalCW *float64
	if err := r.pool.QueryRow(ctx, `
		SELECT
			COUNT(*)::int,
			COUNT(*) FILTER (WHERE idrg_ungroupable_code IS NOT NULL)::int,
			COUNT(*) FILTER (WHERE idrg_topup_total_tarif > 0)::int,
			COALESCE(SUM(idrg_topup_total_tarif), 0)::bigint,
			AVG(idrg_cost_weight)::double precision,
			AVG(idrg_kris_cost_weight)::double precision,
			AVG(idrg_total_cost_weight)::double precision
		FROM claims
	`+where, args...).Scan(
		&out.TotalSyncedClaims,
		&out.UngroupableTotal,
		&out.TopupKRISSummary.ClaimsWithTopup,
		&out.TopupKRISSummary.TotalTopupTarif,
		&avgCW,
		&avgKRIS,
		&avgTotalCW,
	); err != nil {
		return out, err
	}
	if avgCW != nil {
		v := round4(*avgCW)
		out.TopupKRISSummary.AvgCostWeight = &v
	}
	if avgKRIS != nil {
		v := round4(*avgKRIS)
		out.TopupKRISSummary.AvgKRISCostWeight = &v
	}
	if avgTotalCW != nil {
		v := round4(*avgTotalCW)
		out.TopupKRISSummary.AvgTotalCostWeight = &v
	}

	// 2. Ungroupable Pareto (top 10, leverages idx_claims_idrg_ungroupable_code)
	ugRows, err := r.pool.Query(ctx, `
		SELECT idrg_ungroupable_code, COUNT(*)::int AS cnt
		FROM claims
	`+where+` AND idrg_ungroupable_code IS NOT NULL
		GROUP BY idrg_ungroupable_code
		ORDER BY cnt DESC, idrg_ungroupable_code ASC
		LIMIT 10
	`, args...)
	if err != nil {
		return out, err
	}
	ugCounts := make(map[string]int)
	for ugRows.Next() {
		var code string
		var cnt int
		if err := ugRows.Scan(&code, &cnt); err != nil {
			ugRows.Close()
			return out, err
		}
		ugCounts[strings.TrimSpace(code)] = cnt
	}
	ugRows.Close()
	if err := ugRows.Err(); err != nil {
		return out, err
	}
	out.UngroupablePareto = enrichUngroupablePareto(ugCounts)

	// 3. Audit flags breakdown (leverages eklaim_audit_flags JSONB)
	flagRows, err := r.pool.Query(ctx, `
		SELECT
			COALESCE(f->>'code', '') AS code,
			COALESCE(f->>'severity', '') AS severity,
			COALESCE(f->>'category', '') AS category,
			COUNT(*)::int AS cnt
		FROM claims, jsonb_array_elements(eklaim_audit_flags) AS f
	`+where+` AND jsonb_array_length(eklaim_audit_flags) > 0
		GROUP BY 1, 2, 3
		ORDER BY cnt DESC, code ASC
	`, args...)
	if err != nil {
		return out, err
	}
	flagByCode := make(map[string]*AuditFlagCodeSummary)
	for flagRows.Next() {
		var code, sev, cat string
		var cnt int
		if err := flagRows.Scan(&code, &sev, &cat, &cnt); err != nil {
			flagRows.Close()
			return out, err
		}
		switch strings.ToUpper(sev) {
		case eklaim.AuditSeverityCritical:
			out.AuditFlagSummary.CriticalCount += cnt
		case eklaim.AuditSeverityWarning:
			out.AuditFlagSummary.WarningCount += cnt
		case eklaim.AuditSeverityInfo:
			out.AuditFlagSummary.InfoCount += cnt
		}
		if code == "AUDIT_TB_SITB" {
			out.AuditFlagSummary.TBUnvalidated += cnt
		}
		if existing, ok := flagByCode[code]; ok {
			existing.Count += cnt
		} else {
			flagByCode[code] = &AuditFlagCodeSummary{
				Code:     code,
				Severity: sev,
				Category: cat,
				Count:    cnt,
			}
		}
	}
	flagRows.Close()
	if err := flagRows.Err(); err != nil {
		return out, err
	}
	out.AuditFlagSummary.ByCode = sortAuditFlagCodes(flagByCode)

	// 4. Top-Up & KRIS breakdown per SMF
	smfRows, err := r.pool.Query(ctx, `
		SELECT
			COALESCE(NULLIF(smf_code, ''), 'LAINNYA') AS smf_code,
			COUNT(*) FILTER (WHERE idrg_topup_total_tarif > 0)::int AS claims_with_topup,
			COALESCE(SUM(idrg_topup_total_tarif), 0)::bigint AS total_topup_tarif,
			AVG(idrg_cost_weight)::double precision,
			AVG(idrg_kris_cost_weight)::double precision
		FROM claims
	`+where+`
		GROUP BY 1
		HAVING COUNT(*) FILTER (WHERE idrg_topup_total_tarif > 0) > 0
		    OR AVG(idrg_kris_cost_weight) IS NOT NULL
		    OR AVG(idrg_cost_weight) IS NOT NULL
		ORDER BY total_topup_tarif DESC, smf_code ASC
	`, args...)
	if err != nil {
		return out, err
	}
	defer smfRows.Close()
	for smfRows.Next() {
		var row TopupKRISBySMF
		var smfCW, smfKRIS *float64
		if err := smfRows.Scan(&row.SMFCode, &row.ClaimsWithTopup, &row.TotalTopupTarif, &smfCW, &smfKRIS); err != nil {
			return out, err
		}
		if smfCW != nil {
			v := round4(*smfCW)
			row.AvgCostWeight = &v
		}
		if smfKRIS != nil {
			v := round4(*smfKRIS)
			row.AvgKRISCostWeight = &v
		}
		out.TopupKRISSummary.BySMF = append(out.TopupKRISSummary.BySMF, row)
	}
	return out, smfRows.Err()
}

// QueryEKlaim510xSummary computes the identical Zero-PII 5.10.x aggregation from MemoryRepository.
func (r *MemoryRepository) QueryEKlaim510xSummary(_ context.Context, filter DashboardFilter) (EKlaim510xSummary, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := newEmptyEKlaim510xSummary()
	ugCounts := make(map[string]int)
	flagByCode := make(map[string]*AuditFlagCodeSummary)

	type smfAcc struct {
		claimsWithTopup int
		totalTopupTarif int64
		cwSum           float64
		cwCnt           int
		krisSum         float64
		krisCnt         int
	}
	bySMF := make(map[string]*smfAcc)

	var cwSum, krisSum, totalCWSum float64
	var cwCnt, krisCnt, totalCWCnt int

	for _, c := range r.claims {
		if !matchesClaimFilter(c, filter) {
			continue
		}
		if c.EKlaimSyncedAt == nil && c.EKlaimCoding == nil && c.IDRGEKlaimSyncedAt == nil {
			continue
		}
		out.TotalSyncedClaims++

		if c.IDRGUngroupableCode != nil && strings.TrimSpace(*c.IDRGUngroupableCode) != "" {
			code := strings.TrimSpace(*c.IDRGUngroupableCode)
			out.UngroupableTotal++
			ugCounts[code]++
		}

		for _, f := range c.EKlaimAuditFlags {
			switch strings.ToUpper(f.Severity) {
			case eklaim.AuditSeverityCritical:
				out.AuditFlagSummary.CriticalCount++
			case eklaim.AuditSeverityWarning:
				out.AuditFlagSummary.WarningCount++
			case eklaim.AuditSeverityInfo:
				out.AuditFlagSummary.InfoCount++
			}
			if f.Code == "AUDIT_TB_SITB" {
				out.AuditFlagSummary.TBUnvalidated++
			}
			if existing, ok := flagByCode[f.Code]; ok {
				existing.Count++
			} else {
				flagByCode[f.Code] = &AuditFlagCodeSummary{
					Code:     f.Code,
					Severity: f.Severity,
					Category: f.Category,
					Count:    1,
				}
			}
		}

		smfKey := strings.TrimSpace(c.SMFCode)
		if smfKey == "" {
			smfKey = "LAINNYA"
		}
		acc := bySMF[smfKey]
		ensureAcc := func() *smfAcc {
			if acc == nil {
				acc = &smfAcc{}
				bySMF[smfKey] = acc
			}
			return acc
		}

		if c.IDRGTopupTotalTarif > 0 {
			out.TopupKRISSummary.ClaimsWithTopup++
			out.TopupKRISSummary.TotalTopupTarif += c.IDRGTopupTotalTarif
			a := ensureAcc()
			a.claimsWithTopup++
			a.totalTopupTarif += c.IDRGTopupTotalTarif
		}
		if c.IDRGCostWeight != nil {
			if v, err := strconv.ParseFloat(*c.IDRGCostWeight, 64); err == nil {
				cwSum += v
				cwCnt++
				a := ensureAcc()
				a.cwSum += v
				a.cwCnt++
			}
		}
		if c.IDRGKRISCostWeight != nil {
			if v, err := strconv.ParseFloat(*c.IDRGKRISCostWeight, 64); err == nil {
				krisSum += v
				krisCnt++
				a := ensureAcc()
				a.krisSum += v
				a.krisCnt++
			}
		}
		if c.IDRGTotalCostWeight != nil {
			if v, err := strconv.ParseFloat(*c.IDRGTotalCostWeight, 64); err == nil {
				totalCWSum += v
				totalCWCnt++
			}
		}
	}

	out.UngroupablePareto = enrichUngroupablePareto(ugCounts)
	out.AuditFlagSummary.ByCode = sortAuditFlagCodes(flagByCode)
	out.TopupKRISSummary.AvgCostWeight = avgPtr(cwSum, cwCnt)
	out.TopupKRISSummary.AvgKRISCostWeight = avgPtr(krisSum, krisCnt)
	out.TopupKRISSummary.AvgTotalCostWeight = avgPtr(totalCWSum, totalCWCnt)

	for smfCode, a := range bySMF {
		out.TopupKRISSummary.BySMF = append(out.TopupKRISSummary.BySMF, TopupKRISBySMF{
			SMFCode:           smfCode,
			ClaimsWithTopup:   a.claimsWithTopup,
			TotalTopupTarif:   a.totalTopupTarif,
			AvgCostWeight:     avgPtr(a.cwSum, a.cwCnt),
			AvgKRISCostWeight: avgPtr(a.krisSum, a.krisCnt),
		})
	}
	sort.Slice(out.TopupKRISSummary.BySMF, func(i, j int) bool {
		if out.TopupKRISSummary.BySMF[i].TotalTopupTarif != out.TopupKRISSummary.BySMF[j].TotalTopupTarif {
			return out.TopupKRISSummary.BySMF[i].TotalTopupTarif > out.TopupKRISSummary.BySMF[j].TotalTopupTarif
		}
		return out.TopupKRISSummary.BySMF[i].SMFCode < out.TopupKRISSummary.BySMF[j].SMFCode
	})

	return out, nil
}

package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
)

// EKlaim510xClaimFilter carries query parameters for GET /api/v1/dashboard/eklaim-510x-claims.
type EKlaim510xClaimFilter struct {
	DashboardFilter
	AuditCode       string
	Severity        string
	UngroupableCode string
	Limit           int
	Offset          int
}

// EKlaim510xClaimItem is a strictly Zero-PII row in the E-Klaim 5.10.x audit drill-down queue.
type EKlaim510xClaimItem struct {
	NoSEP               string                     `json:"no_sep"`
	SMFCode             string                     `json:"smf_code"`
	JenisRawat          string                     `json:"jenis_rawat"`
	TglPulang           string                     `json:"tgl_pulang"`
	INACBGCode          string                     `json:"ina_cbg_code,omitempty"`
	IDRGCode            string                     `json:"idrg_code,omitempty"`
	IDRGUngroupableCode string                     `json:"idrg_ungroupable_code,omitempty"`
	TarifINACBG         int64                      `json:"tarif_inacbg"`
	TarifIDRGSimulasi   *int64                     `json:"tarif_idrg_simulasi,omitempty"`
	AuditFlags          []eklaim.ClinicalAuditFlag `json:"audit_flags"`
	UngroupableInfo     *eklaim.UngroupableInfo    `json:"ungroupable_info,omitempty"`
}

// EKlaim510xClaimList is the paginated Zero-PII response for GET /api/v1/dashboard/eklaim-510x-claims.
type EKlaim510xClaimList struct {
	Items  []EKlaim510xClaimItem `json:"items"`
	Total  int                   `json:"total"`
	Limit  int                   `json:"limit"`
	Offset int                   `json:"offset"`
}

func normalizeEKlaim510xClaimFilter(f EKlaim510xClaimFilter) EKlaim510xClaimFilter {
	f.AuditCode = strings.ToUpper(strings.TrimSpace(f.AuditCode))
	f.Severity = strings.ToUpper(strings.TrimSpace(f.Severity))
	f.UngroupableCode = strings.TrimSpace(f.UngroupableCode)
	if f.Limit <= 0 {
		f.Limit = 50
	} else if f.Limit > 200 {
		f.Limit = 200
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	return f
}

// QueryEKlaim510xClaims lists Zero-PII claims having E-Klaim 5.10.x audit flags or
// iDRG ungroupable codes, leveraging Migration 000023 indexes.
func (r *PostgresRepository) QueryEKlaim510xClaims(ctx context.Context, filter EKlaim510xClaimFilter) (EKlaim510xClaimList, error) {
	filter = normalizeEKlaim510xClaimFilter(filter)
	out := EKlaim510xClaimList{
		Items:  []EKlaim510xClaimItem{},
		Limit:  filter.Limit,
		Offset: filter.Offset,
	}

	where, args := buildClaimFilterClause(filter.DashboardFilter, "EXTRACT(YEAR FROM tgl_pulang)", "EXTRACT(MONTH FROM tgl_pulang)")
	nextIdx := len(args) + 1
	appendCond := func(cond string) {
		if where == "" {
			where = " WHERE " + cond
		} else {
			where += " AND " + cond
		}
	}

	appendCond("(idrg_ungroupable_code IS NOT NULL OR jsonb_array_length(eklaim_audit_flags) > 0)")

	if filter.UngroupableCode != "" {
		appendCond(fmt.Sprintf("idrg_ungroupable_code = $%d", nextIdx))
		args = append(args, filter.UngroupableCode)
		nextIdx++
	}
	if filter.AuditCode != "" {
		appendCond(fmt.Sprintf("eklaim_audit_flags @> jsonb_build_array(jsonb_build_object('code', $%d::text))", nextIdx))
		args = append(args, filter.AuditCode)
		nextIdx++
	}
	if filter.Severity != "" {
		appendCond(fmt.Sprintf("eklaim_audit_flags @> jsonb_build_array(jsonb_build_object('severity', $%d::text))", nextIdx))
		args = append(args, filter.Severity)
		nextIdx++
	}

	queryArgs := append(append([]any(nil), args...), filter.Limit, filter.Offset)
	q := fmt.Sprintf(`
		SELECT
			no_sep,
			COALESCE(smf_code, ''),
			COALESCE(jenis_rawat, ''),
			COALESCE(TO_CHAR(tgl_pulang, 'YYYY-MM-DD'), ''),
			COALESCE(ina_cbg_code, ''),
			COALESCE(idrg_code, ''),
			COALESCE(idrg_ungroupable_code, ''),
			COALESCE(tarif_inacbg, 0)::bigint,
			tarif_idrg_simulasi,
			eklaim_audit_flags,
			COUNT(*) OVER()::int AS total_count
		FROM claims
		%s
		ORDER BY tgl_pulang DESC NULLS LAST, no_sep DESC
		LIMIT $%d OFFSET $%d
	`, where, nextIdx, nextIdx+1)

	rows, err := r.pool.Query(ctx, q, queryArgs...)
	if err != nil {
		return out, err
	}
	defer rows.Close()

	for rows.Next() {
		var item EKlaim510xClaimItem
		var rawFlags []byte
		var totalCount int
		if err := rows.Scan(
			&item.NoSEP,
			&item.SMFCode,
			&item.JenisRawat,
			&item.TglPulang,
			&item.INACBGCode,
			&item.IDRGCode,
			&item.IDRGUngroupableCode,
			&item.TarifINACBG,
			&item.TarifIDRGSimulasi,
			&rawFlags,
			&totalCount,
		); err != nil {
			return out, err
		}
		out.Total = totalCount
		item.AuditFlags = []eklaim.ClinicalAuditFlag{}
		if len(rawFlags) > 0 {
			_ = json.Unmarshal(rawFlags, &item.AuditFlags)
			if item.AuditFlags == nil {
				item.AuditFlags = []eklaim.ClinicalAuditFlag{}
			}
		}
		if item.IDRGUngroupableCode != "" {
			if info, ok := eklaim.LookupIDRGUngroupable(item.IDRGUngroupableCode); ok {
				item.UngroupableInfo = &info
			}
		}
		out.Items = append(out.Items, item)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}

	// If offset exceeded total rows, fetch accurate total count.
	if len(out.Items) == 0 && filter.Offset > 0 {
		if err := r.pool.QueryRow(ctx, "SELECT COUNT(*)::int FROM claims"+where, args...).Scan(&out.Total); err != nil {
			return out, err
		}
	}

	return out, nil
}

// QueryEKlaim510xClaims computes the identical filtered, sorted, paginated Zero-PII audit queue from MemoryRepository.
func (r *MemoryRepository) QueryEKlaim510xClaims(_ context.Context, filter EKlaim510xClaimFilter) (EKlaim510xClaimList, error) {
	filter = normalizeEKlaim510xClaimFilter(filter)
	out := EKlaim510xClaimList{
		Items:  []EKlaim510xClaimItem{},
		Limit:  filter.Limit,
		Offset: filter.Offset,
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	type matched struct {
		claim *memClaim
		item  EKlaim510xClaimItem
	}
	var matches []matched

	for _, c := range r.claims {
		if !matchesClaimFilter(c, filter.DashboardFilter) {
			continue
		}
		ugCode := ""
		if c.IDRGUngroupableCode != nil {
			ugCode = strings.TrimSpace(*c.IDRGUngroupableCode)
		}
		if ugCode == "" && len(c.EKlaimAuditFlags) == 0 {
			continue
		}
		if filter.UngroupableCode != "" && ugCode != filter.UngroupableCode {
			continue
		}
		if filter.AuditCode != "" {
			found := false
			for _, f := range c.EKlaimAuditFlags {
				if strings.EqualFold(f.Code, filter.AuditCode) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		if filter.Severity != "" {
			found := false
			for _, f := range c.EKlaimAuditFlags {
				if strings.EqualFold(f.Severity, filter.Severity) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}

		flags := make([]eklaim.ClinicalAuditFlag, len(c.EKlaimAuditFlags))
		copy(flags, c.EKlaimAuditFlags)

		item := EKlaim510xClaimItem{
			NoSEP:               c.NoSEP,
			SMFCode:             c.SMFCode,
			JenisRawat:          c.JenisRawat,
			TglPulang:           c.TglPulang.Format("2006-01-02"),
			INACBGCode:          c.INACBGCode,
			IDRGCode:            c.IDRGCode,
			IDRGUngroupableCode: ugCode,
			TarifINACBG:         c.TarifINACBG,
			AuditFlags:          flags,
		}
		if c.TarifIDRGSimulasi != nil {
			t := *c.TarifIDRGSimulasi
			item.TarifIDRGSimulasi = &t
		}
		if ugCode != "" {
			if info, ok := eklaim.LookupIDRGUngroupable(ugCode); ok {
				item.UngroupableInfo = &info
			}
		}
		matches = append(matches, matched{claim: c, item: item})
	}

	sort.Slice(matches, func(i, j int) bool {
		if !matches[i].claim.TglPulang.Equal(matches[j].claim.TglPulang) {
			return matches[i].claim.TglPulang.After(matches[j].claim.TglPulang)
		}
		return matches[i].claim.NoSEP > matches[j].claim.NoSEP
	})

	out.Total = len(matches)
	if filter.Offset >= len(matches) {
		return out, nil
	}
	end := filter.Offset + filter.Limit
	if end > len(matches) {
		end = len(matches)
	}
	for _, m := range matches[filter.Offset:end] {
		out.Items = append(out.Items, m.item)
	}
	return out, nil
}

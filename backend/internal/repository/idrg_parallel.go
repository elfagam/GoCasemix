package repository

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/rsas/gocasemix/backend/internal/metrics"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
)

// Use one response as a unit so a new code cannot inherit old severity or tariff.
func verifiedEKlaimIDRG(res eklaim.EKlaimGroupingResult, enabled bool) IDRGGrouping {
	if !enabled || !res.IDRGFromEKlaim || res.IDRGCode == nil {
		return IDRGGrouping{}
	}
	code := truncateRunes(*res.IDRGCode, 32)
	if code == "" || res.Coding.IDRG.Ungroupable() || eklaim.InvalidIDRGCode(code) {
		return IDRGGrouping{}
	}
	grouping := IDRGGrouping{IDRGCode: code}
	if res.SeverityIDRG != nil {
		severity := strings.ToUpper(strings.TrimSpace(*res.SeverityIDRG))
		if _, valid := metrics.SeverityOrdinal(severity); valid {
			grouping.SeverityIDRG = severity
		}
	}
	if res.TarifIDRGSimulasi != nil && *res.TarifIDRGSimulasi > 0 {
		tariff := *res.TarifIDRGSimulasi
		grouping.TarifIDRGSimulasi = &tariff
	}
	return grouping
}

type eklaim510xColumns struct {
	CostWeight       *string
	KRISCostWeight   *string
	TotalCostWeight  *string
	TopupTotalTarif  *int64
	UngroupableCode  *string
	ClearUngroupable bool
	AuditFlags       []eklaim.ClinicalAuditFlag
	AuditFlagsJSON   []byte
}

func numericWeightPtr(raw string) *string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if _, err := strconv.ParseFloat(s, 64); err != nil {
		return nil
	}
	return &s
}

func extractEKlaim510xColumns(res eklaim.EKlaimGroupingResult, enableIDRG bool) (eklaim510xColumns, error) {
	var cols eklaim510xColumns
	grouping := verifiedEKlaimIDRG(res, enableIDRG)

	if idrg := res.Coding.IDRG; idrg != nil {
		cols.CostWeight = numericWeightPtr(idrg.CostWeight)
		cols.KRISCostWeight = numericWeightPtr(idrg.KRISCostWeight)
		cols.TotalCostWeight = numericWeightPtr(idrg.TotalCostWeight)
		if idrg.TopupTotalTariff != nil && *idrg.TopupTotalTariff >= 0 {
			v := *idrg.TopupTotalTariff
			cols.TopupTotalTarif = &v
		}
		if idrg.Ungroupable() || eklaim.InvalidIDRGCode(idrg.Code) {
			code := strings.TrimSpace(idrg.UngroupableReasonCode)
			if code == "" {
				code = strings.TrimSpace(idrg.Code)
			}
			if code != "" {
				truncated := truncateRunes(code, 16)
				cols.UngroupableCode = &truncated
			}
		} else if grouping.IDRGCode != "" || idrg.State == eklaim.GroupingAvailable {
			cols.ClearUngroupable = true
		}
	} else if grouping.IDRGCode != "" {
		cols.ClearUngroupable = true
	}

	if !res.Coding.Empty() || grouping.IDRGCode != "" {
		flags := res.Coding.AuditFlags
		if len(flags) == 0 {
			flags = eklaim.EvaluateClinicalAuditFlags(res)
		}
		if flags == nil {
			flags = []eklaim.ClinicalAuditFlag{}
		}
		cols.AuditFlags = flags
		raw, err := json.Marshal(flags)
		if err != nil {
			return cols, err
		}
		cols.AuditFlagsJSON = raw
	}

	return cols, nil
}

func applyEKlaim510xColumnsToMemClaim(claim *memClaim, cols eklaim510xColumns) {
	if cols.CostWeight != nil {
		v := *cols.CostWeight
		claim.IDRGCostWeight = &v
	}
	if cols.KRISCostWeight != nil {
		v := *cols.KRISCostWeight
		claim.IDRGKRISCostWeight = &v
	}
	if cols.TotalCostWeight != nil {
		v := *cols.TotalCostWeight
		claim.IDRGTotalCostWeight = &v
	}
	if cols.TopupTotalTarif != nil {
		claim.IDRGTopupTotalTarif = *cols.TopupTotalTarif
	}
	if cols.UngroupableCode != nil {
		v := *cols.UngroupableCode
		claim.IDRGUngroupableCode = &v
	} else if cols.ClearUngroupable {
		claim.IDRGUngroupableCode = nil
	}
	if cols.AuditFlagsJSON != nil {
		claim.EKlaimAuditFlags = append([]eklaim.ClinicalAuditFlag(nil), cols.AuditFlags...)
	}
}

func populateIDRGParallel510x(detail *IDRGParallelDetail, storedFlags []eklaim.ClinicalAuditFlag) {
	if detail == nil {
		return
	}
	if len(storedFlags) > 0 {
		detail.AuditFlags = append([]eklaim.ClinicalAuditFlag(nil), storedFlags...)
	} else if detail.Coding != nil && len(detail.Coding.AuditFlags) > 0 {
		detail.AuditFlags = append([]eklaim.ClinicalAuditFlag(nil), detail.Coding.AuditFlags...)
	}
	if detail.Coding != nil && detail.Coding.IDRG != nil && detail.Coding.IDRG.Ungroupable() {
		code := strings.TrimSpace(detail.Coding.IDRG.UngroupableReasonCode)
		if code == "" {
			code = strings.TrimSpace(detail.Coding.IDRG.Code)
		}
		if info, ok := eklaim.LookupIDRGUngroupable(code); ok {
			detail.UngroupableInfo = &info
		}
	}
}

// The JSON contains only code lists and grouper metadata. Merge by field so
// optional fields omitted on an older patch do not erase a previous read.
func marshalEKlaimCoding(snapshot eklaim.ClaimCoding) ([]byte, error) {
	if snapshot.Empty() {
		return nil, nil
	}
	return json.Marshal(snapshot)
}

func mergeEKlaimCoding(claim *memClaim, incoming eklaim.ClaimCoding, now time.Time) {
	if incoming.Empty() {
		return
	}
	if claim.EKlaimCoding == nil {
		claim.EKlaimCoding = &EKlaimCodingDetail{}
	}
	claim.EKlaimCoding = &EKlaimCodingDetail{
		ClaimCoding: claim.EKlaimCoding.ClaimCoding.Merge(incoming),
		ReadAt:      now,
	}
}

// SaveClaimIDRGFromEKlaim refreshes the case's code lists and sourced grouping
// without updating dispatch dates, finance or the manual parallel register.
func (r *PostgresRepository) SaveClaimIDRGFromEKlaim(ctx context.Context, res eklaim.EKlaimGroupingResult, smfScope string) error {
	grouping := verifiedEKlaimIDRG(res, true)
	coding, err := marshalEKlaimCoding(res.Coding)
	if err != nil {
		return err
	}
	if grouping.IDRGCode == "" && coding == nil {
		return ErrInvalidState
	}
	cols, err := extractEKlaim510xColumns(res, true)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE claims SET
		    idrg_code = COALESCE(NULLIF($3::varchar, ''), idrg_code),
		    severity_idrg = CASE WHEN $3 <> '' THEN NULLIF($4::varchar, '') ELSE severity_idrg END,
		    tarif_idrg_simulasi = CASE WHEN $3 <> '' THEN $5::bigint ELSE tarif_idrg_simulasi END,
		    idrg_eklaim_synced_at = CASE WHEN $3 <> '' THEN NOW() ELSE idrg_eklaim_synced_at END,
		    eklaim_coding = eklaim_coding || COALESCE($6::jsonb, '{}'::jsonb),
		    eklaim_coding_read_at = CASE WHEN $6::jsonb IS NOT NULL THEN NOW() ELSE eklaim_coding_read_at END,
		    idrg_cost_weight = COALESCE($7::numeric, idrg_cost_weight),
		    idrg_kris_cost_weight = COALESCE($8::numeric, idrg_kris_cost_weight),
		    idrg_total_cost_weight = COALESCE($9::numeric, idrg_total_cost_weight),
		    idrg_topup_total_tarif = COALESCE($10::bigint, idrg_topup_total_tarif),
		    idrg_ungroupable_code = CASE
		        WHEN $11::varchar IS NOT NULL THEN $11::varchar
		        WHEN $12::boolean THEN NULL
		        ELSE idrg_ungroupable_code
		    END,
		    eklaim_audit_flags = COALESCE($13::jsonb, eklaim_audit_flags),
		    updated_at = NOW()
		WHERE no_sep = $1 AND ($2 = '' OR smf_code = $2)
	`, res.NoSEP, smfScope, grouping.IDRGCode, grouping.SeverityIDRG, grouping.TarifIDRGSimulasi, coding,
		cols.CostWeight, cols.KRISCostWeight, cols.TotalCostWeight, cols.TopupTotalTarif,
		cols.UngroupableCode, cols.ClearUngroupable, cols.AuditFlagsJSON)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MemoryRepository) SaveClaimIDRGFromEKlaim(_ context.Context, res eklaim.EKlaimGroupingResult, smfScope string) error {
	grouping := verifiedEKlaimIDRG(res, true)
	if grouping.IDRGCode == "" && res.Coding.Empty() {
		return ErrInvalidState
	}
	cols, err := extractEKlaim510xColumns(res, true)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	claim := r.claims[res.NoSEP]
	if claim == nil || (smfScope != "" && claim.SMFCode != smfScope) {
		return ErrNotFound
	}
	now := time.Now().UTC()
	if grouping.IDRGCode != "" {
		claim.IDRGGrouping = grouping
		claim.IDRGEKlaimSyncedAt = &now
	}
	mergeEKlaimCoding(claim, res.Coding, now)
	applyEKlaim510xColumnsToMemClaim(claim, cols)
	return nil
}

// UpdateBPJSClaimStatus persists the optional read-only get_claim_status result.
func (r *PostgresRepository) UpdateBPJSClaimStatus(ctx context.Context, noSEP, status, smfScope string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE claims SET
		    bpjs_claim_status = NULLIF($3::varchar, ''),
		    bpjs_claim_status_synced_at = NOW(),
		    updated_at = NOW()
		WHERE no_sep = $1 AND ($2 = '' OR smf_code = $2)
	`, noSEP, smfScope, truncateRunes(strings.TrimSpace(status), 32))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MemoryRepository) UpdateBPJSClaimStatus(_ context.Context, noSEP, status, smfScope string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	claim := r.claims[noSEP]
	if claim == nil || (smfScope != "" && claim.SMFCode != smfScope) {
		return ErrNotFound
	}
	now := time.Now().UTC()
	claim.BPJSClaimStatus = truncateRunes(strings.TrimSpace(status), 32)
	claim.BPJSClaimStatusSyncedAt = &now
	return nil
}

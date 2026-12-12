package repository

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	D04BPJSRecorded  = "RECORDED"
	D04BPJSUnmatched = "UNMATCHED"
	d04PageSize      = 50
)

type D04DetailFilter struct {
	DashboardFilter
	NoSEP string
	BPJS  string
	Page  int
}

type D04ClaimDetail struct {
	NoSEP             string     `json:"no_sep"`
	TglPulang         time.Time  `json:"tgl_pulang"`
	JenisRawat        string     `json:"jenis_rawat"`
	SMFCode           string     `json:"smf_code"`
	StatusKlaim       string     `json:"status_klaim"`
	NilaiDisetujui    int64      `json:"nilai_disetujui"`
	TglVerifikasiBPJS *time.Time `json:"tgl_verifikasi_bpjs"`
	VKlaimSyncedAt    *time.Time `json:"vklaim_synced_at"`
}

type D04DetailPage struct {
	Items     []D04ClaimDetail `json:"items"`
	Recorded  int64            `json:"recorded"`
	Unmatched int64            `json:"unmatched"`
	Page      int              `json:"page"`
	PageSize  int              `json:"page_size"`
}

func (r *PostgresRepository) QueryD04ClaimDetails(ctx context.Context, filter D04DetailFilter) (D04DetailPage, error) {
	result := D04DetailPage{Items: []D04ClaimDetail{}, Page: filter.Page, PageSize: d04PageSize}
	where, args := buildClaimFilterClause(filter.DashboardFilter, "tahun_pulang", "bulan_pulang")
	if where == "" {
		where = " WHERE tgl_kirim_klaim IS NULL AND status_klaim = 'BELUM_KIRIM'"
	} else {
		where += " AND tgl_kirim_klaim IS NULL AND status_klaim = 'BELUM_KIRIM'"
	}
	if filter.NoSEP != "" {
		args = append(args, filter.NoSEP)
		where += fmt.Sprintf(" AND no_sep = $%d", len(args))
	}

	// Keep the counts and page on the same snapshot during a sync.
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FILTER (WHERE vklaim_synced_at IS NOT NULL),
			       COUNT(*) FILTER (WHERE vklaim_synced_at IS NULL)
			FROM claims`+where, args...).Scan(&result.Recorded, &result.Unmatched)
		if err != nil {
			return err
		}

		total := result.Recorded + result.Unmatched
		switch filter.BPJS {
		case D04BPJSRecorded:
			where += " AND vklaim_synced_at IS NOT NULL"
			total = result.Recorded
		case D04BPJSUnmatched:
			where += " AND vklaim_synced_at IS NULL"
			total = result.Unmatched
		}
		offset := int64(filter.Page-1) * d04PageSize
		if offset >= total {
			return nil
		}

		query := `
			SELECT no_sep, tgl_pulang, jenis_rawat, smf_code, status_klaim,
			       nilai_disetujui, tgl_verifikasi_bpjs, vklaim_synced_at
			FROM claims` + where + fmt.Sprintf(
			" ORDER BY tgl_pulang DESC, no_sep ASC LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
		args = append(args, d04PageSize, offset)
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var item D04ClaimDetail
			if err := rows.Scan(&item.NoSEP, &item.TglPulang, &item.JenisRawat, &item.SMFCode, &item.StatusKlaim,
				&item.NilaiDisetujui, &item.TglVerifikasiBPJS, &item.VKlaimSyncedAt); err != nil {
				return err
			}
			result.Items = append(result.Items, item)
		}
		return rows.Err()
	})
	return result, err
}

func (r *MemoryRepository) QueryD04ClaimDetails(_ context.Context, filter D04DetailFilter) (D04DetailPage, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := D04DetailPage{Items: []D04ClaimDetail{}, Page: filter.Page, PageSize: d04PageSize}
	var claims []*memClaim
	for _, c := range r.claims {
		if c.TglKirimKlaim != nil || c.StatusKlaim != "BELUM_KIRIM" || !matchesClaimFilter(c, filter.DashboardFilter) || (filter.NoSEP != "" && c.NoSEP != filter.NoSEP) {
			continue
		}
		bpjs := D04BPJSUnmatched
		if c.VKlaimSyncedAt != nil {
			bpjs = D04BPJSRecorded
			result.Recorded++
		} else {
			result.Unmatched++
		}
		if filter.BPJS == "" || filter.BPJS == bpjs {
			claims = append(claims, c)
		}
	}
	sort.Slice(claims, func(i, j int) bool {
		if claims[i].TglPulang.Equal(claims[j].TglPulang) {
			return claims[i].NoSEP < claims[j].NoSEP
		}
		return claims[i].TglPulang.After(claims[j].TglPulang)
	})

	offset := int64(filter.Page-1) * d04PageSize
	if offset >= int64(len(claims)) {
		return result, nil
	}
	for _, c := range claims[offset:min(offset+d04PageSize, int64(len(claims)))] {
		result.Items = append(result.Items, D04ClaimDetail{
			NoSEP: c.NoSEP, TglPulang: c.TglPulang, JenisRawat: c.JenisRawat, SMFCode: c.SMFCode,
			StatusKlaim: c.StatusKlaim, NilaiDisetujui: c.NilaiDisetujui,
			TglVerifikasiBPJS: c.TglVerifikasiBPJS, VKlaimSyncedAt: c.VKlaimSyncedAt,
		})
	}
	return result, nil
}

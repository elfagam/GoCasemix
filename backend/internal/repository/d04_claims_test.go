package repository

import (
	"testing"
	"time"
)

func TestQueryD04ClaimsFallsBackToBiayaRiilRSWhenTarifZero(t *testing.T) {
	ctx := t.Context()
	repo := NewMemoryRepository()
	discharge := time.Date(2025, time.March, 15, 0, 0, 0, 0, time.UTC)

	repo.claims["sep-unsent-zero-tarif"] = &memClaim{
		NoSEP:       "sep-unsent-zero-tarif",
		SMFCode:     "BEDAH",
		TglPulang:   discharge,
		StatusKlaim: "BELUM_KIRIM",
		TarifINACBG: 0,
		BiayaRiilRS: 12_500_000,
	}
	repo.claims["sep-unsent-with-tarif"] = &memClaim{
		NoSEP:       "sep-unsent-with-tarif",
		SMFCode:     "BEDAH",
		TglPulang:   discharge,
		StatusKlaim: "BELUM_KIRIM",
		TarifINACBG: 9_000_000,
		BiayaRiilRS: 11_000_000,
	}

	rows, err := repo.QueryD04Claims(ctx, DashboardFilter{Tahun: 2025})
	if err != nil {
		t.Fatalf("QueryD04Claims returned error: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}

	var total int64
	for _, r := range rows {
		total += r.TarifINACBG
	}
	want := int64(12_500_000 + 9_000_000)
	if total != want {
		t.Fatalf("expected total nominal %d, got %d (rows: %+v)", want, total, rows)
	}
}

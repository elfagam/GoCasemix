package eklaim

import (
	"context"
	"errors"
	"time"
)

// ErrClaimNotFound is returned when E-Klaim responds with metadata.code=400 and error_no=E2004.
var ErrClaimNotFound = errors.New("eklaim claim not found")

// EKlaimGroupingResult represents INA-CBG (and optional iDRG) grouping data from E-Klaim.
// Monetary values are int64 (whole IDR). iDRG fields are nullable when ENABLE_IDRG=false.
type EKlaimGroupingResult struct {
	NoSEP             string     `json:"no_sep"`
	KodeKoder         string     `json:"kode_koder"`
	KelompokKasus     string     `json:"kelompok_kasus"`
	INACBGCode        string     `json:"ina_cbg_code"`
	SeverityINACBG    string     `json:"severity_inacbg"`
	TarifINACBG       int64      `json:"tarif_inacbg"`
	TglKirimKlaim     *time.Time `json:"tgl_kirim_klaim,omitempty"`
	IDRGCode          *string    `json:"idrg_code,omitempty"`
	SeverityIDRG      *string    `json:"severity_idrg,omitempty"`
	TarifIDRGSimulasi *int64     `json:"tarif_idrg_simulasi,omitempty"`
}

// EKlaimProvider is the pluggable adapter contract for Worker B (live | mock).
type EKlaimProvider interface {
	GetClaimData(ctx context.Context, noSEP string) (*EKlaimGroupingResult, error)
	HealthCheck(ctx context.Context) error
}

// MockAdapter simulates E-Klaim INA-CBG grouping and optional iDRG output.
type MockAdapter struct {
	EnableIDRG bool
}

func NewMockAdapter(enableIDRG bool) *MockAdapter {
	return &MockAdapter{EnableIDRG: enableIDRG}
}

func (m *MockAdapter) GetClaimData(_ context.Context, noSEP string) (*EKlaimGroupingResult, error) {
	sent := time.Now().UTC().AddDate(0, 0, -1)
	res := &EKlaimGroupingResult{
		NoSEP:          noSEP,
		KodeKoder:      "KDR-01",
		KelompokKasus:  "Infeksi & Penyakit Dalam Kompleks",
		INACBGCode:     "A-4-10-II",
		SeverityINACBG: "II",
		TarifINACBG:    7850000,
		TglKirimKlaim:  &sent,
	}
	if m.EnableIDRG {
		idrgCode := "IDRG-A410-I"
		sev := "I"
		tarif := int64(7100000)
		res.IDRGCode = &idrgCode
		res.SeverityIDRG = &sev
		res.TarifIDRGSimulasi = &tarif
	}
	return res, nil
}

func (m *MockAdapter) HealthCheck(_ context.Context) error {
	return nil
}

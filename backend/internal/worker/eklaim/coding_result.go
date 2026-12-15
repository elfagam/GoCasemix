package eklaim

import "strings"

const (
	GroupingAvailable   = "AVAILABLE"
	GroupingUngroupable = "UNGROUPABLE"
)

// ClaimCoding contains the coded episode, grouper metadata, and Zero-PII clinical indicators
// returned by get_claim_data (E-Klaim Build 5.10.x).
type ClaimCoding struct {
	IDRGDiagnoses    *string             `json:"idrg_diagnoses,omitempty"`
	IDRGProcedures   *string             `json:"idrg_procedures,omitempty"`
	INACBGDiagnoses  *string             `json:"ina_cbg_diagnoses,omitempty"`
	INACBGProcedures *string             `json:"ina_cbg_procedures,omitempty"`
	IDRG             *GroupingSummary    `json:"idrg,omitempty"`
	INACBG           *GroupingSummary    `json:"ina_cbg,omitempty"`
	Clinical         *ClinicalIndicators `json:"clinical,omitempty"`
	AuditFlags       []ClinicalAuditFlag `json:"audit_flags,omitempty"`
}

// IDRGTopupItem represents a single E-Klaim 5.10.x iDRG top-up breakdown entry.
// Monetary Tariff is whole-IDR int64; CostWeight is a normalized decimal string.
type IDRGTopupItem struct {
	Code         string            `json:"code"`
	Description  string            `json:"description,omitempty"`
	Type         string            `json:"type,omitempty"`
	Qty          int               `json:"qty,omitempty"`
	CostWeight   string            `json:"cost_weight,omitempty"`
	Tariff       *int64            `json:"tariff,omitempty"`
	TopupOptions []IDRGTopupOption `json:"topup_options,omitempty"`
}

// IDRGTopupOption represents an option entry inside an E-Klaim 5.10.x iDRG top-up item.
type IDRGTopupOption struct {
	Code        string `json:"code"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type,omitempty"`
	CostWeight  string `json:"cost_weight,omitempty"`
	Tariff      *int64 `json:"tariff,omitempty"`
}

// GroupingSummary stores INA-CBG or iDRG grouper results with 5.10.x KRIS and top-up fields.
type GroupingSummary struct {
	Code                  string          `json:"code"`
	Description           string          `json:"description,omitempty"`
	State                 string          `json:"state"`
	UpstreamState         string          `json:"upstream_state,omitempty"`
	Version               string          `json:"version,omitempty"`
	Severity              string          `json:"severity,omitempty"`
	Tariff                *int64          `json:"tariff,omitempty"`
	CostWeight            string          `json:"cost_weight,omitempty"`
	TotalCostWeight       string          `json:"total_cost_weight,omitempty"`
	MDCNumber             string          `json:"mdc_number,omitempty"`
	MDCDescription        string          `json:"mdc_description,omitempty"`
	KRISCostWeight        string          `json:"kris_cost_weight,omitempty"`
	SubAcuteWeight        string          `json:"sub_acute_weight,omitempty"`
	ChronicWeight         string          `json:"chronic_weight,omitempty"`
	NBR                   string          `json:"nbr,omitempty"`
	Topups                []IDRGTopupItem `json:"topup,omitempty"`
	TopupTotalTariff      *int64          `json:"topup_total_tariff,omitempty"`
	UngroupableReasonCode string          `json:"ungroupable_reason_code,omitempty"`
}

// VentilatorSummary stores de-identified ventilator usage and duration in whole hours.
// Raw patient timestamps (start_dttm/stop_dttm) are strictly excluded.
type VentilatorSummary struct {
	UseInd        int `json:"use_ind"`
	DurationHours int `json:"duration_hours,omitempty"`
}

// APGARScore stores component APGAR scores (0-2 each) without any patient identity.
type APGARScore struct {
	Appearance  *int `json:"appearance,omitempty"`
	Pulse       *int `json:"pulse,omitempty"`
	Grimace     *int `json:"grimace,omitempty"`
	Activity    *int `json:"activity,omitempty"`
	Respiration *int `json:"respiration,omitempty"`
}

// APGARSummary stores 1-minute and 5-minute neonatal APGAR scores.
type APGARSummary struct {
	Menit1 *APGARScore `json:"menit_1,omitempty"`
	Menit5 *APGARScore `json:"menit_5,omitempty"`
}

// PersalinanSummary stores de-identified obstetric delivery & SHK indicators.
// Birth datetimes, baby names, and NIKs are strictly stripped.
type PersalinanSummary struct {
	UsiaKehamilan    *int   `json:"usia_kehamilan,omitempty"`
	Gravida          *int   `json:"gravida,omitempty"`
	Partus           *int   `json:"partus,omitempty"`
	Abortus          *int   `json:"abortus,omitempty"`
	OnsetKontraksi   string `json:"onset_kontraksi,omitempty"`
	DeliveryCount    int    `json:"delivery_count,omitempty"`
	SHKSpesimenAmbil string `json:"shk_spesimen_ambil,omitempty"`
	SHKLokasi        string `json:"shk_lokasi,omitempty"`
	SHKAlasan        string `json:"shk_alasan,omitempty"`
}

// TarifRSBreakdown stores the 18 hospital tariff components in whole-IDR int64 plus total.
type TarifRSBreakdown struct {
	ProsedurNonBedah int64 `json:"prosedur_non_bedah,omitempty"`
	ProsedurBedah    int64 `json:"prosedur_bedah,omitempty"`
	Konsultasi       int64 `json:"konsultasi,omitempty"`
	TenagaAhli       int64 `json:"tenaga_ahli,omitempty"`
	Keperawatan      int64 `json:"keperawatan,omitempty"`
	Penunjang        int64 `json:"penunjang,omitempty"`
	Radiologi        int64 `json:"radiologi,omitempty"`
	Laboratorium     int64 `json:"laboratorium,omitempty"`
	PelayananDarah   int64 `json:"pelayanan_darah,omitempty"`
	Rehabilitasi     int64 `json:"rehabilitasi,omitempty"`
	Kamar            int64 `json:"kamar,omitempty"`
	RawatIntensif    int64 `json:"rawat_intensif,omitempty"`
	Obat             int64 `json:"obat,omitempty"`
	ObatKronis       int64 `json:"obat_kronis,omitempty"`
	ObatKemoterapi   int64 `json:"obat_kemoterapi,omitempty"`
	Alkes            int64 `json:"alkes,omitempty"`
	BMHP             int64 `json:"bmhp,omitempty"`
	SewaAlat         int64 `json:"sewa_alat,omitempty"`
	TotalTarifRS     int64 `json:"total_tarif_rs,omitempty"`
}

// ClinicalIndicators holds strictly Zero-PII 5.10.x clinical indicators parsed from get_claim_data.
// Never contains patient name, NIK, RM, card number, address, phone, or birth date.
type ClinicalIndicators struct {
	AlteplaseInd          *int               `json:"alteplase_ind,omitempty"`
	KantongDarah          *int               `json:"kantong_darah,omitempty"`
	DializerSingleUse     *int               `json:"dializer_single_use,omitempty"`
	UpgradeClassInd       *int               `json:"upgrade_class_ind,omitempty"`
	UpgradeClassClass     string             `json:"upgrade_class_class,omitempty"`
	UpgradeClassPayor     string             `json:"upgrade_class_payor,omitempty"`
	KelasRawat            string             `json:"kelas_rawat,omitempty"`
	Ventilator            *VentilatorSummary `json:"ventilator,omitempty"`
	APGAR                 *APGARSummary      `json:"apgar,omitempty"`
	Persalinan            *PersalinanSummary `json:"persalinan,omitempty"`
	TarifRS               *TarifRSBreakdown  `json:"tarif_rs,omitempty"`
	SITBNoRegisterPresent bool               `json:"sitb_no_register_present,omitempty"`
	SITBValidated         bool               `json:"sitb_validated,omitempty"`
	UmurHari              *int               `json:"umur_hari,omitempty"`
}

// Empty reports whether ClinicalIndicators contains no populated indicators.
func (ci *ClinicalIndicators) Empty() bool {
	if ci == nil {
		return true
	}
	return ci.AlteplaseInd == nil &&
		ci.KantongDarah == nil &&
		ci.DializerSingleUse == nil &&
		ci.UpgradeClassInd == nil &&
		ci.UpgradeClassClass == "" &&
		ci.UpgradeClassPayor == "" &&
		ci.KelasRawat == "" &&
		ci.Ventilator == nil &&
		ci.APGAR == nil &&
		ci.Persalinan == nil &&
		ci.TarifRS == nil &&
		!ci.SITBNoRegisterPresent &&
		!ci.SITBValidated &&
		ci.UmurHari == nil
}

func (c ClaimCoding) Empty() bool {
	return c.IDRGDiagnoses == nil && c.IDRGProcedures == nil && c.INACBGDiagnoses == nil &&
		c.INACBGProcedures == nil && c.IDRG == nil && c.INACBG == nil &&
		c.Clinical.Empty() && len(c.AuditFlags) == 0
}

// Merge retains fields omitted in a partial response. A present empty code list clears it.
func (c ClaimCoding) Merge(next ClaimCoding) ClaimCoding {
	if next.IDRGDiagnoses != nil {
		c.IDRGDiagnoses = next.IDRGDiagnoses
	}
	if next.IDRGProcedures != nil {
		c.IDRGProcedures = next.IDRGProcedures
	}
	if next.INACBGDiagnoses != nil {
		c.INACBGDiagnoses = next.INACBGDiagnoses
	}
	if next.INACBGProcedures != nil {
		c.INACBGProcedures = next.INACBGProcedures
	}
	if next.IDRG != nil {
		c.IDRG = next.IDRG
	}
	if next.INACBG != nil {
		c.INACBG = next.INACBG
	}
	if next.Clinical != nil && !next.Clinical.Empty() {
		c.Clinical = next.Clinical
	}
	if len(next.AuditFlags) > 0 {
		c.AuditFlags = append([]ClinicalAuditFlag(nil), next.AuditFlags...)
	}
	return c
}

func (g *GroupingSummary) Ungroupable() bool {
	return g != nil && g.State == GroupingUngroupable
}

// Web Service 5.10.x denotes failures with a seven-digit iDRG 36 group
// or an INA-CBG X code. A legacy shorter numeric code is outside this rule.
func InvalidIDRGCode(code string) bool {
	return len(code) == 7 && strings.HasPrefix(code, "36") &&
		strings.IndexFunc(code, func(r rune) bool { return r < '0' || r > '9' }) == -1
}

func InvalidINACBGCode(code string) bool {
	return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(code)), "X")
}

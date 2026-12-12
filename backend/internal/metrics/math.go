package metrics

import (
	"fmt"
	"math"
)

const (
	StatusOnTarget  = "ON_TARGET"
	StatusOffTarget = "OFF_TARGET"
	StatusNoData    = "NO_DATA"

	SeverityOK       = "OK"
	SeverityWarning  = "WARNING"
	SeverityCritical = "CRITICAL"
)

// Narrative represents the deterministic "Jawaban Singkat" block for each dashboard tab.
type Narrative struct {
	Headline string   `json:"headline"`
	Bullets  []string `json:"bullets"`
	Severity string   `json:"severity"` // OK | WARNING | CRITICAL
}

// Targets holds configurable KPI thresholds loaded from system_settings.
type Targets struct {
	PendingRatioMaxPct       float64 // default 5.0
	CodingAccuracyMinPct     float64 // default 95.0
	Resume24hMinPct          float64 // default 90.0
	LongLOSThresholdDays     int     // default 10
	SLADPJPQueryHours        int     // default 48
	SLAPendingAdminKodingDay int     // default 3 business days
	SLAPendingMedisDay       int     // default 5 business days
	SLADPJPTealahPendingDay  int     // default 2 business days
	D04GreenMaxDays          int     // default 30
	D04YellowMaxDays         int     // default 60
	D04OrangeMaxDays         int     // default 120
	D04RedMaxDays            int     // default 180
	PaymentDueDaysAfterBA    int     // default 15 calendar days
	EarlyWarningDays         int     // default 14 calendar days
}

// DefaultTargets returns the locked RSAS KPI targets from erd_postgres.md Section 3.
func DefaultTargets() Targets {
	return Targets{
		PendingRatioMaxPct:       5.0,
		CodingAccuracyMinPct:     95.0,
		Resume24hMinPct:          90.0,
		LongLOSThresholdDays:     10,
		SLADPJPQueryHours:        48,
		SLAPendingAdminKodingDay: 3,
		SLAPendingMedisDay:       5,
		SLADPJPTealahPendingDay:  2,
		D04GreenMaxDays:          30,
		D04YellowMaxDays:         60,
		D04OrangeMaxDays:         120,
		D04RedMaxDays:            180,
		PaymentDueDaysAfterBA:    15,
		EarlyWarningDays:         14,
	}
}

const roundHalfUpEps = 1e-9

// RoundHalfUp2 rounds a floating-point ratio/average to 2 decimal places using Half-Up (half away from zero).
func RoundHalfUp2(val float64) float64 {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0
	}
	scaled := math.Abs(val)*100.0 + 0.5 + roundHalfUpEps
	rounded := math.Floor(scaled) / 100.0
	if rounded == 0 {
		return 0
	}
	if val < 0 {
		return -rounded
	}
	return rounded
}

// SafeDivPct computes (num * 100) / den rounded Half-Up to 2 decimals.
// Returns nil when den == 0 (never NaN, +Inf, or panic).
func SafeDivPct(num, den int64) *float64 {
	if den == 0 {
		return nil
	}
	v := RoundHalfUp2((float64(num) * 100.0) / float64(den))
	return &v
}

// SafeDivAvg computes num / den rounded Half-Up to 2 decimals.
// Returns nil when den == 0.
func SafeDivAvg(num, den int64) *float64 {
	if den == 0 {
		return nil
	}
	v := RoundHalfUp2(float64(num) / float64(den))
	return &v
}

// SafeDivFloat computes num / den rounded Half-Up to 2 decimals for non-monetary float sums (e.g. hours).
// Returns nil when den == 0.
func SafeDivFloat(num float64, den int64) *float64 {
	if den == 0 {
		return nil
	}
	v := RoundHalfUp2(num / float64(den))
	return &v
}

// SafeDivInt64 computes num / den rounded Half-Up to nearest int64 rupiah.
// Returns nil when den == 0.
func SafeDivInt64(num, den int64) *int64 {
	if den == 0 {
		return nil
	}
	q := float64(num) / float64(den)
	var rounded int64
	if q >= 0 {
		rounded = int64(math.Floor(q + 0.5))
	} else {
		rounded = -int64(math.Floor(-q + 0.5))
	}
	return &rounded
}

// FormatIDR formats an int64 rupiah value in Indonesian Rp notation (e.g., Rp 10.000.000).
func FormatIDR(amount int64) string {
	neg := amount < 0
	if neg {
		amount = -amount
	}
	s := fmt.Sprintf("%d", amount)
	n := len(s)
	if n <= 3 {
		if neg {
			return "-Rp " + s
		}
		return "Rp " + s
	}
	var out []byte
	rem := n % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
		out = append(out, '.')
	}
	for i := rem; i < n; i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < n {
			out = append(out, '.')
		}
	}
	if neg {
		return "-Rp " + string(out)
	}
	return "Rp " + string(out)
}

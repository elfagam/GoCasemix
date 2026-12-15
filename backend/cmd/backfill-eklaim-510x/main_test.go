package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rsas/gocasemix/backend/internal/crypto"
	"github.com/rsas/gocasemix/backend/internal/worker/eklaim"
)

type stubProvider struct {
	fn func(noSEP string) (*eklaim.EKlaimGroupingResult, error)
}

func (s *stubProvider) GetClaimData(_ context.Context, noSEP string) (*eklaim.EKlaimGroupingResult, error) {
	return s.fn(noSEP)
}
func (s *stubProvider) HealthCheck(_ context.Context) error { return nil }

type stubStore struct {
	updated []string
	err     error
}

func (s *stubStore) UpdateClaimFromEKlaim(_ context.Context, res eklaim.EKlaimGroupingResult, _ bool) error {
	if s.err != nil {
		return s.err
	}
	s.updated = append(s.updated, res.NoSEP)
	return nil
}

func TestValidateOptions(t *testing.T) {
	if err := validateOptions(options{Year: 2026, Month: 12, Limit: 100, RateMS: 200}); err != nil {
		t.Fatalf("valid options failed: %v", err)
	}
	if err := validateOptions(options{Year: 1999}); err == nil {
		t.Error("expected error for invalid year")
	}
	if err := validateOptions(options{Year: 2026, Month: 13}); err == nil {
		t.Error("expected error for invalid month")
	}
	if err := validateOptions(options{Year: 2026, Limit: -1}); err == nil {
		t.Error("expected error for negative limit")
	}
	if err := validateOptions(options{Year: 2026, RateMS: -5}); err == nil {
		t.Error("expected error for negative rate-ms")
	}
}

func TestBuildLocalBackfillResultEvaluatesAuditFlags(t *testing.T) {
	diagTB := "A16.2"
	coding := eklaim.ClaimCoding{
		IDRGDiagnoses: &diagTB,
		IDRG: &eklaim.GroupingSummary{
			Code:                  "3615229",
			State:                 eklaim.GroupingUngroupable,
			UngroupableReasonCode: "3615229",
		},
	}
	res := buildLocalBackfillResult("SEP-LOCAL-1", "A-4-10-II", coding)
	if res.IDRGFromEKlaim || res.IDRGCode != nil {
		t.Fatalf("ungroupable IDRG must not set IDRGFromEKlaim: %+v", res)
	}
	if len(res.Coding.AuditFlags) < 2 {
		t.Fatalf("expected AUDIT_TB_SITB + AUDIT_IDRG_UNGROUPABLE flags, got %+v", res.Coding.AuditFlags)
	}

	tarif := int64(8500000)
	validCoding := eklaim.ClaimCoding{
		IDRG: &eklaim.GroupingSummary{
			Code:       "04102",
			State:      eklaim.GroupingAvailable,
			Severity:   "II",
			Tariff:     &tarif,
			CostWeight: "1.2500",
		},
	}
	res2 := buildLocalBackfillResult("SEP-LOCAL-2", "I-4-10-II", validCoding)
	if !res2.IDRGFromEKlaim || res2.IDRGCode == nil || *res2.IDRGCode != "04102" || res2.TarifIDRGSimulasi == nil || *res2.TarifIDRGSimulasi != 8500000 {
		t.Fatalf("expected valid local iDRG fields populated, got %+v", res2)
	}
}

func TestProcessLiveSEPsFailFastAndCounters(t *testing.T) {
	prov := &stubProvider{
		fn: func(noSEP string) (*eklaim.EKlaimGroupingResult, error) {
			switch noSEP {
			case "SEP-OK":
				return &eklaim.EKlaimGroupingResult{NoSEP: noSEP, TarifINACBG: 5000000}, nil
			case "SEP-E2004":
				return nil, eklaim.ClassifyWSError(400, "E2004", "Not found")
			case "SEP-E2003":
				return nil, eklaim.ClassifyWSError(400, "E2003", "Auth rejected")
			case "SEP-TRANSIENT":
				return nil, eklaim.ClassifyHTTPStatusError(503)
			default:
				return nil, nil
			}
		},
	}
	store := &stubStore{}
	stats, err := processLiveSEPs(
		context.Background(),
		[]string{"SEP-OK", "SEP-E2004", "SEP-E2003", "SEP-TRANSIENT"},
		prov, store, true, time.Millisecond,
	)
	if err != nil {
		t.Fatalf("processLiveSEPs should continue on non-crypto errors, got: %v", err)
	}
	if stats.Processed != 4 || stats.Updated != 1 || stats.NotFound != 1 || stats.NonRetryable != 1 || stats.Errors != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if len(store.updated) != 1 || store.updated[0] != "SEP-OK" {
		t.Fatalf("unexpected store updates: %v", store.updated)
	}

	// Crypto auth error MUST abort immediately
	cryptoProv := &stubProvider{
		fn: func(_ string) (*eklaim.EKlaimGroupingResult, error) {
			return nil, crypto.ErrCryptoAuth
		},
	}
	stats2, err := processLiveSEPs(context.Background(), []string{"SEP-1", "SEP-2"}, cryptoProv, store, true, 0)
	if !errors.Is(err, crypto.ErrCryptoAuth) {
		t.Fatalf("expected crypto.ErrCryptoAuth abort, got %v", err)
	}
	if stats2.Processed != 1 {
		t.Fatalf("expected immediate abort on first SEP, got processed=%d", stats2.Processed)
	}
}

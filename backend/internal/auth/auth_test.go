package auth

import (
	"strings"
	"testing"
	"time"
)

func TestHashAndVerifyPassword_Argon2id(t *testing.T) {
	hash, err := HashPassword("RSAS-Casemix-2027!")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Fatalf("unexpected PHC prefix: %s", hash)
	}

	ok, err := VerifyPassword("RSAS-Casemix-2027!", hash)
	if err != nil {
		t.Fatalf("VerifyPassword returned error: %v", err)
	}
	if !ok {
		t.Fatal("expected password to verify true")
	}

	ok, err = VerifyPassword("wrong-password", hash)
	if err != nil {
		t.Fatalf("VerifyPassword wrong password error: %v", err)
	}
	if ok {
		t.Fatal("expected wrong password to fail verification")
	}

	// Ensure two hashes of the same password use different salts.
	hash2, err := HashPassword("RSAS-Casemix-2027!")
	if err != nil {
		t.Fatalf("second HashPassword failed: %v", err)
	}
	if hash == hash2 {
		t.Fatal("expected unique salts per HashPassword call")
	}

	if _, err := HashPassword(""); err != ErrPasswordEmpty {
		t.Fatalf("expected ErrPasswordEmpty, got %v", err)
	}
	if _, err := VerifyPassword("abc", "$bcrypt$invalid"); err != ErrInvalidHashFormat {
		t.Fatalf("expected ErrInvalidHashFormat, got %v", err)
	}
}

func TestTokenManager_GenerateAndParse(t *testing.T) {
	tm, err := NewTokenManager("super-secret-jwt-key-for-rsas-casemix-2027", 15*time.Minute, 7*24*time.Hour, false)
	if err != nil {
		t.Fatalf("NewTokenManager failed: %v", err)
	}

	smf := "PENYAKIT_DALAM"
	user := AuthUser{
		UserID:   42,
		Username: "ketua_pd",
		FullName: "dr. Ketua PD",
		Role:     RoleKetuaSMF,
		SMFCode:  &smf,
	}

	tok, exp, err := tm.GenerateAccessToken(user)
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}
	if exp.Before(time.Now().UTC()) {
		t.Fatal("expected future expiration")
	}

	parsed, err := tm.ParseAccessToken(tok)
	if err != nil {
		t.Fatalf("ParseAccessToken failed: %v", err)
	}
	if parsed.UserID != user.UserID || parsed.Role != RoleKetuaSMF || parsed.SMFCode == nil || *parsed.SMFCode != smf {
		t.Fatalf("parsed user mismatch: %+v", parsed)
	}

	// Tampered token must fail
	if _, err := tm.ParseAccessToken(tok + "x"); err != ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for tampered token, got %v", err)
	}

	// Expired token must fail
	tm.nowFn = func() time.Time { return time.Now().UTC().Add(30 * time.Minute) }
	if _, err := tm.ParseAccessToken(tok); err != ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for expired token, got %v", err)
	}
}

func TestRBAC_MatrixAndSMFIsolation(t *testing.T) {
	// Sync trigger is ADMIN_IT only
	if !HasPermission(RoleAdminIT, PermSyncTrigger) {
		t.Fatal("ADMIN_IT must have PermSyncTrigger")
	}
	for _, role := range []string{RoleDireksi, RoleKepalaPenjaminan, RoleKetuaSMF, RoleKoder, RoleKeuangan, RoleVerifikator, RoleSPI} {
		if HasPermission(role, PermSyncTrigger) {
			t.Fatalf("role %s must NOT have PermSyncTrigger", role)
		}
	}

	// KEUANGAN must not have PermDashboardDocumentation
	if HasPermission(RoleKeuangan, PermDashboardDocumentation) {
		t.Fatal("KEUANGAN must not access documentation dashboard")
	}
	// KEUANGAN must have PermDashboardCostAnalysis & PermDashboardSummary
	if !HasPermission(RoleKeuangan, PermDashboardCostAnalysis) || !HasPermission(RoleKeuangan, PermDashboardSummary) {
		t.Fatal("KEUANGAN must access summary and cost-analysis dashboards")
	}

	// KETUA_SMF row-level isolation
	smfPD := "PENYAKIT_DALAM"
	ketua := &AuthUser{UserID: 10, Role: RoleKetuaSMF, SMFCode: &smfPD}

	// Empty request -> forced to assigned SMF
	scope, err := EnforceSMFScope(ketua, "")
	if err != nil || scope != "PENYAKIT_DALAM" {
		t.Fatalf("expected forced PENYAKIT_DALAM, got %q err=%v", scope, err)
	}

	// Same SMF -> allowed
	scope, err = EnforceSMFScope(ketua, "PENYAKIT_DALAM")
	if err != nil || scope != "PENYAKIT_DALAM" {
		t.Fatalf("expected allowed PENYAKIT_DALAM, got %q err=%v", scope, err)
	}

	// Another SMF -> 403 ErrSMFForbidden
	if _, err := EnforceSMFScope(ketua, "BEDAH"); err != ErrSMFForbidden {
		t.Fatalf("expected ErrSMFForbidden when KETUA_SMF queries BEDAH, got %v", err)
	}

	// Missing SMFCode on KETUA_SMF -> ErrSMFMissing
	brokenKetua := &AuthUser{UserID: 11, Role: RoleKetuaSMF}
	if _, err := EnforceSMFScope(brokenKetua, ""); err != ErrSMFMissing {
		t.Fatalf("expected ErrSMFMissing, got %v", err)
	}

	// DIREKSI can query any SMF freely
	direksi := &AuthUser{UserID: 1, Role: RoleDireksi}
	scope, err = EnforceSMFScope(direksi, "BEDAH")
	if err != nil || scope != "BEDAH" {
		t.Fatalf("expected DIREKSI to query BEDAH, got %q err=%v", scope, err)
	}
}

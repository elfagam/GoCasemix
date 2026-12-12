package auth

import (
	"errors"
	"strings"
)

// Standard RSAS Roles per Master PRD Section 4.3 & Wave 1 Governance.
const (
	RoleAdminIT          = "ADMIN_IT"
	RoleDireksi          = "DIREKSI"
	RoleKepalaPenjaminan = "KEPALA_PENJAMINAN"
	RoleKetuaSMF         = "KETUA_SMF"
	RoleKoder            = "KODER"
	RoleVerifikator      = "VERIFIKATOR"
	RoleKeuangan         = "KEUANGAN"
	RoleSPI              = "SPI"
)

// Permission identifiers mapped to the RBAC matrix.
type Permission string

const (
	PermDashboardSummary       Permission = "dashboard:summary"       // D01, D02
	PermDashboardPendingAging  Permission = "dashboard:pending_aging" // D03, D04
	PermDashboardClaimAudit    Permission = "dashboard:claim_audit"   // D04 SEP details
	PermDashboardCodingIDRG    Permission = "dashboard:coding_idrg"   // D05-D07
	PermDashboardDocumentation Permission = "dashboard:documentation" // D08, D12
	PermDashboardCostAnalysis  Permission = "dashboard:cost_analysis" // D09, D11
	PermDashboardReconcile     Permission = "dashboard:reconcile"     // D10
	PermDashboardAuditSDM      Permission = "dashboard:audit_sdm"     // D13, D14
	PermSettingsRead           Permission = "settings:read"
	PermSettingsWrite          Permission = "settings:write"
	PermSyncStatusRead         Permission = "sync:status"
	PermSyncTrigger            Permission = "sync:trigger"
	PermAuditLogsRead          Permission = "audit_logs:read"
	PermUsersManage            Permission = "users:manage"
)

var (
	ErrSMFMissing   = errors.New("KETUA_SMF user is missing assigned smf_code")
	ErrSMFForbidden = errors.New("KETUA_SMF is not allowed to access another SMF scope")
)

var rolePermissions = map[string]map[Permission]bool{
	RoleAdminIT: {
		PermDashboardSummary:       true,
		PermDashboardPendingAging:  true,
		PermDashboardClaimAudit:    true,
		PermDashboardCodingIDRG:    true,
		PermDashboardDocumentation: true,
		PermDashboardCostAnalysis:  true,
		PermDashboardReconcile:     true,
		PermDashboardAuditSDM:      true,
		PermSettingsRead:           true,
		PermSettingsWrite:          true,
		PermSyncStatusRead:         true,
		PermSyncTrigger:            true,
		PermAuditLogsRead:          true,
		PermUsersManage:            true,
	},
	RoleDireksi: {
		PermDashboardSummary:       true,
		PermDashboardPendingAging:  true,
		PermDashboardClaimAudit:    true,
		PermDashboardCodingIDRG:    true,
		PermDashboardDocumentation: true,
		PermDashboardCostAnalysis:  true,
		PermDashboardReconcile:     true,
		PermDashboardAuditSDM:      true,
		PermSettingsRead:           true,
		PermSyncStatusRead:         true,
		PermAuditLogsRead:          true,
	},
	RoleKepalaPenjaminan: {
		PermDashboardSummary:       true,
		PermDashboardPendingAging:  true,
		PermDashboardClaimAudit:    true,
		PermDashboardCodingIDRG:    true,
		PermDashboardDocumentation: true,
		PermDashboardCostAnalysis:  true,
		PermDashboardReconcile:     true,
		PermDashboardAuditSDM:      true,
		PermSettingsRead:           true,
		PermSettingsWrite:          true,
		PermSyncStatusRead:         true,
		PermAuditLogsRead:          true,
	},
	RoleKetuaSMF: {
		PermDashboardSummary:       true,
		PermDashboardPendingAging:  true,
		PermDashboardCodingIDRG:    true,
		PermDashboardDocumentation: true,
		PermDashboardCostAnalysis:  true,
		PermSettingsRead:           true,
	},
	RoleKoder: {
		PermDashboardSummary:       true,
		PermDashboardPendingAging:  true,
		PermDashboardCodingIDRG:    true,
		PermDashboardDocumentation: true,
		PermDashboardCostAnalysis:  true,
		PermDashboardAuditSDM:      true, // D14 own workload
		PermSettingsRead:           true,
	},
	RoleVerifikator: {
		PermDashboardSummary:       true,
		PermDashboardPendingAging:  true,
		PermDashboardCodingIDRG:    true,
		PermDashboardDocumentation: true,
		PermDashboardCostAnalysis:  true,
		PermDashboardReconcile:     true,
		PermDashboardAuditSDM:      true,
		PermSettingsRead:           true,
	},
	RoleKeuangan: {
		PermDashboardSummary:      true,
		PermDashboardPendingAging: true,
		PermDashboardClaimAudit:   true,
		PermDashboardCostAnalysis: true,
		PermDashboardReconcile:    true,
		PermSettingsRead:          true,
	},
	RoleSPI: {
		PermDashboardSummary:       true,
		PermDashboardPendingAging:  true,
		PermDashboardClaimAudit:    true,
		PermDashboardCodingIDRG:    true,
		PermDashboardDocumentation: true,
		PermDashboardCostAnalysis:  true,
		PermDashboardReconcile:     true,
		PermDashboardAuditSDM:      true,
		PermSettingsRead:           true,
		PermSyncStatusRead:         true,
		PermAuditLogsRead:          true,
	},
}

// IsValidRole returns true if role is a recognized RSAS Casemix role.
func IsValidRole(role string) bool {
	_, ok := rolePermissions[role]
	return ok
}

// HasPermission checks whether role holds the requested permission.
func HasPermission(role string, perm Permission) bool {
	perms, ok := rolePermissions[role]
	if !ok {
		return false
	}
	return perms[perm]
}

// PermissionsForRole returns a sorted-ish slice of permission strings for UI feature gating.
func PermissionsForRole(role string) []string {
	perms, ok := rolePermissions[role]
	if !ok {
		return nil
	}
	out := make([]string, 0, len(perms))
	for p, allowed := range perms {
		if allowed {
			out = append(out, string(p))
		}
	}
	return out
}

// EnforceSMFScope enforces row-level SMF isolation per Master PRD Section 4.4.
// For KETUA_SMF:
//   - User MUST have a non-empty SMFCode.
//   - If requestedSMF is empty, returns user's SMFCode.
//   - If requestedSMF differs from user's SMFCode, returns ErrSMFForbidden (403).
//
// For all other roles, returns requestedSMF (trimmed) unchanged.
func EnforceSMFScope(user *AuthUser, requestedSMF string) (string, error) {
	req := strings.TrimSpace(requestedSMF)
	if user == nil {
		return req, nil
	}
	if user.Role != RoleKetuaSMF {
		return req, nil
	}
	if user.SMFCode == nil || strings.TrimSpace(*user.SMFCode) == "" {
		return "", ErrSMFMissing
	}
	assigned := strings.TrimSpace(*user.SMFCode)
	if req != "" && !strings.EqualFold(req, assigned) {
		return "", ErrSMFForbidden
	}
	return assigned, nil
}

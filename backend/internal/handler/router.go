package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/rsas/gocasemix/backend/internal/auth"
	"github.com/rsas/gocasemix/backend/internal/coding"
	"github.com/rsas/gocasemix/backend/internal/config"
	"github.com/rsas/gocasemix/backend/internal/db"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/worker"
	"github.com/rsas/gocasemix/backend/internal/worker/simrs"
)

// RouterDeps bundles all dependencies for constructing the Wave 1 HTTP router.
type RouterDeps struct {
	Config              config.Config
	Pool                *db.Pool
	Repo                repository.Repository
	Tokens              *auth.TokenManager
	Engine              *worker.Engine
	RIChecklistEvidence simrs.RIChecklistEvidenceProvider
	RIChecklistResume   simrs.RIChecklistResumeProvider
	DPJPInboxSource     simrs.DPJPInboxSource
}

// NewRouter wires all Wave 1 REST endpoints with CORS, CSRF, Auth, RBAC, and SMF isolation.
func NewRouter(deps RouterDeps) http.Handler {
	mux := http.NewServeMux()

	authH := NewAuthHandler(deps.Repo, deps.Tokens, deps.Config.EnableIDRG)
	usersH := NewUsersHandler(deps.Repo, deps.Config.EnableIDRG)
	dashH := NewDashboardHandler(deps.Repo, deps.Config.EnableIDRG)
	opH := NewOperationalHandler(deps.Repo, deps.Engine, deps.Config.EnableIDRG, deps.Config.EKlaimAdapterMode == "live")
	opH.enableEKlaimClaimStatus = deps.Config.EnableEKlaimClaimStatus
	selfAuditH := NewSelfAuditHandler(deps.Repo, deps.Config.EnableIDRG)
	riChecklistH := NewRIChecklistHandler(deps.Repo, deps.Config.EnableIDRG, deps.RIChecklistEvidence, deps.RIChecklistResume)
	reconH := NewReconciliationHandler(deps.Repo, deps.Config.EnableIDRG)
	auditHRH := NewAuditHRHandler(deps.Repo, deps.Config.EnableIDRG)
	exportH := NewExportHandler(deps.Repo)
	settingsH := NewSettingsHandler(deps.Repo, deps.Engine, deps.Config.EnableIDRG)
	syncH := NewSyncHandler(deps.Repo, deps.Engine, deps.Config.EnableIDRG)

	// Health endpoints (public)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		dbStatus := "in_memory_fallback"
		httpStatus := http.StatusOK
		if deps.Pool != nil {
			if err := deps.Pool.HealthCheck(r.Context()); err != nil {
				dbStatus = "unreachable"
				httpStatus = http.StatusServiceUnavailable
			} else {
				dbStatus = "ok"
			}
		}
		status := "ok"
		if httpStatus != http.StatusOK {
			status = "degraded"
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(httpStatus)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":      status,
			"service":     "casemix-api",
			"env":         deps.Config.AppEnv,
			"enable_idrg": deps.Config.EnableIDRG,
			"db_status":   dbStatus,
			"timestamp":   time.Now().UTC(),
		})
	})

	// Auth endpoints
	authMW := middleware.Authenticate(deps.Tokens)
	mux.HandleFunc("POST /api/v1/auth/login", authH.Login)
	mux.HandleFunc("POST /api/v1/auth/refresh", authH.Refresh)
	mux.Handle("POST /api/v1/auth/logout", authMW(http.HandlerFunc(authH.Logout)))
	mux.Handle("GET /api/v1/auth/me", authMW(http.HandlerFunc(authH.Me)))
	mux.Handle("POST /api/v1/auth/change-password", authMW(http.HandlerFunc(authH.ChangePassword)))

	// User Management endpoints (ADMIN_IT only via PermUsersManage)
	usersManageMW := middleware.RequirePermission(auth.PermUsersManage)
	mux.Handle("GET /api/v1/users", authMW(usersManageMW(http.HandlerFunc(usersH.ListUsers))))
	mux.Handle("POST /api/v1/users", authMW(usersManageMW(http.HandlerFunc(usersH.CreateUser))))
	mux.Handle("PATCH /api/v1/users/{id}", authMW(usersManageMW(http.HandlerFunc(usersH.UpdateUser))))
	mux.Handle("POST /api/v1/users/{id}/reset-password", authMW(usersManageMW(http.HandlerFunc(usersH.ResetPassword))))

	// Wave 1 Dashboard endpoints (Auth + RBAC + SMF Isolation)
	smfMW := middleware.EnforceSMFIsolation()
	mux.Handle("GET /api/v1/dashboard/summary",
		authMW(middleware.RequirePermission(auth.PermDashboardSummary)(smfMW(http.HandlerFunc(dashH.Summary)))),
	)
	mux.Handle("GET /api/v1/dashboard/eklaim-510x-summary",
		authMW(middleware.RequirePermission(auth.PermDashboardSummary)(smfMW(http.HandlerFunc(dashH.EKlaim510xSummary)))),
	)
	mux.Handle("GET /api/v1/dashboard/eklaim-510x-claims",
		authMW(middleware.RequirePermission(auth.PermDashboardSummary)(smfMW(http.HandlerFunc(dashH.EKlaim510xClaims)))),
	)
	mux.Handle("GET /api/v1/dashboard/cost-analysis",
		authMW(middleware.RequirePermission(auth.PermDashboardCostAnalysis)(smfMW(http.HandlerFunc(dashH.CostAnalysis)))),
	)
	mux.Handle("GET /api/v1/dashboard/cost-analysis/claims",
		authMW(middleware.RequirePermission(auth.PermDashboardCostAnalysis)(
			middleware.RequirePermission(auth.PermDashboardClaimAudit)(smfMW(http.HandlerFunc(dashH.CostClaimDetails))))),
	)
	mux.Handle("GET /api/v1/dashboard/documentation",
		authMW(middleware.RequirePermission(auth.PermDashboardDocumentation)(smfMW(http.HandlerFunc(dashH.Documentation)))),
	)

	// Wave 2 Dashboard endpoints (Auth + RBAC + SMF Isolation)
	mux.Handle("GET /api/v1/dashboard/pending-aging",
		authMW(middleware.RequirePermission(auth.PermDashboardPendingAging)(smfMW(http.HandlerFunc(dashH.PendingAging)))),
	)
	mux.Handle("GET /api/v1/dashboard/pending-aging/claims",
		authMW(middleware.RequirePermission(auth.PermDashboardClaimAudit)(smfMW(http.HandlerFunc(dashH.PendingAgingClaimDetails)))),
	)
	mux.Handle("GET /api/v1/dashboard/pending-aging/snapshot",
		authMW(middleware.RequirePermission(auth.PermDashboardPendingAging)(smfMW(http.HandlerFunc(dashH.D04Snapshot)))),
	)
	mux.Handle("POST /api/v1/dashboard/pending-aging/snapshot",
		authMW(middleware.RequireRoles(auth.RoleAdminIT, auth.RoleKepalaPenjaminan)(smfMW(http.HandlerFunc(dashH.D04Snapshot)))),
	)
	mux.Handle("GET /api/v1/dashboard/coding-idrg",
		authMW(middleware.RequirePermission(auth.PermDashboardCodingIDRG)(smfMW(http.HandlerFunc(dashH.CodingIDRG)))),
	)
	mux.Handle("GET /api/v1/dashboard/severity-pilot",
		authMW(middleware.RequirePermission(auth.PermDashboardCodingIDRG)(smfMW(http.HandlerFunc(dashH.SeverityPilot)))),
	)
	mux.Handle("GET /api/v1/dashboard/fraud-analysis",
		authMW(middleware.RequirePermission(auth.PermDashboardCodingIDRG)(smfMW(http.HandlerFunc(dashH.FraudAnalysis)))),
	)
	fraudReadMW := middleware.RequirePermission(auth.PermDashboardCodingIDRG)
	fraudReviewMW := middleware.RequireRoles(auth.RoleKepalaPenjaminan, auth.RoleVerifikator, auth.RoleKoder)
	mux.Handle("GET /api/v1/fraud-reviews", authMW(fraudReadMW(smfMW(http.HandlerFunc(dashH.ListFraudReviews)))))
	mux.Handle("GET /api/v1/fraud-reviews/pics", authMW(fraudReviewMW(http.HandlerFunc(dashH.FraudReviewPICs))))
	mux.Handle("GET /api/v1/fraud-reviews/{id}", authMW(fraudReadMW(smfMW(http.HandlerFunc(dashH.GetFraudReview)))))
	mux.Handle("GET /api/v1/fraud-reviews/{id}/resume", authMW(fraudReviewMW(smfMW(dashH.FraudReviewResume(riChecklistH)))))
	mux.Handle("POST /api/v1/fraud-reviews", authMW(fraudReviewMW(http.HandlerFunc(dashH.CreateFraudReview))))
	mux.Handle("POST /api/v1/fraud-reviews/{id}/complete", authMW(fraudReviewMW(http.HandlerFunc(dashH.CompleteFraudReview))))
	mux.Handle("GET /api/v1/dashboard/dpjp-queries",
		authMW(middleware.RequirePermission(auth.PermDashboardDocumentation)(smfMW(http.HandlerFunc(dashH.DPJPQueries)))),
	)
	mux.Handle("GET /api/v1/dashboard/watchlist",
		authMW(middleware.RequirePermission(auth.PermDashboardSummary)(smfMW(http.HandlerFunc(dashH.Watchlist)))),
	)

	// Wave 3 Dashboard endpoints (D10 Reconciliation & D13/D14 Audit & SDM)
	mux.Handle("GET /api/v1/dashboard/reconciliation",
		authMW(middleware.RequirePermission(auth.PermDashboardReconcile)(http.HandlerFunc(dashH.Reconciliation))),
	)
	mux.Handle("GET /api/v1/dashboard/audit-hr",
		authMW(middleware.RequirePermission(auth.PermDashboardAuditSDM)(http.HandlerFunc(dashH.AuditHR))),
	)

	// Wave 2 Operational CRUD endpoints (Auth + RBAC + SMF Isolation + CSRF + Audit Logs)
	opWriteMW := middleware.RequireRoles(auth.RoleKepalaPenjaminan, auth.RoleVerifikator, auth.RoleKoder)
	mux.Handle("GET /api/v1/claim-options", authMW(opWriteMW(smfMW(http.HandlerFunc(opH.SearchOperationalClaims)))))
	pendingExportMW := middleware.RequireRoles(auth.RoleDireksi, auth.RoleKepalaPenjaminan, auth.RoleVerifikator, auth.RoleKoder)
	auditWriteMW := middleware.RequireRoles(auth.RoleKepalaPenjaminan, auth.RoleVerifikator)

	mux.Handle("GET /api/v1/pendings",
		authMW(middleware.RequirePermission(auth.PermDashboardPendingAging)(smfMW(http.HandlerFunc(opH.ListPendings)))),
	)
	mux.Handle("GET /api/v1/pendings/claim-options",
		authMW(opWriteMW(smfMW(http.HandlerFunc(opH.SearchPendingClaims)))),
	)
	mux.Handle("GET /api/v1/pendings/template.xlsx",
		authMW(opWriteMW(http.HandlerFunc(opH.DownloadPendingTemplateXLSX))),
	)
	mux.Handle("GET /api/v1/pendings/export.xlsx",
		authMW(pendingExportMW(smfMW(http.HandlerFunc(opH.ExportPendingsXLSX)))),
	)
	mux.Handle("POST /api/v1/pendings/import.xlsx",
		authMW(opWriteMW(smfMW(http.HandlerFunc(opH.ImportPendingsXLSX)))),
	)
	mux.Handle("POST /api/v1/pendings",
		authMW(opWriteMW(http.HandlerFunc(opH.CreatePending))),
	)
	mux.Handle("PATCH /api/v1/pendings/{id}",
		authMW(opWriteMW(http.HandlerFunc(opH.PatchPending))),
	)

	mux.Handle("GET /api/v1/disputes",
		authMW(middleware.RequirePermission(auth.PermDashboardPendingAging)(smfMW(http.HandlerFunc(opH.ListDisputes)))),
	)
	mux.Handle("POST /api/v1/disputes",
		authMW(opWriteMW(http.HandlerFunc(opH.CreateDispute))),
	)
	mux.Handle("PATCH /api/v1/disputes/{id}",
		authMW(opWriteMW(http.HandlerFunc(opH.PatchDispute))),
	)

	mux.Handle("GET /api/v1/dpjp-queries",
		authMW(middleware.RequirePermission(auth.PermDashboardDocumentation)(smfMW(http.HandlerFunc(opH.ListDPJPQueries)))),
	)
	mux.Handle("GET /api/v1/dpjp-queries/evidence",
		authMW(opWriteMW(smfMW(http.HandlerFunc(riChecklistH.GetDPJPQueryEvidence)))),
	)
	mux.Handle("POST /api/v1/dpjp-queries",
		authMW(opWriteMW(http.HandlerFunc(opH.CreateDPJPQuery))),
	)
	mux.Handle("PATCH /api/v1/dpjp-queries/{id}",
		authMW(opWriteMW(http.HandlerFunc(opH.PatchDPJPQuery))),
	)
	mux.Handle("GET /api/v1/dpjp-queries/{id}/verifications",
		authMW(middleware.RequirePermission(auth.PermDashboardDocumentation)(smfMW(http.HandlerFunc(opH.ListDPJPVerifications)))))
	mux.Handle("POST /api/v1/dpjp-queries/{id}/verifications",
		authMW(middleware.RequireRoles(auth.RoleVerifikator)(smfMW(http.HandlerFunc(opH.CreateDPJPVerification)))))
	mux.Handle("GET /api/v1/dpjp-queries/{id}/verification-resume",
		authMW(opWriteMW(smfMW(http.HandlerFunc(riChecklistH.GetDPJPVerificationResume)))))

	dpjpInbox := DPJPInboxHandler{repo: deps.Repo, source: deps.DPJPInboxSource, httpsOrigin: deps.Config.HTTPSOrigin}
	dpjpOnlyMW := middleware.RequireRoles(auth.RoleDPJP)
	mux.Handle("GET /api/v1/dpjp-queries/{id}/assignees",
		authMW(opWriteMW(http.HandlerFunc(dpjpInbox.Options))))
	mux.Handle("PUT /api/v1/dpjp-queries/{id}/assignee",
		authMW(opWriteMW(http.HandlerFunc(dpjpInbox.Assign))))
	mux.Handle("GET /api/v1/dpjp-queries/{id}/whatsapp",
		authMW(opWriteMW(http.HandlerFunc(dpjpInbox.WhatsAppDraft))))
	mux.Handle("POST /api/v1/dpjp-queries/{id}/whatsapp/sent",
		authMW(opWriteMW(http.HandlerFunc(dpjpInbox.ConfirmWhatsAppSent))))
	mux.Handle("GET /api/v1/dpjp/inbox",
		authMW(dpjpOnlyMW(http.HandlerFunc(dpjpInbox.List))))
	mux.Handle("POST /api/v1/dpjp/inbox/{id}/open",
		authMW(dpjpOnlyMW(http.HandlerFunc(dpjpInbox.Open))))
	mux.Handle("POST /api/v1/dpjp/inbox/{id}/response",
		authMW(dpjpOnlyMW(http.HandlerFunc(dpjpInbox.Respond))))

	// Modul D: RI Pre-Coding Document Checklists (Bonus 4 -> D12 Companion Gate)
	mux.Handle("GET /api/v1/ri-checklists/claim-options",
		authMW(opWriteMW(smfMW(http.HandlerFunc(riChecklistH.SearchClaims)))),
	)
	mux.Handle("GET /api/v1/ri-checklists/evidence",
		authMW(opWriteMW(smfMW(http.HandlerFunc(riChecklistH.GetEvidence)))),
	)
	mux.Handle("GET /api/v1/ri-checklists/resume",
		authMW(opWriteMW(smfMW(http.HandlerFunc(riChecklistH.GetResume)))),
	)
	mux.Handle("GET /api/v1/ri-checklists",
		authMW(middleware.RequirePermission(auth.PermDashboardDocumentation)(smfMW(http.HandlerFunc(riChecklistH.List)))),
	)
	mux.Handle("GET /api/v1/ri-checklists/summary",
		authMW(middleware.RequirePermission(auth.PermDashboardDocumentation)(smfMW(http.HandlerFunc(riChecklistH.Summary)))),
	)
	mux.Handle("GET /api/v1/ri-checklists/{id}",
		authMW(middleware.RequirePermission(auth.PermDashboardDocumentation)(smfMW(http.HandlerFunc(riChecklistH.Get)))),
	)
	mux.Handle("POST /api/v1/ri-checklists",
		authMW(opWriteMW(smfMW(http.HandlerFunc(riChecklistH.Upsert)))),
	)
	mux.Handle("PATCH /api/v1/ri-checklists/{id}",
		authMW(opWriteMW(smfMW(http.HandlerFunc(riChecklistH.Patch)))),
	)

	mux.Handle("GET /api/v1/coding-audits",
		authMW(middleware.RequirePermission(auth.PermDashboardCodingIDRG)(smfMW(http.HandlerFunc(opH.ListCodingAudits)))),
	)
	mux.Handle("POST /api/v1/coding-audits",
		authMW(auditWriteMW(smfMW(http.HandlerFunc(opH.CreateCodingAudit)))),
	)

	mux.Handle("GET /api/v1/coding-audit-cases",
		authMW(auditWriteMW(smfMW(http.HandlerFunc(opH.ListCodingAuditCases)))))
	mux.Handle("GET /api/v1/coding-audit-cases/detail",
		authMW(auditWriteMW(smfMW(http.HandlerFunc(opH.GetCodingAuditCase)))))
	mux.Handle("POST /api/v1/coding-audit-cases",
		authMW(auditWriteMW(smfMW(http.HandlerFunc(opH.SaveCodingAuditCase)))))
	mux.Handle("GET /api/v1/coding-audit-cases/suggestions",
		authMW(auditWriteMW(smfMW(http.HandlerFunc(opH.ListCodingAuditSuggestions)))))
	mux.Handle("GET /api/v1/coding-audit-cases/samples",
		authMW(auditWriteMW(smfMW(http.HandlerFunc(opH.ListCodingAuditSampleBatches)))))
	mux.Handle("POST /api/v1/coding-audit-cases/samples",
		authMW(auditWriteMW(smfMW(http.HandlerFunc(opH.CreateCodingAuditSample)))))
	mux.Handle("GET /api/v1/coding-audit-cases/samples/{id}",
		authMW(auditWriteMW(smfMW(http.HandlerFunc(opH.ListCodingAuditSampleItems)))))

	// Modul A: Kit Self-Audit 8 Butir Pre-Submit & .xlsx (canonical + alias paths)
	for _, prefix := range []string{"/api/v1/coding-self-audits", "/api/v1/self-audits"} {
		mux.Handle("GET "+prefix,
			authMW(middleware.RequirePermission(auth.PermDashboardCodingIDRG)(smfMW(http.HandlerFunc(selfAuditH.List)))),
		)
		mux.Handle("GET "+prefix+"/summary",
			authMW(middleware.RequirePermission(auth.PermDashboardCodingIDRG)(smfMW(http.HandlerFunc(selfAuditH.Summary)))),
		)
		mux.Handle("POST "+prefix,
			authMW(opWriteMW(smfMW(http.HandlerFunc(selfAuditH.Upsert)))),
		)
		mux.Handle("PATCH "+prefix+"/{id}",
			authMW(opWriteMW(smfMW(http.HandlerFunc(selfAuditH.Patch)))),
		)
		mux.Handle("DELETE "+prefix+"/{id}",
			authMW(opWriteMW(smfMW(http.HandlerFunc(selfAuditH.Delete)))),
		)
		mux.Handle("GET "+prefix+"/template.xlsx",
			authMW(opWriteMW(http.HandlerFunc(selfAuditH.DownloadTemplateXLSX))),
		)
		mux.Handle("GET "+prefix+"/export.xlsx",
			authMW(pendingExportMW(smfMW(http.HandlerFunc(selfAuditH.ExportXLSX)))),
		)
		mux.Handle("POST "+prefix+"/import.xlsx",
			authMW(opWriteMW(smfMW(http.HandlerFunc(selfAuditH.ImportXLSX)))),
		)
	}

	codingH := CodingCatalogHandler{catalog: coding.Catalog{Pool: deps.Pool}}
	mux.Handle("GET /api/v1/coding-catalog", authMW(opWriteMW(http.HandlerFunc(codingH.Search))))
	mux.Handle("POST /api/v1/coding-catalog/check", authMW(opWriteMW(http.HandlerFunc(codingH.Check))))
	mux.Handle("GET /api/v1/coding-master/idrg-ungroupables", authMW(http.HandlerFunc(codingH.IDRGUngroupables)))
	mux.Handle("GET /api/v1/coding-resume",
		authMW(opWriteMW(smfMW(http.HandlerFunc(riChecklistH.GetCodingResume)))))

	mux.Handle("GET /api/v1/idrg-parallel",
		authMW(middleware.RequirePermission(auth.PermDashboardCodingIDRG)(smfMW(http.HandlerFunc(opH.ListIDRGParallel)))),
	)
	mux.Handle("GET /api/v1/idrg-parallel/detail",
		authMW(opWriteMW(smfMW(http.HandlerFunc(opH.GetIDRGParallelDetail)))),
	)
	mux.Handle("POST /api/v1/idrg-parallel/sync",
		authMW(opWriteMW(smfMW(http.HandlerFunc(opH.SyncClaimIDRG)))),
	)
	mux.Handle("POST /api/v1/idrg-parallel/claim-status",
		authMW(opWriteMW(smfMW(http.HandlerFunc(opH.SyncClaimStatus)))),
	)
	mux.Handle("POST /api/v1/idrg-parallel",
		authMW(opWriteMW(smfMW(http.HandlerFunc(opH.CreateIDRGParallel)))),
	)

	// Wave 3 Reconciliation State Machine (Strict Separation of Duties)
	reconReadMW := middleware.RequireRoles(
		auth.RoleDireksi, auth.RoleKepalaPenjaminan, auth.RoleVerifikator,
		auth.RoleKeuangan, auth.RoleAdminIT, auth.RoleSPI,
	)
	reconCasemixWriteMW := middleware.RequireRoles(auth.RoleKepalaPenjaminan, auth.RoleVerifikator)
	reconKeuanganMW := middleware.RequireRoles(auth.RoleKeuangan)
	reconKepalaMW := middleware.RequireRoles(auth.RoleKepalaPenjaminan)

	d10Sync := reconciliationSyncHandler{audit: deps.Repo}
	if deps.Config.SupportsHistoricalImport() {
		d10Sync.queue, _ = deps.Repo.(reconciliationSyncQueue)
	}
	reconSyncMW := middleware.RequireRoles(auth.RoleKepalaPenjaminan, auth.RoleVerifikator, auth.RoleKeuangan)
	mux.Handle("GET /api/v1/reconciliations/vklaim-sync",
		authMW(reconSyncMW(http.HandlerFunc(d10Sync.latest))),
	)
	mux.Handle("POST /api/v1/reconciliations/vklaim-sync",
		authMW(reconSyncMW(http.HandlerFunc(d10Sync.start))),
	)
	mux.Handle("GET /api/v1/reconciliations",
		authMW(reconReadMW(http.HandlerFunc(reconH.List))),
	)
	mux.Handle("GET /api/v1/reconciliations/{id}",
		authMW(reconReadMW(http.HandlerFunc(reconH.GetByID))),
	)
	mux.Handle("POST /api/v1/reconciliations",
		authMW(reconCasemixWriteMW(http.HandlerFunc(reconH.Create))),
	)
	mux.Handle("PUT /api/v1/reconciliations/{id}",
		authMW(reconCasemixWriteMW(http.HandlerFunc(reconH.Update))),
	)
	mux.Handle("PATCH /api/v1/reconciliations/{id}/keuangan-input",
		authMW(reconKeuanganMW(http.HandlerFunc(reconH.KeuanganInput))),
	)
	mux.Handle("POST /api/v1/reconciliations/{id}/verify-keuangan",
		authMW(reconKeuanganMW(http.HandlerFunc(reconH.VerifyKeuangan))),
	)
	mux.Handle("POST /api/v1/reconciliations/{id}/approve-casemix",
		authMW(reconKepalaMW(http.HandlerFunc(reconH.ApproveCasemix))),
	)
	mux.Handle("POST /api/v1/reconciliations/{id}/reopen",
		authMW(reconKepalaMW(http.HandlerFunc(reconH.Reopen))),
	)

	// Wave 3 Audit Findings (D13) & Coder Workload (D14)
	mux.Handle("GET /api/v1/audit-findings",
		authMW(middleware.RequirePermission(auth.PermDashboardAuditSDM)(http.HandlerFunc(auditHRH.ListAuditFindings))),
	)
	mux.Handle("POST /api/v1/audit-findings",
		authMW(auditWriteMW(http.HandlerFunc(auditHRH.CreateAuditFinding))),
	)
	mux.Handle("PATCH /api/v1/audit-findings/{id}",
		authMW(auditWriteMW(http.HandlerFunc(auditHRH.PatchAuditFinding))),
	)

	mux.Handle("GET /api/v1/coder-workload",
		authMW(middleware.RequirePermission(auth.PermDashboardAuditSDM)(http.HandlerFunc(auditHRH.ListCoderWorkload))),
	)
	mux.Handle("POST /api/v1/coder-workload",
		authMW(auditWriteMW(http.HandlerFunc(auditHRH.UpsertCoderWorkload))),
	)
	mux.Handle("PUT /api/v1/coder-workload",
		authMW(auditWriteMW(http.HandlerFunc(auditHRH.UpsertCoderWorkload))),
	)

	// Wave 3 Zero-PII CSV Exports
	exportFinMW := middleware.RequireRoles(auth.RoleDireksi, auth.RoleKepalaPenjaminan, auth.RoleKeuangan)
	exportWatchlistMW := middleware.RequireRoles(auth.RoleDireksi, auth.RoleKepalaPenjaminan, auth.RoleVerifikator)

	mux.Handle("GET /api/v1/exports/reconciliations.csv",
		authMW(exportFinMW(http.HandlerFunc(exportH.ReconciliationsCSV))),
	)
	mux.Handle("GET /api/v1/exports/claims-summary.csv",
		authMW(exportFinMW(smfMW(http.HandlerFunc(exportH.ClaimsSummaryCSV)))),
	)
	mux.Handle("GET /api/v1/exports/claims-summary.xlsx",
		authMW(exportFinMW(smfMW(http.HandlerFunc(exportH.ClaimsSummaryXLSX)))),
	)
	mux.Handle("GET /api/v1/exports/watchlist.csv",
		authMW(exportWatchlistMW(http.HandlerFunc(exportH.WatchlistCSV))),
	)

	// Settings & Master Lists endpoints (Read: authenticated; Write: ADMIN_IT)
	mux.Handle("GET /api/v1/settings",
		authMW(middleware.RequirePermission(auth.PermSettingsRead)(http.HandlerFunc(settingsH.GetSettings))),
	)
	mux.Handle("PUT /api/v1/settings",
		authMW(middleware.RequireRoles(auth.RoleAdminIT)(http.HandlerFunc(settingsH.UpdateSettings))),
	)
	mux.Handle("PUT /api/v1/settings/public-holidays",
		authMW(middleware.RequireRoles(auth.RoleAdminIT)(http.HandlerFunc(settingsH.UpsertPublicHoliday))),
	)
	mux.Handle("GET /api/v1/master-lists",
		authMW(http.HandlerFunc(settingsH.GetMasterLists)),
	)

	// Sync monitoring & manual trigger (Trigger: ADMIN_IT only)
	mux.Handle("GET /api/v1/sync/status",
		authMW(middleware.RequirePermission(auth.PermSyncStatusRead)(http.HandlerFunc(syncH.Status))),
	)
	mux.Handle("POST /api/v1/sync/trigger/{worker}",
		authMW(middleware.RequireRoles(auth.RoleAdminIT)(http.HandlerFunc(syncH.Trigger))),
	)
	location, err := time.LoadLocation(deps.Config.AppTZ)
	if err != nil || deps.Config.AppTZ == "" {
		location = time.UTC
	}
	importH := historicalImportHandler{audit: deps.Repo, location: location, enableIDRG: deps.Config.EnableIDRG}
	switch {
	case deps.Config.SupportsHistoricalImport():
		importH.queue, _ = deps.Repo.(historicalImportQueue)
		importH.unavailableReason = "Antrean impor belum tersedia di PostgreSQL. Periksa koneksi database API."
	case !deps.Config.HasLiveSIMRS() && deps.Config.VKlaimAdapterMode != "live":
		importH.unavailableReason = "Impor historis memerlukan koneksi SIMRS dan V-Klaim dalam mode live."
	case !deps.Config.HasLiveSIMRS():
		importH.unavailableReason = "SIMRS masih dalam mode simulasi. Impor historis memerlukan koneksi SIMRS rumah sakit."
	default:
		importH.unavailableReason = "V-Klaim masih dalam mode simulasi. Impor historis memerlukan koneksi V-Klaim BPJS."
	}
	admin := middleware.RequireRoles(auth.RoleAdminIT)
	mux.Handle("GET /api/v1/sync/imports", authMW(admin(http.HandlerFunc(importH.latest))))
	mux.Handle("POST /api/v1/sync/imports", authMW(admin(http.HandlerFunc(importH.start))))

	dispatchCheckH := eklaimDispatchCheckHandler{audit: deps.Repo}
	if deps.Config.EKlaimAdapterMode == "live" {
		dispatchCheckH.queue, _ = deps.Repo.(eklaimDispatchCheckQueue)
	}
	mux.Handle("GET /api/v1/sync/eklaim-dispatch-checks",
		authMW(middleware.RequirePermission(auth.PermDashboardSummary)(smfMW(http.HandlerFunc(dispatchCheckH.latest)))))
	mux.Handle("POST /api/v1/sync/eklaim-dispatch-checks",
		authMW(admin(smfMW(http.HandlerFunc(dispatchCheckH.start)))))

	return middleware.CORS(deps.Config.CORSAllowedOrigins)(middleware.CSRFProtect()(mux))
}

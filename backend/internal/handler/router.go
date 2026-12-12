package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/rsas/gocasemix/backend/internal/auth"
	"github.com/rsas/gocasemix/backend/internal/config"
	"github.com/rsas/gocasemix/backend/internal/db"
	"github.com/rsas/gocasemix/backend/internal/middleware"
	"github.com/rsas/gocasemix/backend/internal/repository"
	"github.com/rsas/gocasemix/backend/internal/worker"
)

// RouterDeps bundles all dependencies for constructing the Wave 1 HTTP router.
type RouterDeps struct {
	Config config.Config
	Pool   *db.Pool
	Repo   repository.Repository
	Tokens *auth.TokenManager
	Engine *worker.Engine
}

// NewRouter wires all Wave 1 REST endpoints with CORS, CSRF, Auth, RBAC, and SMF isolation.
func NewRouter(deps RouterDeps) http.Handler {
	mux := http.NewServeMux()

	authH := NewAuthHandler(deps.Repo, deps.Tokens, deps.Config.EnableIDRG)
	dashH := NewDashboardHandler(deps.Repo, deps.Config.EnableIDRG)
	opH := NewOperationalHandler(deps.Repo, deps.Engine, deps.Config.EnableIDRG)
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

	// Wave 1 Dashboard endpoints (Auth + RBAC + SMF Isolation)
	smfMW := middleware.EnforceSMFIsolation()
	mux.Handle("GET /api/v1/dashboard/summary",
		authMW(middleware.RequirePermission(auth.PermDashboardSummary)(smfMW(http.HandlerFunc(dashH.Summary)))),
	)
	mux.Handle("GET /api/v1/dashboard/cost-analysis",
		authMW(middleware.RequirePermission(auth.PermDashboardCostAnalysis)(smfMW(http.HandlerFunc(dashH.CostAnalysis)))),
	)
	mux.Handle("GET /api/v1/dashboard/documentation",
		authMW(middleware.RequirePermission(auth.PermDashboardDocumentation)(smfMW(http.HandlerFunc(dashH.Documentation)))),
	)

	// Wave 2 Dashboard endpoints (Auth + RBAC + SMF Isolation)
	mux.Handle("GET /api/v1/dashboard/pending-aging",
		authMW(middleware.RequirePermission(auth.PermDashboardPendingAging)(smfMW(http.HandlerFunc(dashH.PendingAging)))),
	)
	mux.Handle("GET /api/v1/dashboard/coding-idrg",
		authMW(middleware.RequirePermission(auth.PermDashboardCodingIDRG)(smfMW(http.HandlerFunc(dashH.CodingIDRG)))),
	)
	mux.Handle("GET /api/v1/dashboard/dpjp-queries",
		authMW(middleware.RequirePermission(auth.PermDashboardDocumentation)(smfMW(http.HandlerFunc(dashH.DPJPQueries)))),
	)
	mux.Handle("GET /api/v1/dashboard/watchlist",
		authMW(middleware.RequirePermission(auth.PermDashboardSummary)(smfMW(http.HandlerFunc(dashH.Watchlist)))),
	)

	// Wave 2 Operational CRUD endpoints (Auth + RBAC + SMF Isolation + CSRF + Audit Logs)
	opWriteMW := middleware.RequireRoles(auth.RoleKepalaPenjaminan, auth.RoleVerifikator, auth.RoleKoder)
	auditWriteMW := middleware.RequireRoles(auth.RoleKepalaPenjaminan, auth.RoleVerifikator)

	mux.Handle("GET /api/v1/pendings",
		authMW(middleware.RequirePermission(auth.PermDashboardPendingAging)(smfMW(http.HandlerFunc(opH.ListPendings)))),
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
	mux.Handle("POST /api/v1/dpjp-queries",
		authMW(opWriteMW(http.HandlerFunc(opH.CreateDPJPQuery))),
	)
	mux.Handle("PATCH /api/v1/dpjp-queries/{id}",
		authMW(opWriteMW(http.HandlerFunc(opH.PatchDPJPQuery))),
	)

	mux.Handle("GET /api/v1/coding-audits",
		authMW(middleware.RequirePermission(auth.PermDashboardCodingIDRG)(smfMW(http.HandlerFunc(opH.ListCodingAudits)))),
	)
	mux.Handle("POST /api/v1/coding-audits",
		authMW(auditWriteMW(http.HandlerFunc(opH.CreateCodingAudit))),
	)

	mux.Handle("GET /api/v1/idrg-parallel",
		authMW(middleware.RequirePermission(auth.PermDashboardCodingIDRG)(smfMW(http.HandlerFunc(opH.ListIDRGParallel)))),
	)
	mux.Handle("POST /api/v1/idrg-parallel",
		authMW(opWriteMW(http.HandlerFunc(opH.CreateIDRGParallel))),
	)

	// Settings endpoints (Read: authenticated; Write: ADMIN_IT)
	mux.Handle("GET /api/v1/settings",
		authMW(middleware.RequirePermission(auth.PermSettingsRead)(http.HandlerFunc(settingsH.GetSettings))),
	)
	mux.Handle("PUT /api/v1/settings",
		authMW(middleware.RequireRoles(auth.RoleAdminIT)(http.HandlerFunc(settingsH.UpdateSettings))),
	)

	// Sync monitoring & manual trigger (Trigger: ADMIN_IT only)
	mux.Handle("GET /api/v1/sync/status",
		authMW(middleware.RequirePermission(auth.PermSyncStatusRead)(http.HandlerFunc(syncH.Status))),
	)
	mux.Handle("POST /api/v1/sync/trigger/{worker}",
		authMW(middleware.RequireRoles(auth.RoleAdminIT)(http.HandlerFunc(syncH.Trigger))),
	)

	return middleware.CORS(deps.Config.CORSAllowedOrigins)(middleware.CSRFProtect()(mux))
}

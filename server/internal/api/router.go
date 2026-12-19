package api

import (
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/vantaloom/hub/internal/auth"
	"github.com/vantaloom/hub/internal/mailer"
	"github.com/vantaloom/hub/internal/models"
	"github.com/vantaloom/hub/internal/netstats"
	"github.com/vantaloom/hub/internal/signaling"
	"github.com/vantaloom/hub/internal/store"
)

type Server struct {
	store           *store.Store
	signaling       *signaling.Server
	mux             *http.ServeMux
	pluginsDir      string
	pluginCache     *pluginCatalogCache
	netStatus       *netStatusStore
	publicNet       publicDirectory
	transitPresence *transitPresenceStore
	telemetry       *telemetryLimiter
	searchURL       string
	searchKey       string

	mailer           mailer.Sender
	verifyEmail      bool
	registrationOpen bool
	emailPolicy      *emailPolicy
	emailCodes       *emailCodeStore
	loginLimit       *loginLimiter
	policyMu         sync.RWMutex

	official      *officialState
	downloads     *downloadsCache
	channelPinger *channelPingCache
	npmMirror     http.Handler
	stats         *netstats.Tracker
}

func NewServer(st *store.Store, sig *signaling.Server, _ any, _ string, pluginsDir, searchURL, searchKey string) *Server {
	s := &Server{
		store:            st,
		signaling:        sig,
		mux:              http.NewServeMux(),
		pluginsDir:       pluginsDir,
		pluginCache:      newPluginCatalogCache(),
		netStatus:        newNetStatusStore(),
		transitPresence:  newTransitPresenceStore(),
		downloads:        newDownloadsCache(),
		telemetry:        newTelemetryLimiter(),
		searchURL:        searchURL,
		searchKey:        searchKey,
		verifyEmail:      true,
		registrationOpen: true,
		emailPolicy:      newEmailPolicy(defaultRegisterEmailDomains),
		emailCodes:       newEmailCodeStore(0),
		loginLimit:       newLoginLimiter(),
		official:         newOfficialState(),
		channelPinger:    newChannelPingCache(),
	}
	s.routes()
	return s
}

func (s *Server) SetStatsTracker(tr *netstats.Tracker) {
	s.policyMu.Lock()
	s.stats = tr
	s.policyMu.Unlock()
}

func (s *Server) statsTracker() *netstats.Tracker {
	s.policyMu.RLock()
	tr := s.stats
	s.policyMu.RUnlock()
	return tr
}

func (s *Server) LiveEndpointCounts() (signalingOnline int, cloudTunnels int) {
	if s.signaling != nil {
		signalingOnline = len(s.signaling.GetOnlineMachineIDs())
	}
	return signalingOnline, 0
}

func (s *Server) SetRuntimeBuiltinSearch(endpoint, apiKey string) {
	s.policyMu.Lock()
	s.searchURL = strings.TrimSpace(endpoint)
	s.searchKey = strings.TrimSpace(apiKey)
	s.policyMu.Unlock()
}

type RegistrationConfig struct {
	Mailer         mailer.Sender
	VerifyEmail    bool
	DailyMailLimit int
}

func (s *Server) ConfigureRegistration(cfg RegistrationConfig) string {
	s.policyMu.Lock()
	s.mailer = cfg.Mailer
	s.verifyEmail = cfg.VerifyEmail
	s.registrationOpen = true
	s.emailPolicy = emailPolicyFromEnv()
	s.emailCodes = newEmailCodeStore(cfg.DailyMailLimit)
	s.policyMu.Unlock()
	state := "email verification ON"
	switch {
	case !cfg.VerifyEmail:
		state = "email verification OFF"
	case cfg.Mailer == nil:
		state = "email verification ON but NO MAILER — registration is CLOSED (except the very first account)"
	}
	return fmt.Sprintf("%s; daily mail limit %d; allowed domains: %s", state, s.emailCodes.globalDay, s.emailPolicy.describe())
}

func (s *Server) SetRuntimeAuthPolicy(verifyEmail, registrationOpen bool) {
	s.policyMu.Lock()
	s.verifyEmail = verifyEmail
	s.registrationOpen = registrationOpen
	s.policyMu.Unlock()
}

func (s *Server) SetRuntimeMailerAndDomains(m mailer.Sender, dailyLimit int, allowedDomains string) {
	var pol *emailPolicy
	if strings.TrimSpace(allowedDomains) != "" {
		pol = newEmailPolicy(strings.Split(allowedDomains, ","))
	} else {
		pol = emailPolicyFromEnv()
	}
	s.policyMu.Lock()
	s.mailer = m
	s.emailPolicy = pol
	if s.emailCodes != nil {
		s.emailCodes.setGlobalDayLimit(dailyLimit)
	}
	s.policyMu.Unlock()
}

func (s *Server) GetRuntimeAuthPolicy() (verifyEmail, registrationOpen, mailerConfigured bool) {
	s.policyMu.RLock()
	defer s.policyMu.RUnlock()
	return s.verifyEmail, s.registrationOpen, s.mailer != nil
}

func (s *Server) RuntimeOverviewCounts() (onlineMachines, relayControls int) {
	if s.signaling != nil {
		onlineMachines = len(s.signaling.GetOnlineMachineIDs())
	}
	return onlineMachines, 0
}

func (s *Server) FillUserTwoFactorFlags(users []models.User) {
	s.fillTwoFactorFlags(users)
}

func (s *Server) SetNpmMirrorHandler(h http.Handler) {
	s.policyMu.Lock()
	s.npmMirror = h
	s.policyMu.Unlock()
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Range")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.URL.Path == "/api/npm-mirror" || strings.HasPrefix(r.URL.Path, "/api/npm-mirror/") {
		s.policyMu.RLock()
		nm := s.npmMirror
		s.policyMu.RUnlock()
		if nm != nil {
			nm.ServeHTTP(w, r)
			return
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "Hub npm 更新镜像当前未启用",
			"code":  "npm_mirror_disabled",
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	// Zero-Node.js 1.0.0 one-line bootstrap scripts
	s.mux.HandleFunc("GET /install.ps1", s.handleInstallPS1)
	s.mux.HandleFunc("GET /releases/{version}/{asset}", servePortableRelease)
	s.mux.HandleFunc("GET /install.sh", s.handleInstallSH)

	// Public auth & health
	s.mux.HandleFunc("POST /api/auth/register/code", s.handleSendRegisterCode)
	s.mux.HandleFunc("POST /api/auth/register", s.handleRegister)
	s.mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("POST /api/connect", s.handleDeviceConnect)

	// Official & open-source plugin registry (`Vantaloom-plugins` + `.vtlx` downloads)
	s.mux.HandleFunc("GET /api/plugins", s.handleListPlugins)
	s.mux.HandleFunc("GET /api/plugins/{$}", s.handleListPlugins)
	s.mux.HandleFunc("GET /api/plugins/{file}", s.handleGetPlugin)
	s.mux.HandleFunc("GET /api/plugins/by-id/{id}", s.handleGetPluginByID)
	s.mux.HandleFunc("GET /api/plugin-examples", s.handleListPluginExamples)
	s.mux.HandleFunc("GET /api/plugin-examples/{$}", s.handleListPluginExamples)
	s.mux.HandleFunc("GET /api/plugin-examples/{file}", s.handleGetPluginExample)

	// Homepage downloads & developer docs
	s.mux.HandleFunc("GET /api/downloads/latest", s.handleLatestDownloads)
	s.mux.HandleFunc("GET /api/extension-docs", s.handleListExtensionDocs)
	s.mux.HandleFunc("GET /api/extension-docs/llms.txt", s.handleExtensionDocsLLMs)
	s.mux.HandleFunc("GET /api/extension-docs/all.md", s.handleAllExtensionDocs)
	s.mux.HandleFunc("GET /api/extension-docs/{slug}", s.handleGetExtensionDoc)

	// Network-diagnostic telemetry
	s.mux.HandleFunc("POST /api/telemetry", s.handleIngestTelemetry)
	s.mux.HandleFunc("GET /api/telemetry", s.handleListTelemetry)
	s.mux.HandleFunc("GET /api/telemetry/{id}", s.handleGetTelemetry)

	// WebSocket signaling & HMAC-signed VMH official LLM/JEV gateway
	s.mux.HandleFunc("GET /api/ws/signal", s.signaling.HandleWebSocket)
	s.mux.Handle("/api/official/v1/", s.OfficialGateway())

	// Protected routes (require JWT)
	protected := http.NewServeMux()
	protected.HandleFunc("GET /api/auth/me", s.handleMe)
	protected.HandleFunc("POST /api/auth/renew", s.handleRenewToken)
	protected.HandleFunc("POST /api/auth/password", s.handleChangePassword)
	protected.HandleFunc("GET /api/auth/2fa", s.handleTwoFactorStatus)
	protected.HandleFunc("POST /api/auth/2fa/setup", s.handleTwoFactorSetup)
	protected.HandleFunc("POST /api/auth/2fa/enable", s.handleTwoFactorEnable)
	protected.HandleFunc("POST /api/auth/2fa/disable", s.handleTwoFactorDisable)
	protected.HandleFunc("POST /api/auth/2fa/recovery-codes", s.handleTwoFactorRecoveryCodes)

	// Machines & Directional Mesh Topology
	protected.HandleFunc("GET /api/machines", s.handleListMachines)
	protected.HandleFunc("GET /api/machines/peers", s.handleListPeerMachines)
	protected.HandleFunc("GET /api/machines/authorize", s.handleAuthorizeMachine)
	protected.HandleFunc("POST /api/machines/token", s.handleCreateMachineToken)
	protected.HandleFunc("DELETE /api/machines/{id}", s.handleDeleteMachine)
	protected.HandleFunc("PUT /api/machines/{id}", s.handleRenameMachine)
	protected.HandleFunc("POST /api/machines/heartbeat", s.handleMachineHeartbeat)
	protected.HandleFunc("POST /api/machines/public", s.handlePublicTransport)
	protected.HandleFunc("GET /api/machines/topology", s.handleGetUserTopology)
	protected.HandleFunc("POST /api/machines/topology/edges", s.handleCreateUserTopologyEdge)
	protected.HandleFunc("PUT /api/machines/topology/edges", s.handleUpdateUserTopologyEdge)
	protected.HandleFunc("DELETE /api/machines/topology/edges", s.handleDeleteUserTopologyEdge)

	// API Keys, Billing, VMH Official Subscriptions, Search, & Community Feedback (Issues)
	protected.HandleFunc("GET /api/keys", s.handleListApiKeys)
	protected.HandleFunc("POST /api/keys", s.handleCreateApiKey)
	protected.HandleFunc("DELETE /api/keys/{id}", s.handleDeleteApiKey)
	protected.HandleFunc("GET /api/billing/balance", s.handleBillingBalance)
	protected.HandleFunc("GET /api/billing/usage", s.handleBillingUsage)
	protected.HandleFunc("GET /api/billing/logs", s.handleBillingLogs)
	protected.HandleFunc("POST /api/billing/redeem", s.handleBillingRedeem)
	protected.HandleFunc("GET /api/official/catalog", s.handleOfficialCatalog)
	protected.HandleFunc("GET /api/official/subscription", s.handleOfficialSubscription)
	protected.HandleFunc("POST /api/official/session", s.handleOfficialSession)
	protected.HandleFunc("POST /api/search", s.handleSearch)
	protected.HandleFunc("POST /api/issues", s.handleCreateIssue)
	protected.HandleFunc("GET /api/issues", s.handleListIssues)
	protected.HandleFunc("POST /api/issues/{id}/images", s.handleUploadIssueImage)
	protected.HandleFunc("GET /api/issues/{id}/images/{imageId}", s.handleGetIssueImage)
	protected.HandleFunc("GET /api/issues/{id}/comments", s.handleListIssueComments)
	protected.HandleFunc("POST /api/issues/{id}/comments", s.handleCreateIssueComment)
	protected.HandleFunc("POST /api/issues/{id}/attachments", s.handleUploadIssueAttachment)
	protected.HandleFunc("GET /api/issues/{id}/attachments/{attachmentId}", s.handleGetIssueAttachment)

	s.mux.Handle("/", auth.RequireAuth(protected))

	// Admin routes (require admin privileges)
	adminMux := http.NewServeMux()
	adminMux.HandleFunc("GET /api/admin/stats", s.handleAdminStats)
	adminMux.HandleFunc("GET /api/admin/users", s.handleAdminUsers)
	adminMux.HandleFunc("GET /api/admin/machines", s.handleAdminMachines)
	adminMux.HandleFunc("DELETE /api/admin/users/{id}", s.handleAdminDeleteUser)
	adminMux.HandleFunc("DELETE /api/admin/machines/{id}", s.handleAdminDeleteMachine)
	adminMux.HandleFunc("POST /api/admin/users/{id}/password", s.handleAdminResetPassword)
	adminMux.HandleFunc("POST /api/admin/users/{id}/2fa/disable", s.handleAdminDisableTwoFactor)
	adminMux.HandleFunc("PUT /api/admin/users/{id}/disabled", s.handleAdminSetUserDisabled)
	adminMux.HandleFunc("PUT /api/admin/users/{id}/admin", s.handleAdminSetUserAdmin)
	adminMux.HandleFunc("POST /api/admin/users/{id}/revoke-sessions", s.handleAdminRevokeUserSessions)
	adminMux.HandleFunc("GET /api/admin/users/{id}/security-logs", s.handleAdminUserSecurityLogs)
	adminMux.HandleFunc("GET /api/admin/users/{id}/usage-logs", s.handleAdminUserUsageLogs)
	adminMux.HandleFunc("GET /api/admin/users/{id}/topology", s.handleAdminGetUserTopology)
	adminMux.HandleFunc("POST /api/admin/users/{id}/topology/edges", s.handleAdminCreateUserTopologyEdge)
	adminMux.HandleFunc("DELETE /api/admin/users/{id}/topology/edges", s.handleAdminDeleteUserTopologyEdge)
	adminMux.HandleFunc("GET /api/admin/channels/sla", s.handleAdminChannelSLA)

	adminMux.HandleFunc("GET /api/admin/search-price", s.handleAdminGetSearchPrice)
	adminMux.HandleFunc("PUT /api/admin/search-price", s.handleAdminSetSearchPrice)
	adminMux.HandleFunc("GET /api/admin/search-channels", s.handleAdminListSearchChannels)
	adminMux.HandleFunc("POST /api/admin/search-channels", s.handleAdminCreateSearchChannel)
	adminMux.HandleFunc("POST /api/admin/search-channels/test", s.handleAdminTestSearchChannel)
	adminMux.HandleFunc("PUT /api/admin/search-channels/{id}", s.handleAdminUpdateSearchChannel)
	adminMux.HandleFunc("DELETE /api/admin/search-channels/{id}", s.handleAdminDeleteSearchChannel)
	adminMux.HandleFunc("POST /api/admin/search-channels/{id}/activate", s.handleAdminActivateSearchChannel)
	adminMux.HandleFunc("POST /api/admin/redemption-codes", s.handleAdminCreateCodes)
	adminMux.HandleFunc("GET /api/admin/redemption-codes", s.handleAdminListCodes)
	adminMux.HandleFunc("GET /api/admin/usage/analytics", s.handleAdminUsageAnalytics)

	adminMux.HandleFunc("GET /api/admin/official/providers", s.handleAdminListOfficialProviders)
	adminMux.HandleFunc("POST /api/admin/official/providers", s.notifyOfficialOnSuccess(s.handleAdminSaveOfficialProvider))
	adminMux.HandleFunc("PUT /api/admin/official/providers/{id}", s.notifyOfficialOnSuccess(s.handleAdminSaveOfficialProvider))
	adminMux.HandleFunc("DELETE /api/admin/official/providers/{id}", s.notifyOfficialOnSuccess(s.handleAdminDeleteOfficialProvider))
	adminMux.HandleFunc("POST /api/admin/official/fetch-models", s.handleAdminFetchOfficialModels)
	adminMux.HandleFunc("GET /api/admin/official/models", s.handleAdminListOfficialModels)
	adminMux.HandleFunc("POST /api/admin/official/models", s.notifyOfficialOnSuccess(s.handleAdminSaveOfficialModel))
	adminMux.HandleFunc("PUT /api/admin/official/models/{id}", s.notifyOfficialOnSuccess(s.handleAdminSaveOfficialModel))
	adminMux.HandleFunc("DELETE /api/admin/official/models/{id}", s.notifyOfficialOnSuccess(s.handleAdminDeleteOfficialModel))
	adminMux.HandleFunc("GET /api/admin/official/preamble", s.handleAdminGetOfficialPreamble)
	adminMux.HandleFunc("PUT /api/admin/official/preamble", s.notifyOfficialOnSuccess(s.handleAdminSetOfficialPreamble))

	adminMux.HandleFunc("GET /api/admin/official/jev", s.handleAdminGetJev)
	adminMux.HandleFunc("PUT /api/admin/official/jev", s.notifyOfficialOnSuccess(s.handleAdminSaveJev))
	adminMux.HandleFunc("POST /api/admin/official/jev/test", s.handleAdminTestJev)

	adminMux.HandleFunc("GET /api/admin/plans", s.handleAdminListPlans)
	adminMux.HandleFunc("POST /api/admin/plans", s.notifyOfficialOnSuccess(s.handleAdminSavePlan))
	adminMux.HandleFunc("PUT /api/admin/plans/{id}", s.notifyOfficialOnSuccess(s.handleAdminSavePlan))
	adminMux.HandleFunc("DELETE /api/admin/plans/{id}", s.notifyOfficialOnSuccess(s.handleAdminDeletePlan))
	adminMux.HandleFunc("POST /api/admin/plans/{id}/reset-weekly", s.notifyOfficialOnSuccess(s.handleAdminResetPlanWeekly))

	adminMux.HandleFunc("POST /api/admin/users/{id}/balance", s.handleAdminAdjustBalance)
	adminMux.HandleFunc("GET /api/admin/billing/users", s.handleAdminListUserBilling)
	adminMux.HandleFunc("GET /api/admin/billing/audit", s.handleAdminBillingAudit)
	adminMux.HandleFunc("GET /api/admin/users/{id}/subscription", s.handleAdminUserSubscription)
	adminMux.HandleFunc("POST /api/admin/users/{id}/subscription", s.handleAdminGrantPlan)

	adminMux.HandleFunc("GET /api/admin/issues", s.handleAdminListIssues)
	adminMux.HandleFunc("PATCH /api/admin/issues/{id}", s.handleAdminUpdateIssue)
	adminMux.HandleFunc("DELETE /api/admin/issues/{id}", s.handleAdminDeleteIssue)

	isAdmin := func(userID string) bool {
		admin, err := s.store.IsUserAdmin(userID)
		return err == nil && admin
	}
	s.mux.Handle("/api/admin/", auth.RequireAdmin(isAdmin, adminMux))
}

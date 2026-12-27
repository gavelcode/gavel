package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/usegavel/gavel/apps/server/internal/api/v1"
	"github.com/usegavel/gavel/apps/server/internal/platform/config"
	"github.com/usegavel/gavel/apps/server/internal/platform/firstadmin"
	"github.com/usegavel/gavel/apps/server/internal/platform/frontend"
	"github.com/usegavel/gavel/apps/server/internal/platform/spa"
	authchangepw "github.com/usegavel/gavel/core/authentication/application/changepassword"
	authcreateuser "github.com/usegavel/gavel/core/authentication/application/createuser"
	authissuetoken "github.com/usegavel/gavel/core/authentication/application/issuetoken"
	authlistmytokens "github.com/usegavel/gavel/core/authentication/application/listmytokens"
	authlogin "github.com/usegavel/gavel/core/authentication/application/login"
	authlogout "github.com/usegavel/gavel/core/authentication/application/logout"
	tenantprovision "github.com/usegavel/gavel/core/authentication/application/provisiontenant"
	authresolveprincipal "github.com/usegavel/gavel/core/authentication/application/resolveprincipal"
	authrevoketoken "github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/passwordcredential"
	"github.com/usegavel/gavel/core/authentication/infrastructure/argon2"
	"github.com/usegavel/gavel/core/authentication/infrastructure/crypto"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	authenticationv1 "github.com/usegavel/gavel/core/authentication/userinterface/api"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/getfilecoverage"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	findingsbyfile "github.com/usegavel/gavel/core/casefile/application/listfindingsbyfile"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/casefile/application/searchfindings"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	"github.com/usegavel/gavel/core/casefile/infrastructure/followedbranches"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceprojects"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	casefileprojectids "github.com/usegavel/gavel/core/casefile/infrastructure/projectids"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectkeys"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	casefilev1 "github.com/usegavel/gavel/core/casefile/userinterface/api"
	gscreate "github.com/usegavel/gavel/core/gavelspace/application/create"
	gsdeclare "github.com/usegavel/gavel/core/gavelspace/application/declare"
	gsdelete "github.com/usegavel/gavel/core/gavelspace/application/deletegavelspace"
	gsget "github.com/usegavel/gavel/core/gavelspace/application/get"
	gsgetprojectids "github.com/usegavel/gavel/core/gavelspace/application/getprojectids"
	gslist "github.com/usegavel/gavel/core/gavelspace/application/list"
	gsregisterproject "github.com/usegavel/gavel/core/gavelspace/application/registerproject"
	gsremoveproject "github.com/usegavel/gavel/core/gavelspace/application/removeproject"
	gavelspacepostgres "github.com/usegavel/gavel/core/gavelspace/infrastructure/postgres"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/projectcatalog"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/projectrefs"
	gavelspacev1 "github.com/usegavel/gavel/core/gavelspace/userinterface/api"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/infrastructure/bootstrap"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/sourceblob"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	opsv1 "github.com/usegavel/gavel/core/platform/userinterface/api/ops"
	pleadingfile "github.com/usegavel/gavel/core/pleading/application/file"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
	pleadingjudgedruns "github.com/usegavel/gavel/core/pleading/infrastructure/casefilejudgedruns"
	pleadingverdicts "github.com/usegavel/gavel/core/pleading/infrastructure/casefileverdicts"
	pleadinggavelspaces "github.com/usegavel/gavel/core/pleading/infrastructure/gavelspaceprojects"
	pleadingpostgres "github.com/usegavel/gavel/core/pleading/infrastructure/postgres"
	pleadingprojectids "github.com/usegavel/gavel/core/pleading/infrastructure/projectids"
	pleadingprojectkeys "github.com/usegavel/gavel/core/pleading/infrastructure/projectkeys"
	pleadingv1 "github.com/usegavel/gavel/core/pleading/userinterface/api"
	"github.com/usegavel/gavel/core/project/application/adoptinitialgate"
	projectcreate "github.com/usegavel/gavel/core/project/application/create"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	projectgetfollowedbranches "github.com/usegavel/gavel/core/project/application/getfollowedbranches"
	projectgetid "github.com/usegavel/gavel/core/project/application/getid"
	projectgetkeys "github.com/usegavel/gavel/core/project/application/getkeys"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectgetsummaries "github.com/usegavel/gavel/core/project/application/getsummaries"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	"github.com/usegavel/gavel/core/project/application/searchprojects"
	"github.com/usegavel/gavel/core/project/application/updatedefaultbranch"
	"github.com/usegavel/gavel/core/project/application/updatelanguages"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectcasefileanalyses "github.com/usegavel/gavel/core/project/infrastructure/casefileanalyses"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	projectv1 "github.com/usegavel/gavel/core/project/userinterface/api"
	"github.com/usegavel/gavel/core/supporting/application/getsource"
	"github.com/usegavel/gavel/core/supporting/application/savesource"
	searchquery "github.com/usegavel/gavel/core/supporting/application/search"
	"github.com/usegavel/gavel/core/supporting/infrastructure/casefilecoverage"
	"github.com/usegavel/gavel/core/supporting/infrastructure/casefilefindings"
	supportingprojectids "github.com/usegavel/gavel/core/supporting/infrastructure/projectids"
	"github.com/usegavel/gavel/core/supporting/infrastructure/search"
	searchv1 "github.com/usegavel/gavel/core/supporting/userinterface/api/search"
	sourcev1 "github.com/usegavel/gavel/core/supporting/userinterface/api/source"
)

const (
	seedAdvisoryLock = 8723452

	readHeaderTimeout = 10 * time.Second
	writeTimeout      = 60 * time.Second
	idleTimeout       = 120 * time.Second
	shutdownTimeout   = 10 * time.Second
)

var cleanupInterval = 15 * time.Minute

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := newRootCmd().ExecuteContext(ctx)
	stop()
	if err != nil {
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "gavel-server",
		Short: "Gavel Server — API and dashboard backend",
	}
	root.AddCommand(serveCmd())
	root.AddCommand(migrateCmd())
	root.AddCommand(tenantCmd())
	root.AddCommand(userCmd())
	return root
}

func serveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Start the HTTP server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}

			logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
			dbConn, err := openAndMigrateDB(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			defer func() { _ = dbConn.Close() }()

			if err := seedFirstAdmin(cmd.Context(), dbConn, cfg, logger); err != nil {
				return err
			}

			server, authMw, sessions := buildAPIServer(dbConn, cfg, logger)
			router := apiv1.NewRouter(server, authMw, logger, frontendHandler(logger))
			return serveHTTP(cmd.Context(), cfg, router, sessions, logger)
		},
	}
}

func migrateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "migrate",
		Short: "Apply pending migrations",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			dbConn, err := openAndMigrateDB(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			defer func() { _ = dbConn.Close() }()
			return nil
		},
	}
}

func openAndMigrateDB(ctx context.Context, cfg *config.Config) (*database.DB, error) {
	dbConn, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if err := database.Migrate(ctx, dbConn); err != nil {
		_ = dbConn.Close()
		return nil, err
	}
	return dbConn, nil
}

func seedFirstAdmin(ctx context.Context, dbConn *database.DB, cfg *config.Config, logger *slog.Logger) error {
	release, err := acquireSeedLock(ctx, dbConn)
	if err != nil {
		return err
	}
	defer release()

	tenants := pgorg.NewTenantRepo(dbConn)
	users := pgorg.NewUserRepo(dbConn)

	slug, err := tenantvo.NewSlug(bootstrap.DefaultTenantSlug)
	if err != nil {
		return err
	}
	foundTenant, err := tenants.BySlug(ctx, slug)
	switch {
	case err == nil:
		people, countErr := users.CountByTenant(ctx, foundTenant.ID())
		if countErr != nil {
			return fmt.Errorf("check default admin: %w", countErr)
		}
		if people > 0 {
			return completeDefaultAdmin(ctx, dbConn, users, foundTenant.ID(), cfg, logger)
		}
		return seedDefaultAdmin(ctx, dbConn, foundTenant.ID(), cfg, logger)
	case errors.Is(err, tenant.ErrTenantNotFound):
		return provisionDefaultTenant(ctx, dbConn, cfg, logger)
	default:
		return fmt.Errorf("check default tenant: %w", err)
	}
}

func completeDefaultAdmin(
	ctx context.Context, dbConn *database.DB, users *pgorg.UserRepo,
	tenantID tenantvo.TenantID, cfg *config.Config, logger *slog.Logger,
) error {
	email, err := uservo.NewEmail(bootstrap.DefaultAdminEmail)
	if err != nil {
		return fmt.Errorf("default admin email: %w", err)
	}
	found, err := users.ByEmail(ctx, tenantID, email)
	if errors.Is(err, user.ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check default admin: %w", err)
	}
	if found.Role() != uservo.RoleAdmin {
		return nil
	}
	_, err = pgauth.NewPasswordCredentialRepo(dbConn).ByUserID(ctx, found.ID())
	if err == nil {
		return nil
	}
	if !errors.Is(err, passwordcredential.ErrNotFound) {
		return fmt.Errorf("check the credential of the default admin: %w", err)
	}
	return seedDefaultAdmin(ctx, dbConn, tenantID, cfg, logger)
}

func acquireSeedLock(ctx context.Context, dbConn *database.DB) (func(), error) {
	seedConn, err := dbConn.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire seed conn: %w", err)
	}
	if _, err := seedConn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", seedAdvisoryLock); err != nil {
		_ = seedConn.Close()
		return nil, fmt.Errorf("acquire seed lock: %w", err)
	}
	return func() {
		_, _ = seedConn.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", seedAdvisoryLock)
		_ = seedConn.Close()
	}, nil
}

func provisionDefaultTenant(ctx context.Context, dbConn *database.DB, cfg *config.Config, logger *slog.Logger) error {
	password, generated, err := firstadmin.ResolvePassword(cfg.AdminPassword, rand.Reader)
	if err != nil {
		return err
	}
	handler := tenantprovision.NewHandler(newMembers(dbConn), pgauth.NewPasswordCredentialRepo(dbConn), argon2.New(rand.Reader))
	cmd, err := tenantprovision.NewCommand(
		bootstrap.DefaultTenantSlug, bootstrap.DefaultTenantDisplayName, bootstrap.DefaultAdminEmail,
		bootstrap.DefaultAdminDisplayName, password, time.Now().UTC())
	if err != nil {
		return err
	}
	if _, err := handler.Execute(ctx, cmd); err != nil {
		return err
	}
	logGeneratedPassword(logger, generated, password)
	return nil
}

func seedDefaultAdmin(
	ctx context.Context, dbConn *database.DB,
	tenantID tenantvo.TenantID, cfg *config.Config, logger *slog.Logger,
) error {
	password, generated, err := firstadmin.ResolvePassword(cfg.AdminPassword, rand.Reader)
	if err != nil {
		return err
	}
	handler := authcreateuser.NewHandler(newMembers(dbConn), pgauth.NewPasswordCredentialRepo(dbConn), argon2.New(rand.Reader))
	cmd, err := authcreateuser.NewCommand(
		tenantID.String(), bootstrap.DefaultAdminEmail, bootstrap.DefaultAdminDisplayName,
		uservo.RoleAdmin.String(), password, true, time.Now().UTC())
	if err != nil {
		return err
	}
	if _, err := handler.Execute(ctx, cmd); err != nil {
		return err
	}
	logGeneratedPassword(logger, generated, password)
	return nil
}

func logGeneratedPassword(logger *slog.Logger, generated bool, password string) {
	if generated {
		logger.Warn("GAVEL_ADMIN_PASSWORD not set; generated a one-time initial admin password, change it after first login",
			"admin_password", password)
	}
}

func buildAPIServer(dbConn *database.DB, cfg *config.Config, logger *slog.Logger) (*apiv1.Server, *auth.Middleware, *pgauth.SessionRepo) {
	members := newMembers(dbConn)
	sessionRepo := pgauth.NewSessionRepo(dbConn)
	credentialRepo := pgauth.NewPasswordCredentialRepo(dbConn)
	tokenRepo := pgauth.NewAPITokenRepo(dbConn)
	hasher := argon2.New(rand.Reader)
	secrets := crypto.NewSecretGenerator(rand.Reader)

	loginH := authlogin.NewHandler(context.Background(), members, credentialRepo, sessionRepo, hasher, secrets, time.Now)
	logoutH := authlogout.NewHandler(sessionRepo)
	changePwH := authchangepw.NewHandler(credentialRepo, sessionRepo, hasher, time.Now)
	createUserH := authcreateuser.NewHandler(members, credentialRepo, hasher)
	issueTokenH := authissuetoken.NewHandler(members, credentialRepo, tokenRepo, secrets)
	revokeTokenH := authrevoketoken.NewHandler(tokenRepo)
	listTokensH := authlistmytokens.NewHandler(pgauth.NewAPITokenFinder(dbConn))
	resolveH := authenticationv1.NewPrincipalResolver(authresolveprincipal.NewHandler(members, credentialRepo, sessionRepo, tokenRepo))
	people := newPeopleUseCases(dbConn, members, credentialRepo, sessionRepo, tokenRepo, hasher, listTokensH)

	cookie := auth.SessionCookie{Name: cfg.SessionCookie, Secure: cfg.SecureCookies, TTL: cfg.SessionTTL}
	authMw := auth.NewMiddleware(resolveH, cookie, time.Now, logger, authenticationv1.PasswordChangeGate{})

	coreProjectRepo := projectpostgres.NewRepository(dbConn)
	caseFileRepo := casefilepostgres.NewRepository(dbConn)
	pleadingRepo := pleadingpostgres.NewRepository(dbConn)
	gavelspaceRepo := gavelspacepostgres.NewRepository(dbConn)
	sourceBlobRepo := sourceblob.NewStorage(dbConn)
	fileCoverageStore := casefilepostgres.NewFileCoverageStore(dbConn)

	sqlCaseFileQuery := casefilepostgres.NewCaseFileFinder(dbConn)
	sqlFindingQuery := casefilepostgres.NewFindingFinder(dbConn)
	sqlProjectQuery := projectpostgres.NewProjectFinder(dbConn)
	sqlLatestAnalysisQuery := projectcasefileanalyses.New(latestanalyses.NewHandler(casefilepostgres.NewLatestAnalysisFinder(dbConn)))
	sqlProjectSearch := projectpostgres.NewProjectSearchFinder(dbConn)
	sqlCaseFileSearch := casefilepostgres.NewCaseFileSearchFinder(dbConn)
	sqlFindingSearch := casefilepostgres.NewFindingSearchFinder(dbConn)
	sqlPleadingQuery := pleadingpostgres.NewPleadingFinder(dbConn)
	sqlGavelspaceQuery := gavelspacepostgres.NewGavelspaceFinder(dbConn)

	baselineRepo := casefilepostgres.NewBaselineRepository(dbConn)
	judgingPolicies := projectpolicy.NewTranslator(getpolicy.NewHandler(coreProjectRepo))
	createCFH := createcasefile.NewHandler(caseFileRepo, judgingPolicies, createcasefile.WithLogger(logger))
	ingestEvH := ingestevidence.NewHandler(caseFileRepo, fileCoverageStore)
	recordBaselineH := recordbaseline.NewHandler(caseFileRepo, judgingPolicies, baselineRepo, recordbaseline.WithLogger(logger))
	finalizeH := finalize.NewHandler(caseFileRepo, judgingPolicies, baselineRepo, recordBaselineH, finalize.WithLogger(logger))
	createProjectH := projectcreate.NewHandler(coreProjectRepo)
	updateQGH := updatequalitygate.NewHandler(coreProjectRepo)
	adoptGateH := adoptinitialgate.NewHandler(coreProjectRepo)
	updateDefaultBranchH := updatedefaultbranch.NewHandler(coreProjectRepo)
	updateLangsH := updatelanguages.NewHandler(coreProjectRepo)
	gsCreateH := gscreate.NewHandler(gavelspaceRepo)
	gsProjects := projectcatalog.New(projectgetkeys.NewHandler(sqlProjectQuery), projectgetid.NewHandler(sqlProjectQuery))
	gsRegisterH := gsregisterproject.NewHandler(gavelspaceRepo, gsProjects)
	gsDeclareH := gsdeclare.NewHandler(gavelspaceRepo, gsProjects)
	gsDeleteH := gsdelete.NewHandler(gavelspaceRepo)
	gsRemoveH := gsremoveproject.NewHandler(gavelspaceRepo)
	latestVerdictH := latestverdicts.NewHandler(casefilepostgres.NewLatestVerdictFinder(dbConn))
	pleadingFileH := pleadingfile.NewHandler(pleadingRepo, pleadingjudgedruns.New(latestVerdictH))

	gavelspaceProjects := gavelspaceprojects.New(gsgetprojectids.NewHandler(sqlGavelspaceQuery))
	projectKeys := projectkeys.New(projectgetkeys.NewHandler(sqlProjectQuery))
	caseFileListH := casefilelist.NewHandler(sqlCaseFileQuery, gavelspaceProjects)
	caseFileGetH := casefileget.NewHandler(sqlCaseFileQuery)
	followedBranches := followedbranches.New(projectgetfollowedbranches.NewHandler(sqlProjectQuery))
	findingListH := findinglist.NewHandler(sqlFindingQuery, gavelspaceProjects, projectKeys, followedBranches)
	findingsHistoryH := findingshistory.NewHandler(casefilepostgres.NewFindingsHistoryFinder(dbConn), gavelspaceProjects, followedBranches, time.Now)
	searchH := searchquery.NewHandler(
		search.NewProjectSource(searchprojects.NewHandler(sqlProjectSearch)),
		search.NewCaseFileSource(searchcasefiles.NewHandler(sqlCaseFileSearch)),
		search.NewFindingSource(searchfindings.NewHandler(sqlFindingSearch)),
	)
	projectListH := projectlist.NewHandler(sqlProjectQuery, sqlLatestAnalysisQuery)
	projectGetH := projectgetbykey.NewHandler(sqlProjectQuery, sqlLatestAnalysisQuery)
	projectIDH := projectgetid.NewHandler(sqlProjectQuery)
	pleadingVerdicts := pleadingverdicts.New(latestVerdictH)
	pleadingKeys := pleadingprojectkeys.New(projectgetkeys.NewHandler(sqlProjectQuery))
	plListH := pleadinglist.NewHandler(sqlPleadingQuery, pleadinggavelspaces.New(gsgetprojectids.NewHandler(sqlGavelspaceQuery)), pleadingVerdicts, pleadingKeys)
	plGetH := pleadingget.NewHandler(sqlPleadingQuery, pleadingVerdicts, pleadingKeys)
	gsListH := gslist.NewHandler(sqlGavelspaceQuery)
	gsGetH := gsget.NewHandler(sqlGavelspaceQuery, projectrefs.New(projectgetsummaries.NewHandler(sqlProjectQuery, sqlLatestAnalysisQuery)))

	sourceProjectIDs := supportingprojectids.New(projectIDH)
	server := &apiv1.Server{
		CaseFileHandler: casefilev1.New(casefilev1.Deps{
			ListCaseFiles:    caseFileListH,
			GetCaseFile:      caseFileGetH,
			ListFindings:     findingListH,
			FindingsHistory:  findingsHistoryH,
			GetBaseline:      getbaseline.NewHandler(judgingPolicies, baselinefinder.New(baselineRepo)),
			CreateCaseFile:   createCFH,
			IngestEvidence:   ingestEvH,
			FinalizeCaseFile: finalizeH,
			Logger:           logger,
			ProjectIDs:       casefileprojectids.New(projectIDH),
			Now:              time.Now,
		}),
		GavelspaceHandler: gavelspacev1.New(gavelspacev1.Deps{
			ListGavelspaces:           gsListH,
			CreateGavelspace:          gsCreateH,
			GetGavelspace:             gsGetH,
			DeleteGavelspace:          gsDeleteH,
			DeclareGavelspace:         gsDeclareH,
			RegisterGavelspaceProject: gsRegisterH,
			RemoveGavelspaceProject:   gsRemoveH,
		}),
		AuthenticationHandler: authenticationv1.New(authenticationv1.Deps{
			Login:            loginH,
			Logout:           logoutH,
			ChangePassword:   changePwH,
			IssueToken:       issueTokenH,
			RevokeToken:      revokeTokenH,
			ListMyTokens:     listTokensH,
			CreateUser:       createUserH,
			ResetPassword:    people.reset,
			ListUserTokens:   people.listTokens,
			RevokeUserTokens: people.revokeTokens,
			Cookie:           cookie,
			DefaultTenant:    bootstrap.DefaultTenantSlug,
			Now:              time.Now,
		}),
		OrganizationHandler: people.organization,
		OpsHandler:          opsv1.New(),
		PleadingHandler: pleadingv1.New(pleadingv1.Deps{
			ListPleadings: plListH,
			GetPleading:   plGetH,
			FilePleading:  pleadingFileH,
			ProjectIDs:    pleadingprojectids.New(projectIDH),
		}),
		ProjectHandler: projectv1.New(projectv1.Deps{
			ListProjects:               projectListH,
			CreateProject:              createProjectH,
			GetProject:                 projectGetH,
			GetProjectID:               projectIDH,
			UpdateProjectLanguages:     updateLangsH,
			UpdateProjectQualityGate:   updateQGH,
			AdoptProjectQualityGate:    adoptGateH,
			UpdateProjectDefaultBranch: updateDefaultBranchH,
		}),
		SearchHandler: searchv1.New(searchv1.Deps{Search: searchH}),
		SourceHandler: sourcev1.New(sourcev1.Deps{
			GetSource: getsource.NewHandler(sourceProjectIDs, sourceBlobRepo,
				casefilecoverage.New(getfilecoverage.NewHandler(fileCoverageStore)),
				casefilefindings.New(findingsbyfile.NewHandler(sqlFindingQuery, projectKeys))),
			SaveSource: savesource.NewHandler(sourceProjectIDs, sourceBlobRepo),
		}),
	}
	return server, authMw, sessionRepo
}

func frontendHandler(logger *slog.Logger) http.Handler {
	frontendFS, err := frontend.Load()
	if err != nil {
		logger.Warn("frontend assets not found, serving API only", "err", err)
		return nil
	}
	return spa.Handler(frontendFS)
}

func serveHTTP(ctx context.Context, cfg *config.Config, router http.Handler, sessions *pgauth.SessionRepo, logger *slog.Logger) error {
	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: readHeaderTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	cleanupCtx, cleanupCancel := context.WithCancel(ctx)
	defer cleanupCancel()
	go runSessionCleanup(cleanupCtx, sessions, logger)

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("gavel listening", "addr", cfg.Addr)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		logger.ErrorContext(ctx, "server error", "err", err)
		return err
	case <-ctx.Done():
		logger.InfoContext(ctx, "shutting down")
	}

	cleanupCancel()
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	return httpSrv.Shutdown(shutdownCtx)
}

func runSessionCleanup(ctx context.Context, sessions *pgauth.SessionRepo, logger *slog.Logger) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			n, err := sessions.DeleteExpired(ctx, time.Now())
			if err != nil {
				logger.Error("session cleanup failed", "err", err)
			} else if n > 0 {
				logger.Info("expired sessions cleaned", "count", n)
			}
		case <-ctx.Done():
			return
		}
	}
}

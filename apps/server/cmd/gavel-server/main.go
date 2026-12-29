package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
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
	"github.com/usegavel/gavel/apps/server/internal/projectanalyses"
	searchv1 "github.com/usegavel/gavel/apps/server/internal/search/api"
	"github.com/usegavel/gavel/apps/server/internal/search/find"
	"github.com/usegavel/gavel/apps/server/internal/search/sources"
	authadmit "github.com/usegavel/gavel/core/authentication/application/admit"
	authchangepw "github.com/usegavel/gavel/core/authentication/application/changepassword"
	"github.com/usegavel/gavel/core/authentication/application/firstadministrator"
	authissuetoken "github.com/usegavel/gavel/core/authentication/application/issuetoken"
	authlistmytokens "github.com/usegavel/gavel/core/authentication/application/listmytokens"
	authlogin "github.com/usegavel/gavel/core/authentication/application/login"
	authlogout "github.com/usegavel/gavel/core/authentication/application/logout"
	"github.com/usegavel/gavel/core/authentication/application/removeexpiredsessions"
	authrevoketoken "github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/infrastructure/argon2"
	"github.com/usegavel/gavel/core/authentication/infrastructure/crypto"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	authenticationv1 "github.com/usegavel/gavel/core/authentication/userinterface/api"
	"github.com/usegavel/gavel/core/casefile/application/checkgavelspace"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/getsource"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/savesource"
	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/casefile/application/searchfindings"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	"github.com/usegavel/gavel/core/casefile/infrastructure/followedbranches"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceowner"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceprojects"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	casefileprojectids "github.com/usegavel/gavel/core/casefile/infrastructure/projectids"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectkeys"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	casefilev1 "github.com/usegavel/gavel/core/casefile/userinterface/api"
	sourcev1 "github.com/usegavel/gavel/core/casefile/userinterface/api/source"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/projectcatalog"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/projectrefs"
	"github.com/usegavel/gavel/core/organization/infrastructure/bootstrap"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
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
	gscreate "github.com/usegavel/gavel/core/project/application/gavelspace/create"
	gsdeclare "github.com/usegavel/gavel/core/project/application/gavelspace/declare"
	gsdelete "github.com/usegavel/gavel/core/project/application/gavelspace/deletegavelspace"
	gsget "github.com/usegavel/gavel/core/project/application/gavelspace/get"
	gsgetprojectids "github.com/usegavel/gavel/core/project/application/gavelspace/getprojectids"
	gslist "github.com/usegavel/gavel/core/project/application/gavelspace/list"
	gsownerofproject "github.com/usegavel/gavel/core/project/application/gavelspace/ownerofproject"
	gsregisterproject "github.com/usegavel/gavel/core/project/application/gavelspace/registerproject"
	gsremoveproject "github.com/usegavel/gavel/core/project/application/gavelspace/removeproject"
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
	gavelspacepostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	projectv1 "github.com/usegavel/gavel/core/project/userinterface/api"
	gavelspacev1 "github.com/usegavel/gavel/core/project/userinterface/api/gavelspace"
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

func groupArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath())
	}
	return nil
}

func showHelp(cmd *cobra.Command, _ []string) error {
	if err := cmd.Help(); err != nil {
		return fmt.Errorf("print the help of %s: %w", cmd.CommandPath(), err)
	}
	return nil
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
		Args:  cobra.NoArgs,
		Short: "Start the HTTP server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load the server configuration: %w", err)
			}

			logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
			dbConn, err := openAndMigrateDB(cmd.Context(), cfg, logger)
			if err != nil {
				return err
			}
			defer closeDatabase(logger, dbConn)

			if err := seedFirstAdmin(cmd.Context(), dbConn, cfg, logger); err != nil {
				return err
			}

			server, authMw, expiredSessions := buildAPIServer(dbConn, cfg, logger)
			router := apiv1.NewRouter(server, authMw, logger, frontendHandler(logger))
			return serveHTTP(cmd.Context(), cfg, router, expiredSessions, logger)
		},
	}
}

func migrateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "migrate",
		Args:  cobra.NoArgs,
		Short: "Apply pending migrations",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load the server configuration: %w", err)
			}
			logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
			dbConn, err := openAndMigrateDB(cmd.Context(), cfg, logger)
			if err != nil {
				return err
			}
			closeDatabase(logger, dbConn)
			return nil
		},
	}
}

func openAndMigrateDB(ctx context.Context, cfg *config.Config, logger *slog.Logger) (*database.DB, error) {
	dbConn, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect to the database of GAVEL_DATABASE_URL: %w", err)
	}
	if err := database.Migrate(ctx, dbConn, logger); err != nil {
		migrateErr := fmt.Errorf("migrate the database: %w", err)
		if closeErr := dbConn.Close(); closeErr != nil {
			return nil, errors.Join(migrateErr, fmt.Errorf("close the database: %w", closeErr))
		}
		return nil, migrateErr
	}
	return dbConn, nil
}

func closeDatabase(logger *slog.Logger, dbConn *database.DB) {
	if err := dbConn.Close(); err != nil {
		logger.Warn("close the database", "error", err)
	}
}

func seedFirstAdmin(ctx context.Context, dbConn *database.DB, cfg *config.Config, logger *slog.Logger) error {
	release, err := acquireSeedLock(ctx, dbConn)
	if err != nil {
		return err
	}
	defer func() {
		if releaseErr := release(); releaseErr != nil {
			logger.Warn("release the seed lock", "error", releaseErr)
		}
	}()

	password, generated, err := firstadmin.ResolvePassword(cfg.AdminPassword, rand.Reader)
	if err != nil {
		return fmt.Errorf("resolve the password of the first administrator: %w", err)
	}
	cmd, err := firstadministrator.NewCommand(
		bootstrap.DefaultTenantSlug, bootstrap.DefaultTenantDisplayName, bootstrap.DefaultAdminEmail,
		bootstrap.DefaultAdminDisplayName, password, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("seed the first administrator: %w", err)
	}
	result, err := newFirstAdministrator(dbConn).Execute(ctx, cmd)
	if err != nil {
		return fmt.Errorf("seed the first administrator: %w", err)
	}
	if result.Seeded {
		logGeneratedPassword(logger, generated, password)
	}
	return nil
}

func acquireSeedLock(ctx context.Context, dbConn *database.DB) (func() error, error) {
	seedConn, err := dbConn.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire seed conn: %w", err)
	}
	if _, err := seedConn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", seedAdvisoryLock); err != nil {
		lockErr := fmt.Errorf("acquire seed lock: %w", err)
		if closeErr := seedConn.Close(); closeErr != nil {
			return nil, errors.Join(lockErr, fmt.Errorf("close the seed conn: %w", closeErr))
		}
		return nil, lockErr
	}
	unlockCtx := context.WithoutCancel(ctx)
	return func() error {
		var unlockErr error
		if _, err := seedConn.ExecContext(unlockCtx, "SELECT pg_advisory_unlock($1)", seedAdvisoryLock); err != nil {
			unlockErr = fmt.Errorf("unlock the seed lock: %w", err)
		}
		if err := seedConn.Close(); err != nil {
			return errors.Join(unlockErr, fmt.Errorf("close the seed conn: %w", err))
		}
		return unlockErr
	}, nil
}

func logGeneratedPassword(logger *slog.Logger, generated bool, password string) {
	if generated {
		logger.Warn("GAVEL_ADMIN_PASSWORD not set; generated a one-time initial admin password, change it after first login",
			"admin_password", password)
	}
}

func buildAPIServer(dbConn *database.DB, cfg *config.Config, logger *slog.Logger) (*apiv1.Server, *auth.Middleware, *removeexpiredsessions.Handler) {
	members := newMembers(dbConn)
	sessionRepo := pgauth.NewSessionRepo(dbConn)
	credentialRepo := pgauth.NewPasswordCredentialRepo(dbConn)
	tokenRepo := pgauth.NewAPITokenRepo(dbConn)
	hasher := argon2.New(rand.Reader)
	secrets := crypto.NewSecretGenerator(rand.Reader)

	loginH := authlogin.NewHandler(context.Background(), members, credentialRepo, sessionRepo, hasher, secrets, time.Now)
	logoutH := authlogout.NewHandler(sessionRepo)
	changePwH := authchangepw.NewHandler(credentialRepo, hasher, time.Now)
	createUserH := newCreateUser(dbConn)
	issueTokenH := authissuetoken.NewHandler(members, credentialRepo, tokenRepo, secrets)
	revokeTokenH := authrevoketoken.NewHandler(tokenRepo)
	listTokensH := authlistmytokens.NewHandler(pgauth.NewAPITokenFinder(dbConn))
	resolveH := authenticationv1.NewPrincipalResolver(authadmit.NewHandler(members, credentialRepo, sessionRepo, tokenRepo, logger))
	people := newPeopleUseCases(dbConn, members, credentialRepo, tokenRepo, hasher, listTokensH)

	cookie := auth.SessionCookie{Name: cfg.SessionCookie, Secure: cfg.SecureCookies}
	authMw := auth.NewMiddleware(resolveH, cookie, time.Now, logger, authenticationv1.PasswordChangeGate{})

	coreProjectRepo := projectpostgres.NewRepository(dbConn)
	caseFileRepo := casefilepostgres.NewRepository(dbConn)
	pleadingRepo := pleadingpostgres.NewRepository(dbConn)
	gavelspaceRepo := gavelspacepostgres.NewGavelspaceRepository(dbConn)
	fileCoverageStore := casefilepostgres.NewFileCoverageStore(dbConn)
	sourceStore := casefilepostgres.NewSourceStore(dbConn)

	sqlCaseFileQuery := casefilepostgres.NewCaseFileFinder(dbConn)
	sqlFindingQuery := casefilepostgres.NewFindingFinder(dbConn)
	sqlProjectQuery := projectpostgres.NewProjectFinder(dbConn)
	sqlLatestAnalysisQuery := projectanalyses.New(latestanalyses.NewHandler(casefilepostgres.NewLatestAnalysisFinder(dbConn), followedbranches.New(projectgetfollowedbranches.NewHandler(sqlProjectQuery))))
	sqlProjectSearch := projectpostgres.NewProjectSearchFinder(dbConn)
	sqlCaseFileSearch := casefilepostgres.NewCaseFileSearchFinder(dbConn)
	sqlFindingSearch := casefilepostgres.NewFindingSearchFinder(dbConn)
	sqlPleadingQuery := pleadingpostgres.NewPleadingFinder(dbConn)
	sqlGavelspaceQuery := gavelspacepostgres.NewGavelspaceFinder(dbConn)

	baselineRepo := casefilepostgres.NewBaselineRepository(dbConn)
	judgingPolicies := projectpolicy.NewTranslator(getpolicy.NewHandler(projectpostgres.NewPolicyFinder(dbConn)))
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
	pleadingProjects := pleadingprojectids.New(projectgetid.NewHandler(sqlProjectQuery))
	pleadingFileH := pleadingfile.NewHandler(pleadingRepo, pleadingjudgedruns.New(latestVerdictH), pleadingProjects)

	gavelspaceProjects := gavelspaceprojects.New(gsgetprojectids.NewHandler(sqlGavelspaceQuery))
	projectKeys := projectkeys.New(projectgetkeys.NewHandler(sqlProjectQuery))
	projectIDH := projectgetid.NewHandler(sqlProjectQuery)
	projectIDs := casefileprojectids.New(projectIDH)
	gavelspaceCheck := checkgavelspace.NewHandler(gavelspaceowner.New(gsownerofproject.NewHandler(sqlGavelspaceQuery)), projectKeys)
	createCFH := createcasefile.NewHandler(caseFileRepo, judgingPolicies, gavelspaceCheck, createcasefile.WithLogger(logger))
	caseFileListH := casefilelist.NewHandler(sqlCaseFileQuery, gavelspaceProjects, projectIDs, projectKeys)
	caseFileGetH := casefileget.NewHandler(sqlCaseFileQuery, projectKeys)
	followedBranches := followedbranches.New(projectgetfollowedbranches.NewHandler(sqlProjectQuery))
	findingListH := findinglist.NewHandler(sqlFindingQuery, gavelspaceProjects, projectKeys, followedBranches)
	findingsHistoryH := findingshistory.NewHandler(casefilepostgres.NewFindingsHistoryFinder(dbConn), gavelspaceProjects, followedBranches, time.Now)
	searchH := find.NewHandler(
		sources.NewProjectSource(searchprojects.NewHandler(sqlProjectSearch)),
		sources.NewCaseFileSource(searchcasefiles.NewHandler(sqlCaseFileSearch, projectKeys)),
		sources.NewFindingSource(searchfindings.NewHandler(sqlFindingSearch, followedBranches, projectKeys)),
	)
	projectListH := projectlist.NewHandler(sqlProjectQuery, sqlLatestAnalysisQuery)
	projectGetH := projectgetbykey.NewHandler(sqlProjectQuery, sqlLatestAnalysisQuery)
	pleadingVerdicts := pleadingverdicts.New(latestVerdictH)
	pleadingKeys := pleadingprojectkeys.New(projectgetkeys.NewHandler(sqlProjectQuery))
	plListH := pleadinglist.NewHandler(sqlPleadingQuery, pleadinggavelspaces.New(gsgetprojectids.NewHandler(sqlGavelspaceQuery)), pleadingVerdicts, pleadingKeys, pleadingProjects)
	plGetH := pleadingget.NewHandler(sqlPleadingQuery, pleadingVerdicts, pleadingKeys)
	gsListH := gslist.NewHandler(sqlGavelspaceQuery)
	gsGetH := gsget.NewHandler(sqlGavelspaceQuery, projectrefs.New(projectgetsummaries.NewHandler(sqlProjectQuery, sqlLatestAnalysisQuery)))

	server := &apiv1.Server{
		CaseFileHandler: casefilev1.New(casefilev1.Deps{
			ListCaseFiles:    caseFileListH,
			GetCaseFile:      caseFileGetH,
			ListFindings:     findingListH,
			FindingsHistory:  findingsHistoryH,
			GetBaseline:      getbaseline.NewHandler(judgingPolicies, baselinefinder.New(baselineRepo), projectIDs, gavelspaceCheck),
			CreateCaseFile:   createCFH,
			IngestEvidence:   ingestEvH,
			FinalizeCaseFile: finalizeH,
			Logger:           logger,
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
			SessionTTL:       cfg.SessionTTL,
			DefaultTenant:    bootstrap.DefaultTenantSlug,
			Now:              time.Now,
		}),
		OrganizationHandler: people.organization,
		OpsHandler:          opsv1.New(),
		PleadingHandler: pleadingv1.New(pleadingv1.Deps{
			ListPleadings: plListH,
			GetPleading:   plGetH,
			FilePleading:  pleadingFileH,
		}),
		ProjectHandler: projectv1.New(projectv1.Deps{
			ListProjects:               projectListH,
			CreateProject:              createProjectH,
			GetProject:                 projectGetH,
			UpdateProjectLanguages:     updateLangsH,
			UpdateProjectQualityGate:   updateQGH,
			AdoptProjectQualityGate:    adoptGateH,
			UpdateProjectDefaultBranch: updateDefaultBranchH,
		}),
		SearchHandler: searchv1.New(searchv1.Deps{Search: searchH}),
		SourceHandler: sourcev1.New(sourcev1.Deps{
			GetSource:  getsource.NewHandler(sourceStore),
			SaveSource: savesource.NewHandler(sourceStore),
		}),
	}
	return server, authMw, removeexpiredsessions.NewHandler(sessionRepo)
}

func frontendHandler(logger *slog.Logger) http.Handler {
	frontendFS, err := frontend.Load()
	if err != nil {
		logger.Warn("frontend assets not found, serving API only", "err", err)
		return nil
	}
	return spa.Handler(frontendFS, logger)
}

func serveHTTP(ctx context.Context, cfg *config.Config, router http.Handler, expiredSessions *removeexpiredsessions.Handler, logger *slog.Logger) error {
	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           router,
		ReadHeaderTimeout: readHeaderTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	cleanupCtx, cleanupCancel := context.WithCancel(ctx)
	defer cleanupCancel()
	go runSessionCleanup(cleanupCtx, expiredSessions, logger)

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen on GAVEL_ADDR %q: %w", cfg.Addr, err)
	}
	logger.InfoContext(ctx, "gavel listening", "addr", listener.Addr().String())

	serverErr := make(chan error, 1)
	go func() {
		if err := httpSrv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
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
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shut the HTTP server down: %w", err)
	}
	return nil
}

func runSessionCleanup(ctx context.Context, expiredSessions *removeexpiredsessions.Handler, logger *slog.Logger) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			cmd, err := removeexpiredsessions.NewCommand(time.Now())
			if err != nil {
				logger.ErrorContext(ctx, "session cleanup failed", "err", err)
				continue
			}
			result, err := expiredSessions.Execute(ctx, cmd)
			if err != nil {
				logger.ErrorContext(ctx, "session cleanup failed", "err", err)
			} else if result.Removed > 0 {
				logger.InfoContext(ctx, "expired sessions cleaned", "count", result.Removed)
			}
		case <-ctx.Done():
			return
		}
	}
}

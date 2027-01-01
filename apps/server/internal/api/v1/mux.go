package v1

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	authenticationapi "github.com/usegavel/gavel/core/authentication/userinterface/api"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

const (
	maxBodyBytes       = 1 << 20
	maxIngestBodyBytes = 10 << 20
)

func NewMux(server gen.StrictServerInterface, authMiddleware *auth.Middleware, logger *slog.Logger) http.Handler {
	wrap := &gen.ServerInterfaceWrapper{
		Handler: gen.NewStrictHandlerWithOptions(server, nil, gen.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  requestErrorHandler(logger),
			ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(logger, database.IsUnstorableText),
		}),
		ErrorHandlerFunc:   badRequestProblem(logger),
		HandlerMiddlewares: nil,
	}

	router := chi.NewRouter()
	router.Use(httpx.RouteByEscapedPath)
	router.Use(httpx.RejectCrossOrigin(logger))
	router.Use(httpx.Recoverer(logger))
	router.Use(auth.ExposeRawRequest)
	router.Use(httpx.MaxBody(maxBodyBytes))
	router.NotFound(noSuchRoute(logger))
	router.MethodNotAllowed(methodNotAllowed(router, logger))

	router.Group(func(public chi.Router) {
		public.Get("/health", wrap.GetHealth)
		public.Post("/sessions", wrap.CreateSession)
	})

	router.Group(func(ownSession chi.Router) {
		ownSession.Use(authMiddleware.AuthenticateFor(authenticationapi.EndOwnSession))
		ownSession.Delete("/sessions/current", wrap.DeleteCurrentSession)
	})

	router.Group(func(ownProfile chi.Router) {
		ownProfile.Use(authMiddleware.AuthenticateFor(authenticationapi.ReadOwnProfile))
		ownProfile.Get("/me", wrap.GetMe)
	})

	router.Group(func(ownPassword chi.Router) {
		ownPassword.Use(authMiddleware.AuthenticateFor(authenticationapi.ChangeOwnPassword))
		ownPassword.Use(authMiddleware.Require(user.PermissionManageOwnCredentials))
		ownPassword.Post("/me/password", wrap.ChangeMyPassword)
	})

	router.Group(func(authed chi.Router) {
		authed.Use(authMiddleware.Authenticate)

		authed.Group(func(reader chi.Router) {
			reader.Use(authMiddleware.Require(user.PermissionViewResults))
			reader.Get("/me/tokens", wrap.ListMyTokens)
			reader.Get("/gavelspaces", wrap.ListGavelspaces)
			reader.Get("/gavelspaces/{name}", wrap.GetGavelspace)
			reader.Get("/projects", wrap.ListProjects)
			reader.Get("/projects/{key}/casefiles", wrap.ListProjectCaseFiles)
			reader.Get("/projects/{key}/pleadings", wrap.ListProjectPleadings)
			reader.Get("/pleadings", wrap.ListPleadings)
			reader.Get("/pleadings/{id}", wrap.GetPleading)
			reader.Get("/casefiles", wrap.ListCaseFiles)
			reader.Get("/casefiles/{id}", wrap.GetCaseFile)
			reader.Get("/casefiles/{id}/source", wrap.GetCaseFileSource)
			reader.Get("/findings", wrap.ListFindings)
			reader.Get("/findings/history", wrap.GetFindingsHistory)
			reader.Get("/search", wrap.Search)
		})

		authed.Group(func(submitter chi.Router) {
			submitter.Use(authMiddleware.Require(user.PermissionReadForJudging))
			submitter.Get("/projects/{key}", wrap.GetProject)
			submitter.Get("/projects/{key}/baseline", wrap.GetProjectBaseline)
		})

		authed.Group(func(credentials chi.Router) {
			credentials.Use(authMiddleware.Require(user.PermissionManageOwnCredentials))
			credentials.Post("/me/tokens", wrap.CreateMyToken)
			credentials.Delete("/me/tokens/{id}", wrap.DeleteMyToken)
		})

		authed.Group(func(ingest chi.Router) {
			ingest.Use(authMiddleware.Require(user.PermissionSubmitResults))
			ingest.Use(httpx.MaxBody(maxIngestBodyBytes))
			ingest.Post("/casefiles", wrap.CreateCaseFile)
			ingest.Post("/casefiles/{id}/evidence", wrap.IngestCaseFileEvidence)
			ingest.Post("/casefiles/{id}/finalize", wrap.FinalizeCaseFile)
			ingest.Post("/casefiles/{id}/source", wrap.UploadCaseFileSource)
		})

		authed.Group(func(pullRequest chi.Router) {
			pullRequest.Use(authMiddleware.Require(user.PermissionSubmitResults))
			pullRequest.Use(httpx.MaxBody(maxIngestBodyBytes))
			pullRequest.Post("/projects/{key}/pleadings", wrap.FileProjectPleading)
		})

		authed.Group(func(projectSync chi.Router) {
			projectSync.Use(authMiddleware.Require(user.PermissionSyncProjects))
			projectSync.Post("/projects", wrap.CreateProject)
			projectSync.Post("/projects/{key}/quality-gate", wrap.AdoptProjectQualityGate)
			projectSync.Post("/gavelspaces/{name}/declaration", wrap.DeclareGavelspace)
		})

		authed.Group(func(people chi.Router) {
			people.Use(authMiddleware.Require(user.PermissionManagePeople))
			people.Get("/admin/users", wrap.ListUsers)
			people.Post("/admin/users", wrap.CreateUser)
			people.Patch("/admin/users/{id}", wrap.UpdateUser)
			people.Post("/admin/users/{id}/password", wrap.SetUserPassword)
			people.Get("/admin/users/{id}/tokens", wrap.ListUserTokens)
			people.Delete("/admin/users/{id}/tokens", wrap.RevokeUserTokens)
		})

		authed.Group(func(admin chi.Router) {
			admin.Use(authMiddleware.Require(user.PermissionAdministerProjects))
			admin.Post("/gavelspaces", wrap.CreateGavelspace)
			admin.Delete("/gavelspaces/{name}", wrap.DeleteGavelspace)
			admin.Post("/gavelspaces/{name}/projects", wrap.RegisterGavelspaceProject)
			admin.Delete("/gavelspaces/{name}/projects/{project_id}", wrap.RemoveGavelspaceProject)
			admin.Put("/projects/{key}/quality-gate", wrap.UpdateProjectQualityGate)
			admin.Put("/projects/{key}/default-branch", wrap.UpdateProjectDefaultBranch)
			admin.Put("/projects/{key}/languages", wrap.UpdateProjectLanguages)
		})
	})

	return router
}

func badRequestProblem(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(writer http.ResponseWriter, req *http.Request, err error) {
		if writeErr := httpx.WriteProblem(writer, http.StatusBadRequest, httpx.Unreadable(err)); writeErr != nil {
			httpx.LogUndelivered(logger, req, writeErr)
		}
	}
}

func requestErrorHandler(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(writer http.ResponseWriter, req *http.Request, err error) {
		status, detail := http.StatusBadRequest, httpx.Unreadable(err)
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			status, detail = http.StatusRequestEntityTooLarge, "request body too large"
		}
		if writeErr := httpx.WriteProblem(writer, status, detail); writeErr != nil {
			httpx.LogUndelivered(logger, req, writeErr)
		}
	}
}

func noSuchRoute(logger *slog.Logger) http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		if err := httpx.WriteProblem(writer, http.StatusNotFound, "no such route"); err != nil {
			httpx.LogUndelivered(logger, req, err)
		}
	}
}

var allowedOrder = []string{http.MethodDelete, http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPatch, http.MethodPost, http.MethodPut}

func methodNotAllowed(router chi.Routes, logger *slog.Logger) http.HandlerFunc {
	return func(writer http.ResponseWriter, req *http.Request) {
		path := req.URL.Path
		if routed := chi.RouteContext(req.Context()); routed != nil && routed.RoutePath != "" {
			path = routed.RoutePath
		}
		var allowed []string
		for _, method := range allowedOrder {
			if router.Match(chi.NewRouteContext(), method, path) {
				allowed = append(allowed, method)
			}
		}
		writer.Header().Set("Allow", strings.Join(allowed, ", "))
		if err := httpx.WriteProblem(writer, http.StatusMethodNotAllowed, "this address does not answer "+req.Method); err != nil {
			httpx.LogUndelivered(logger, req, err)
		}
	}
}

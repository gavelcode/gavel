package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/apps/server/internal/platform/firstadmin"
	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/revokealltokens"
	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/application/setpassword"
	"github.com/usegavel/gavel/core/authentication/application/tokenstanding"
	"github.com/usegavel/gavel/core/authentication/infrastructure/argon2"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/application/changeemail"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func userCmd() *cobra.Command {
	command := &cobra.Command{
		Use:   "user",
		Short: "Manage users (operator-only)",
	}
	for _, sub := range []*cobra.Command{setPasswordCmd(), changeEmailCmd()} {
		sub.SilenceUsage = true
		command.AddCommand(sub)
	}
	return command
}

func changeEmailCmd() *cobra.Command {
	var tenantSlug, email, newEmail string
	command := &cobra.Command{
		Use:   "change-email",
		Short: "Give a user another email; their sessions and tokens stay",
		RunE: func(cmd *cobra.Command, _ []string) error {
			dbConn, logger, err := openOperatorDB(cmd.Context())
			if err != nil {
				return err
			}
			defer func() {
				if closeErr := dbConn.Close(); closeErr != nil {
					logger.Warn("close the database", "error", closeErr)
				}
			}()

			changeCmd, err := changeemail.NewCommand(tenantSlug, email, newEmail, time.Now().UTC())
			if err != nil {
				return fmt.Errorf("build the change-email command: %w", err)
			}
			result, err := changeemail.NewHandler(pgorg.NewTenantRepo(dbConn), pgorg.NewUserRepo(dbConn)).Execute(cmd.Context(), changeCmd)
			if err != nil {
				return fmt.Errorf("change the email: %w", err)
			}
			logger.Info("email changed", "tenant", tenantSlug, "user_id", result.UserID, "email", result.Email)
			return nil
		},
	}
	command.Flags().StringVar(&tenantSlug, "tenant", "", "slug of the tenant (required)")
	command.Flags().StringVar(&email, "email", "", "current email of the user, as it is stored (required)")
	command.Flags().StringVar(&newEmail, "new-email", "", "the new email, which must be free in the tenant (required)")
	mustMarkRequired(command, "tenant", "email", "new-email")
	return command
}

func setPasswordCmd() *cobra.Command {
	var tenantSlug, email, temporary string
	var revokeTokens bool
	command := &cobra.Command{
		Use:   "set-password",
		Short: "Replace a user's password with a temporary one that must be changed at the next login",
		RunE: func(cmd *cobra.Command, _ []string) error {
			dbConn, logger, err := openOperatorDB(cmd.Context())
			if err != nil {
				return err
			}
			defer func() {
				if closeErr := dbConn.Close(); closeErr != nil {
					logger.Warn("close the database", "error", closeErr)
				}
			}()

			chosen, generated, err := firstadmin.ResolvePassword(temporary, rand.Reader)
			if err != nil {
				return fmt.Errorf("resolve the temporary password: %w", err)
			}
			setCmd, err := setpassword.NewCommand(tenantSlug, email, chosen, time.Now().UTC())
			if err != nil {
				return fmt.Errorf("build the set-password command: %w", err)
			}
			handler := setpassword.NewHandler(
				newMembers(dbConn), pgauth.NewPasswordCredentialRepo(dbConn),
				pgauth.NewSessionRepo(dbConn), argon2.New(rand.Reader))
			result, err := handler.Execute(cmd.Context(), setCmd)
			if err != nil {
				return fmt.Errorf("set the password: %w", err)
			}

			if generated {
				logger.Warn("generated a one-time password; it must be changed at the next login", "password", chosen)
			}
			logger.Info("password set", "tenant", tenantSlug, "email", email, "user_id", result.UserID)
			return reportTokens(cmd.Context(), cmd.OutOrStdout(), dbConn, result.TenantID, result.UserID, revokeTokens)
		},
	}
	command.Flags().StringVar(&tenantSlug, "tenant", "", "slug of the tenant (required)")
	command.Flags().StringVar(&email, "email", "", "email of the user (required)")
	command.Flags().StringVar(&temporary, "password", "", "temporary password; generated and logged once if unset")
	command.Flags().BoolVar(&revokeTokens, "revoke-tokens", false, "also revoke the API tokens of the user, on hold or working")
	mustMarkRequired(command, "tenant", "email")
	return command
}

func reportTokens(ctx context.Context, out io.Writer, dbConn *database.DB, tenantID, userID string, revoke bool) error {
	standing, err := tokenStanding(ctx, dbConn, userID)
	if err != nil {
		return err
	}
	live := slices.Concat(standing.Working, standing.OnHold)
	if len(live) == 0 {
		if _, err = fmt.Fprintln(out, "no token on hold or working for this user"); err != nil {
			return fmt.Errorf("write the result: %w", err)
		}
		return nil
	}
	for _, token := range live {
		ends := "never ends"
		if token.ExpiresAt != nil {
			ends = "ends " + token.ExpiresAt.UTC().Format("2006-01-02")
		}
		if _, err := fmt.Fprintf(out, "  %s (%s…) scopes %s, %s\n", strconv.QuoteToGraphic(token.Name), token.Prefix, strings.Join(token.Scopes, ","), ends); err != nil {
			return fmt.Errorf("write the tokens of the user: %w", err)
		}
	}
	if !revoke {
		return explainTokens(out, standing)
	}
	revoker := revokealltokens.NewHandler(
		newMembers(dbConn), listmytokens.NewHandler(pgauth.NewAPITokenFinder(dbConn)), revoketoken.NewHandler(pgauth.NewAPITokenRepo(dbConn)))
	return revokeAll(ctx, out, revoker, tenantID, userID, time.Now().UTC())
}

func explainTokens(out io.Writer, standing tokenstanding.Result) error {
	if len(standing.OnHold) > 0 {
		if _, err := fmt.Fprintf(out, "%s: the tokens work again once the password is changed; pass --revoke-tokens to revoke them\n",
			plural(len(standing.OnHold), "token is on hold while the password is temporary", "tokens are on hold while the password is temporary")); err != nil {
			return fmt.Errorf("write the result: %w", err)
		}
	}
	if len(standing.Working) > 0 {
		if _, err := fmt.Fprintf(out, "%s; pass --revoke-tokens to revoke them\n",
			plural(len(standing.Working), "token still works", "tokens still work")); err != nil {
			return fmt.Errorf("write the result: %w", err)
		}
	}
	return nil
}

type tokenRevoker interface {
	Execute(ctx context.Context, command revokealltokens.Command) (revokealltokens.Result, error)
}

func revokeAll(ctx context.Context, out io.Writer, revoker tokenRevoker, tenantID, userID string, at time.Time) error {
	command, err := revokealltokens.NewCommand(tenantID, userID, at)
	if err != nil {
		return fmt.Errorf("build the command to revoke the tokens: %w", err)
	}
	result, err := revoker.Execute(ctx, command)
	if len(result.NotRevoked) == 0 {
		if err != nil {
			return fmt.Errorf("revoke the tokens: %w", err)
		}
		if _, writeErr := fmt.Fprintf(out, "revoked %s\n", plural(result.Revoked, "token", "tokens")); writeErr != nil {
			return fmt.Errorf("write the result: %w", writeErr)
		}
		return nil
	}
	notRevoked := make([]string, 0, len(result.NotRevoked))
	for _, token := range result.NotRevoked {
		notRevoked = append(notRevoked, strconv.QuoteToGraphic(token.Name))
	}
	failures := []error{err}
	if _, writeErr := fmt.Fprintf(out, "revoked %d of %s; not revoked: %s\n", result.Revoked,
		plural(result.Revoked+len(result.NotRevoked), "token", "tokens"), strings.Join(notRevoked, ", ")); writeErr != nil {
		failures = append(failures, fmt.Errorf("write the result: %w", writeErr))
	}
	return errors.Join(failures...)
}

func tokenStanding(ctx context.Context, dbConn *database.DB, userID string) (tokenstanding.Result, error) {
	handler := tokenstanding.NewHandler(
		newMembers(dbConn), pgauth.NewPasswordCredentialRepo(dbConn), pgauth.NewAPITokenRepo(dbConn),
		listmytokens.NewHandler(pgauth.NewAPITokenFinder(dbConn)))
	query, err := tokenstanding.NewQuery(userID, time.Now().UTC())
	if err != nil {
		return tokenstanding.Result{}, fmt.Errorf("build the query of the tokens of the user: %w", err)
	}
	result, err := handler.Execute(ctx, query)
	if err != nil {
		return tokenstanding.Result{}, fmt.Errorf("count the tokens of the user: %w", err)
	}
	return result, nil
}

func plural(count int, one, many string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, one)
	}
	return fmt.Sprintf("%d %s", count, many)
}

package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/apps/server/internal/platform/firstadmin"
	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/revokealltokens"
	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/application/setpassword"
	"github.com/usegavel/gavel/core/authentication/infrastructure/argon2"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func userCmd() *cobra.Command {
	command := &cobra.Command{
		Use:   "user",
		Short: "Manage users (operator-only)",
	}
	sub := setPasswordCmd()
	sub.SilenceUsage = true
	command.AddCommand(sub)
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
	command.Flags().BoolVar(&revokeTokens, "revoke-tokens", false, "also revoke the API tokens of the user that still work")
	mustMarkRequired(command, "tenant", "email")
	return command
}

const tokenPageSize = 100

func reportTokens(ctx context.Context, out io.Writer, dbConn *database.DB, tenantID, userID string, revoke bool) error {
	working, err := workingTokens(ctx, dbConn, userID)
	if err != nil {
		return err
	}
	if len(working) == 0 {
		if _, err = fmt.Fprintln(out, "no token still works for this user"); err != nil {
			return fmt.Errorf("write the result: %w", err)
		}
		return nil
	}
	for _, token := range working {
		ends := "never ends"
		if token.ExpiresAt != nil {
			ends = "ends " + token.ExpiresAt.UTC().Format("2006-01-02")
		}
		if _, err := fmt.Fprintf(out, "  %s (%s…) scopes %s, %s\n", strconv.QuoteToGraphic(token.Name), token.Prefix, strings.Join(token.Scopes, ","), ends); err != nil {
			return fmt.Errorf("write the tokens of the user: %w", err)
		}
	}
	if !revoke {
		if _, err = fmt.Fprintf(out, "%s: tokens stay valid when a password changes; pass --revoke-tokens to revoke them\n",
			plural(len(working), "token still works", "tokens still work")); err != nil {
			return fmt.Errorf("write the result: %w", err)
		}
		return nil
	}
	revoker := revokealltokens.NewHandler(
		newMembers(dbConn), listmytokens.NewHandler(pgauth.NewAPITokenFinder(dbConn)), revoketoken.NewHandler(pgauth.NewAPITokenRepo(dbConn)))
	return revokeAll(ctx, out, revoker, tenantID, userID, time.Now().UTC())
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

func workingTokens(ctx context.Context, dbConn *database.DB, userID string) ([]listmytokens.TokenSummary, error) {
	lister := listmytokens.NewHandler(pgauth.NewAPITokenFinder(dbConn))
	var working []listmytokens.TokenSummary
	for offset := 0; ; offset += tokenPageSize {
		query, err := listmytokens.NewQuery(userID, time.Now().UTC(), tokenPageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list the tokens of the user: %w", err)
		}
		page, err := lister.Execute(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("list the tokens of the user: %w", err)
		}
		for _, token := range page.Tokens {
			if !token.IsRevoked && !token.IsExpired {
				working = append(working, token)
			}
		}
		if offset+tokenPageSize >= page.Total {
			return working, nil
		}
	}
}

func plural(count int, one, many string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, one)
	}
	return fmt.Sprintf("%d %s", count, many)
}

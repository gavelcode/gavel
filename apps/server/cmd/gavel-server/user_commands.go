package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/apps/server/internal/platform/firstadmin"
	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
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
			defer func() { _ = dbConn.Close() }()

			chosen, generated, err := firstadmin.ResolvePassword(temporary, rand.Reader)
			if err != nil {
				return err
			}
			setCmd, err := setpassword.NewCommand(tenantSlug, email, chosen, time.Now().UTC())
			if err != nil {
				return err
			}
			handler := setpassword.NewHandler(
				newMembers(dbConn), pgauth.NewPasswordCredentialRepo(dbConn),
				pgauth.NewSessionRepo(dbConn), argon2.New(rand.Reader))
			result, err := handler.Execute(cmd.Context(), setCmd)
			if err != nil {
				return err
			}

			if generated {
				logger.Warn("generated a one-time password; it must be changed at the next login", "password", chosen)
			}
			logger.Info("password set", "tenant", tenantSlug, "email", email, "user_id", result.UserID)
			return reportTokens(cmd.Context(), cmd.OutOrStdout(), dbConn, result.UserID, revokeTokens)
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

func reportTokens(ctx context.Context, out io.Writer, dbConn *database.DB, userID string, revoke bool) error {
	working, err := workingTokens(ctx, dbConn, userID)
	if err != nil {
		return err
	}
	if len(working) == 0 {
		_, err = fmt.Fprintln(out, "no token still works for this user")
		return err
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
		_, err = fmt.Fprintf(out, "%s: tokens stay valid when a password changes; pass --revoke-tokens to revoke them\n",
			plural(len(working), "token still works", "tokens still work"))
		return err
	}
	revoker := revoketoken.NewHandler(pgauth.NewAPITokenRepo(dbConn))
	for _, token := range working {
		command, err := revoketoken.NewCommand(token.ID, userID, time.Now().UTC())
		if err != nil {
			return fmt.Errorf("revoke token %s: %w", strconv.QuoteToGraphic(token.Name), err)
		}
		if _, err := revoker.Execute(ctx, command); err != nil {
			return fmt.Errorf("revoke token %s: %w", strconv.QuoteToGraphic(token.Name), err)
		}
	}
	_, err = fmt.Fprintf(out, "revoked %s\n", plural(len(working), "token", "tokens"))
	return err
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
			return nil, err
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

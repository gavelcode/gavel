package main

import (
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
	"github.com/usegavel/gavel/core/authentication/application/setpassword"
	"github.com/usegavel/gavel/core/authentication/application/tokenstanding"
	"github.com/usegavel/gavel/core/authentication/infrastructure/argon2"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/application/changeemail"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
)

func userCmd() *cobra.Command {
	command := &cobra.Command{
		Use:   "user",
		Short: "Manage users (operator-only)",
		Args:  groupArgs,
		RunE:  showHelp,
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
		Args:  cobra.NoArgs,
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
				return refusal(logger, fmt.Errorf("change the email: %w", err))
			}
			if !result.Changed {
				logger.Info("email not changed: the person already has it", "tenant", tenantSlug, "user_id", result.UserID, "email", result.Email)
				return nil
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
		Args:  cobra.NoArgs,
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
			setCmd, err := setpassword.NewCommand(tenantSlug, email, chosen, revokeTokens, time.Now().UTC())
			if err != nil {
				return fmt.Errorf("build the set-password command: %w", err)
			}
			handler := setpassword.NewHandler(
				newMembers(dbConn), pgauth.NewPasswordCredentialRepo(dbConn),
				pgauth.NewSessionRepo(dbConn), argon2.New(rand.Reader),
				pgauth.NewAPITokenRepo(dbConn), pgauth.NewAPITokenFinder(dbConn), pgauth.NewPasswordOriginFinder(dbConn))
			result, err := handler.Execute(cmd.Context(), setCmd)
			if !result.PasswordStored {
				return refusal(logger, fmt.Errorf("set the password: %w", err))
			}

			if generated {
				logger.Warn("generated a one-time password; it must be changed at the next login", "password", chosen)
			}
			logger.Info("password set", "tenant", tenantSlug, "email", email, "user_id", result.UserID)
			reported := reportTokens(cmd.OutOrStdout(), result, revokeTokens)
			if err != nil {
				return errors.Join(fmt.Errorf("after the password was set: %w", err), reported)
			}
			return reported
		},
	}
	command.Flags().StringVar(&tenantSlug, "tenant", "", "slug of the tenant (required)")
	command.Flags().StringVar(&email, "email", "", "email of the user (required)")
	command.Flags().StringVar(&temporary, "password", "", "temporary password; generated and logged once if unset")
	command.Flags().BoolVar(&revokeTokens, "revoke-tokens", false, "also revoke every API token of the user that is not revoked nor expired, the refused ones included")
	mustMarkRequired(command, "tenant", "email")
	return command
}

func reportTokens(out io.Writer, result setpassword.Result, revoked bool) error {
	if !result.StandingKnown {
		if err := reportRevoked(out, result); err != nil {
			return err
		}
		if revoked {
			return writeLine(out, "the tokens of this user could not be counted; some may still be alive\n")
		}
		return writeLine(out, "the tokens of this user could not be counted\n")
	}
	standing := result.Standing
	left := slices.Concat(standing.Working, standing.OnHold, standing.Refused)
	asked := result.Revoked + len(result.NotRevoked)
	if asked == 0 && len(left) == 0 {
		return writeLine(out, "no token on hold or working for this user\n")
	}
	if err := reportRevoked(out, result); err != nil {
		return err
	}
	for _, token := range left {
		ends := "never ends"
		if token.ExpiresAt != nil {
			ends = "ends " + token.ExpiresAt.UTC().Format("2006-01-02")
		}
		if err := writeLine(out, "  %s (%s…) scopes %s, %s\n", strconv.QuoteToGraphic(token.Name), token.Prefix, strings.Join(token.Scopes, ","), ends); err != nil {
			return err
		}
	}
	if revoked {
		return nil
	}
	return explainTokens(out, standing)
}

func reportRevoked(out io.Writer, result setpassword.Result) error {
	if len(result.NotRevoked) > 0 {
		notRevoked := make([]string, 0, len(result.NotRevoked))
		for _, token := range result.NotRevoked {
			notRevoked = append(notRevoked, strconv.QuoteToGraphic(token.Name))
		}
		return writeLine(out, "revoked %d of %s; not revoked: %s\n", result.Revoked,
			plural(result.Revoked+len(result.NotRevoked), "token", "tokens"), strings.Join(notRevoked, ", "))
	}
	if result.Revoked > 0 {
		return writeLine(out, "revoked %s\n", plural(result.Revoked, "token", "tokens"))
	}
	return nil
}

func explainTokens(out io.Writer, standing tokenstanding.Result) error {
	if len(standing.OnHold) > 0 {
		if err := writeLine(out, "%s: the tokens work again once the password is changed; pass --revoke-tokens to revoke them\n",
			plural(len(standing.OnHold), "token is on hold while the password is temporary", "tokens are on hold while the password is temporary")); err != nil {
			return err
		}
	}
	if len(standing.Working) > 0 {
		if err := writeLine(out, "%s; pass --revoke-tokens to revoke them\n",
			plural(len(standing.Working), "token still works", "tokens still work")); err != nil {
			return err
		}
	}
	if len(standing.Refused) > 0 {
		return writeLine(out, "%s; they will work again when %s; pass --revoke-tokens to revoke them\n",
			plural(len(standing.Refused), "token is refused while the person or the organization is not active",
				"tokens are refused while the person or the organization is not active"), whatTheyWaitFor(standing.Missing))
	}
	return nil
}

func whatTheyWaitFor(missing tokenstanding.Missing) string {
	var needs []string
	if missing.PersonNotActive {
		needs = append(needs, "the person is active")
	}
	if missing.OrganizationNotActive {
		needs = append(needs, "the organization is active")
	}
	if missing.PasswordToChange {
		needs = append(needs, "the password has been changed")
	}
	if len(needs) < 2 {
		return strings.Join(needs, "")
	}
	return strings.Join(needs[:len(needs)-1], ", ") + " and " + needs[len(needs)-1]
}

func writeLine(out io.Writer, format string, args ...any) error {
	if _, err := fmt.Fprintf(out, format, args...); err != nil {
		return fmt.Errorf("write the result: %w", err)
	}
	return nil
}

func plural(count int, one, many string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, one)
	}
	return fmt.Sprintf("%d %s", count, many)
}

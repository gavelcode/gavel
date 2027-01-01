package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/apps/server/internal/platform/config"
	"github.com/usegavel/gavel/apps/server/internal/platform/firstadmin"
	tenantprovision "github.com/usegavel/gavel/core/authentication/application/provisiontenant"
	tenantactivate "github.com/usegavel/gavel/core/organization/application/tenant/activate"
	tenantsuspend "github.com/usegavel/gavel/core/organization/application/tenant/suspend"
	"github.com/usegavel/gavel/core/organization/infrastructure/bootstrap"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func tenantCmd() *cobra.Command {
	command := &cobra.Command{
		Use:   "tenant",
		Short: "Manage tenants (operator-only)",
		Args:  groupArgs,
		RunE:  showHelp,
	}
	for _, sub := range []*cobra.Command{provisionTenantCmd(), suspendTenantCmd(), activateTenantCmd()} {
		sub.SilenceUsage = true
		command.AddCommand(sub)
	}
	return command
}

func provisionTenantCmd() *cobra.Command {
	var tenantSlug, displayName, adminEmail, adminName, adminPassword string
	command := &cobra.Command{
		Use:   "provision",
		Args:  cobra.NoArgs,
		Short: "Provision a new tenant together with its first administrator",
		RunE: func(cmd *cobra.Command, _ []string) error {
			dbConn, logger, err := openOperatorDB(cmd.Context())
			if err != nil {
				return err
			}
			defer closeDatabase(logger, dbConn)

			password, generated, err := firstadmin.ResolvePassword(adminPassword, rand.Reader)
			if err != nil {
				return fmt.Errorf("resolve the password of the first administrator: %w", err)
			}

			handler := newProvisioning(dbConn)
			provisionCmd, err := tenantprovision.NewCommand(
				tenantSlug, displayName, adminEmail, adminName, password, time.Now().UTC())
			if err != nil {
				return fmt.Errorf("build the provision-tenant command: %w", err)
			}
			result, err := handler.Execute(cmd.Context(), provisionCmd)
			if err != nil {
				return refusal(logger, err)
			}

			if generated {
				logger.Warn("generated a one-time admin password; change it after first login",
					"admin_password", password)
			}
			logger.Info("tenant provisioned",
				"slug", tenantSlug, "tenant_id", result.TenantID, "admin_user_id", result.AdminUserID)
			logger.Info("people of this tenant sign in to the web by writing its slug in the Organization field",
				"organization", tenantSlug, "sign_in_link", "/login?organization="+tenantSlug)
			return nil
		},
	}
	command.Flags().StringVar(&tenantSlug, "slug", "", "unique slug for the tenant; people write it in the Organization field of the sign-in page (required)")
	command.Flags().StringVar(&displayName, "display-name", "", "human-readable tenant name (required)")
	command.Flags().StringVar(&adminEmail, "admin-email", "", "email of the first administrator (required)")
	command.Flags().StringVar(&adminName, "admin-name", bootstrap.DefaultAdminDisplayName, "display name of the first administrator")
	command.Flags().StringVar(&adminPassword, "admin-password", "", "admin password; generated and logged once if unset")
	mustMarkRequired(command, "slug", "display-name", "admin-email")
	return command
}

func suspendTenantCmd() *cobra.Command {
	var tenantSlug string
	command := &cobra.Command{
		Use:   "suspend",
		Args:  cobra.NoArgs,
		Short: "Suspend a tenant, blocking authentication for its users",
		RunE: func(cmd *cobra.Command, _ []string) error {
			dbConn, logger, err := openOperatorDB(cmd.Context())
			if err != nil {
				return err
			}
			defer closeDatabase(logger, dbConn)

			suspendCmd, err := tenantsuspend.NewCommand(tenantSlug, time.Now().UTC())
			if err != nil {
				return fmt.Errorf("build the suspend-tenant command: %w", err)
			}
			result, err := tenantsuspend.NewHandler(pgorg.NewTenantRepo(dbConn)).Execute(cmd.Context(), suspendCmd)
			if err != nil {
				return refusal(logger, err)
			}
			logger.Info("tenant suspended", "slug", tenantSlug, "tenant_id", result.TenantID)
			return nil
		},
	}
	command.Flags().StringVar(&tenantSlug, "slug", "", "slug of the tenant (required)")
	mustMarkRequired(command, "slug")
	return command
}

func activateTenantCmd() *cobra.Command {
	var tenantSlug string
	command := &cobra.Command{
		Use:   "activate",
		Args:  cobra.NoArgs,
		Short: "Reactivate a suspended tenant",
		RunE: func(cmd *cobra.Command, _ []string) error {
			dbConn, logger, err := openOperatorDB(cmd.Context())
			if err != nil {
				return err
			}
			defer closeDatabase(logger, dbConn)

			activateCmd, err := tenantactivate.NewCommand(tenantSlug, time.Now().UTC())
			if err != nil {
				return fmt.Errorf("build the activate-tenant command: %w", err)
			}
			result, err := tenantactivate.NewHandler(pgorg.NewTenantRepo(dbConn)).Execute(cmd.Context(), activateCmd)
			if err != nil {
				return refusal(logger, err)
			}
			logger.Info("tenant activated", "slug", tenantSlug, "tenant_id", result.TenantID)
			return nil
		},
	}
	command.Flags().StringVar(&tenantSlug, "slug", "", "slug of the tenant (required)")
	mustMarkRequired(command, "slug")
	return command
}

func openOperatorDB(ctx context.Context) (*database.DB, *slog.Logger, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, fmt.Errorf("load the server configuration: %w", err)
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	dbConn, err := openAndMigrateDB(ctx, cfg, logger)
	if err != nil {
		return nil, nil, err
	}
	return dbConn, logger, nil
}

func mustMarkRequired(command *cobra.Command, names ...string) {
	for _, flagName := range names {
		if err := command.MarkFlagRequired(flagName); err != nil {
			panic(fmt.Sprintf("mark the flag %q of %q as required: %v", flagName, command.Name(), err))
		}
	}
}

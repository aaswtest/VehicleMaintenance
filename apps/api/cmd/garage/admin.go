package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db/sqlcgen"
)

// The admin commands are deliberately a CLI rather than a role in the product.
//
// Phase 1 has no concept of an administrator: accounts own their own garage and
// nothing else, and there is no row in the schema that would grant authority over
// another account. Adding one would mean a privileged surface reachable over the
// network, which is a meaningful thing to get wrong and is not needed to validate
// a build. Here the authorization is possession of a shell and the database
// credentials — the operator is already trusted by definition, and the blast
// radius stops at the machine.
//
// A real in-product admin arrives with garage sharing in Phase 4 (MEMBERSHIP),
// where roles exist because the product genuinely needs them.

func adminUsage() string {
	return strings.TrimSpace(`
garage admin — operator tools

Usage:
  garage admin list                 List every account with its tier and vehicle count
  garage admin grant <email>        Give an account the lifetime unlock (removes the free-tier cap)
  garage admin revoke <email>       Return an account to the free tier
`)
}

func runAdmin(ctx context.Context, cfg config.Config, args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Println(adminUsage())
		return nil
	}

	store, err := db.Open(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer store.Close()

	switch args[0] {
	case "list":
		return adminList(ctx, store)
	case "grant":
		if len(args) < 2 {
			return usageErrorf("grant needs an email\n\n%s", adminUsage())
		}
		return adminSetTier(ctx, store, args[1], true)
	case "revoke":
		if len(args) < 2 {
			return usageErrorf("revoke needs an email\n\n%s", adminUsage())
		}
		return adminSetTier(ctx, store, args[1], false)
	default:
		return usageErrorf("unknown admin command %q\n\n%s", args[0], adminUsage())
	}
}

func adminList(ctx context.Context, store *db.Store) error {
	rows, err := store.ListAccountsWithEntitlement(ctx)
	if err != nil {
		return fmt.Errorf("list accounts: %w", err)
	}
	if len(rows) == 0 {
		fmt.Println("No accounts yet. Register one at /register.")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "EMAIL\tNAME\tTIER\tSOURCE\tVEHICLES\tCREATED")
	for _, row := range rows {
		name := row.DisplayName
		if name == "" {
			name = "—"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\t%s\n",
			row.Email, name, row.Tier, row.Source, row.VehicleCount,
			row.CreatedAt.Local().Format("2006-01-02"))
	}
	return w.Flush()
}

func adminSetTier(ctx context.Context, store *db.Store, email string, unlock bool) error {
	normalized := strings.ToLower(strings.TrimSpace(email))

	account, err := store.GetAccountByEmail(ctx, normalized)
	if err != nil {
		if db.IsNotFound(err) {
			// A mistyped address, not a system failure — print it plainly.
			return usageErrorf("no account with email %q\n\nRun `garage admin list` to see the accounts that exist.", normalized)
		}
		return fmt.Errorf("look up account: %w", err)
	}

	params := sqlcgen.UpsertEntitlementParams{AccountID: account.ID}
	if unlock {
		now := time.Now()
		params.Tier = "lifetime"
		// 'manual' rather than 'stripe': a grant made from the shell must stay
		// distinguishable from a real purchase in any later reconciliation.
		params.Source = "manual"
		params.ExternalRef = "admin-cli"
		params.UnlockedAt = &now
	} else {
		params.Tier = "free"
		params.Source = "none"
		params.ExternalRef = ""
	}

	if _, err := store.UpsertEntitlement(ctx, params); err != nil {
		return fmt.Errorf("update entitlement: %w", err)
	}

	if unlock {
		fmt.Printf("%s now has the lifetime unlock.\n", normalized)
	} else {
		fmt.Printf("%s is back on the free tier.\n", normalized)
	}
	return nil
}

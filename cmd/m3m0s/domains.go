package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/rafaelvieiras/m3m0s/internal/client"
)

const domainsUsage = `usage:
  m3m0s domains list [--json]
  m3m0s domains remap --from <domain> --to <domain> [--dry-run]

  list    every domain with its active, soft-deleted, oldest and newest memory
  remap   move all memories of one domain to another (the old name is kept as
          metadata.origin_domain). A wrong domain cannot be re-attributed by a
          rule, because nothing in the row says which project it belongs to; the
          remap is explicit so a memory is never rewritten by a guess.`

// runDomains is `m3m0s domains` (#54): inventory and remap of the domains a
// wrong derivation created in the past (a worktree instance named after a
// uuid, for example).
func runDomains(ctx context.Context, args []string) error {
	return domainsMain(ctx, client.NewFromEnv(), os.Stdout, os.Stderr, args)
}

func domainsMain(ctx context.Context, c *client.Client, out, errOut io.Writer, args []string) error {
	if len(args) == 0 {
		return errors.New(domainsUsage)
	}
	switch args[0] {
	case "list":
		return domainsList(ctx, c, out, errOut, args[1:])
	case "remap":
		return domainsRemap(ctx, c, out, errOut, args[1:])
	default:
		return errors.New(domainsUsage)
	}
}

func domainsList(ctx context.Context, c *client.Client, out, errOut io.Writer, args []string) error {
	fs := flag.NewFlagSet("domains list", flag.ContinueOnError)
	fs.SetOutput(errOut)
	jsonOut := fs.Bool("json", false, "print the raw response as JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	resp, err := c.Domains(ctx)
	if err != nil {
		return err
	}
	if *jsonOut {
		b, err := json.MarshalIndent(resp, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, string(b))
		return err
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "MEMORIES\tDELETED\tOLDEST\tNEWEST\tDOMAIN")
	for _, d := range resp.Domains {
		oldest, newest := "—", "—"
		if d.Oldest != nil {
			oldest = d.Oldest.Local().Format("2006-01-02")
		}
		if d.Newest != nil {
			newest = d.Newest.Local().Format("2006-01-02")
		}
		_, _ = fmt.Fprintf(tw, "%d\t%d\t%s\t%s\t%s\n", d.Count, d.SoftDeleted, oldest, newest, d.Domain)
	}
	return tw.Flush()
}

func domainsRemap(ctx context.Context, c *client.Client, out, errOut io.Writer, args []string) error {
	fs := flag.NewFlagSet("domains remap", flag.ContinueOnError)
	fs.SetOutput(errOut)
	from := fs.String("from", "", "domain to move the memories out of")
	to := fs.String("to", "", "domain to move the memories into")
	dryRun := fs.Bool("dry-run", false, "report what would move without changing anything")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *from == "" || *to == "" {
		return errors.New("domains remap: --from and --to are required\n\n" + domainsUsage)
	}
	res, err := c.RemapDomain(ctx, *from, *to, *dryRun)
	if err != nil {
		return err
	}
	if res.DryRun {
		_, err = fmt.Fprintf(out, "dry run: %d memories would move from %s to %s (nothing changed)\n",
			res.Matched, res.From, res.To)
		return err
	}
	_, err = fmt.Fprintf(out, "moved %d of %d memories from %s to %s\n", res.Moved, res.Matched, res.From, res.To)
	if res.Matched > res.Moved {
		_, _ = fmt.Fprintf(errOut, "m3m0s domains remap: %d memories were skipped (moved or deleted while the remap ran); run it again\n",
			res.Matched-res.Moved)
	}
	return err
}

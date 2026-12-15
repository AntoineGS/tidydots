package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/AntoineGS/tidydots/internal/audit"
	"github.com/spf13/cobra"
)

const (
	auditClear  = "clear"
	auditManage = "manage"
)

type auditOpener func(*cobra.Command) (*audit.Session, error)
type auditReviewer func(*cobra.Command, *audit.Session) error

func newAuditCommand(open auditOpener, review auditReviewer) *cobra.Command {
	root := &cobra.Command{Use: "audit", Short: "Compare explicit Arch packages with the selected workspace"}
	list := &cobra.Command{Use: "packages", Short: "Show unexplained and deferred packages on this Arch host"}
	for _, c := range []*cobra.Command{root, list} {
		var asJSON, all, tui bool
		c.Args = cobra.NoArgs
		c.Flags().BoolVar(&asJSON, "json", false, "Print the complete report as JSON")
		c.Flags().BoolVar(&all, "all", false, "List every explicit package")
		c.Flags().BoolVar(&tui, "tui", false, "Review findings interactively (new decisions record this hostname)")
		c.MarkFlagsMutuallyExclusive("json", "all", "tui")
		c.RunE = func(cmd *cobra.Command, _ []string) error {
			s, err := open(cmd)
			if err != nil {
				return err
			}
			if tui {
				return review(cmd, s)
			}
			r, err := s.Report()
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(r)
			}
			return printAudit(cmd.OutOrStdout(), r, cmd == list, all)
		}
	}
	for _, action := range []string{auditManage, "baseline", "ignore", "defer", auditClear} {
		list.AddCommand(auditEditCommand(open, action))
	}
	root.AddCommand(list)
	return root
}

func auditEditCommand(open auditOpener, action string) *cobra.Command {
	d := audit.Decision{Action: action}
	c := &cobra.Command{Use: action + " NAME", Short: map[string]string{
		auditManage: "Add a regular application (no installation)",
		"baseline":  "Mark as supplied by the base install",
		"ignore":    "Exclude an intentional exception",
		"defer":     "Keep a decision in the review queue",
		auditClear:  "Remove an active audit rule, not an application",
	}[action], Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		s, err := open(cmd)
		if err != nil {
			return err
		}
		d.Name = args[0]
		d.ReasonSet = cmd.Flags().Changed("reason")
		note, err := s.Decide(cmd.Context(), d, dryRun)
		if err != nil {
			return err
		}
		if dryRun {
			note = "Dry run: " + note
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), note)
		return err
	}}
	c.Flags().StringVar(&d.Owner, "owner", "", "Required: public or private repository")
	if action != auditClear {
		c.Flags().StringVar(&d.When, "when", "", "New condition matching this host (default records OS, distro and hostname)")
		c.Flags().StringVar(&d.Reason, "reason", "", "Reason or application description")
	}
	if action == auditManage {
		c.Flags().StringVar(&d.Manager, "manager", "", "Available manager: pacman, paru or yay")
	}
	return c
}

func auditCell(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func printAudit(out io.Writer, r audit.Report, findings, all bool) error {
	var w strings.Builder
	fmt.Fprintf(&w, "%d installed, %d explicit: %d managed, %d dependency, %d baseline, %d ignored, %d deferred, %d unexplained\n", r.Installed, r.Explicit, r.Counts[audit.Managed], r.Counts[audit.Dependency], r.Counts[audit.Baseline], r.Counts[audit.Ignored], r.Counts[audit.Deferred], r.Counts[audit.Unexplained])
	fmt.Fprintf(&w, "%d unmatched targets, %d warnings\n", len(r.Missing), len(r.Warnings))
	if !all && !findings {
		fmt.Fprintln(&w, "Run 'tidydots audit packages' for findings or add --tui to review.")
		return writeAuditTable(out, w.String())
	}
	for _, t := range r.Missing {
		fmt.Fprintf(&w, "Unmatched: %s (%s, %s via %s)\n", auditCell(t.Name), t.Owner, auditCell(t.App), auditCell(t.Manager))
	}
	for _, msg := range r.Warnings {
		fmt.Fprintln(&w, "Warning:", auditCell(msg))
	}
	fmt.Fprintln(&w, "PACKAGE\tSTATE\tSOURCE\tOWNER\tVIA\tAPP / REASON")
	for _, p := range r.Packages {
		if !all && p.State != audit.Unexplained && p.State != audit.Deferred {
			continue
		}
		fmt.Fprintf(&w, "%s\t%s\t%s\t%s\t%s\t%s\n", auditCell(p.Name), p.State, p.Source, p.Owner, auditCell(p.Via), auditCell(p.Reason))
	}
	return writeAuditTable(out, w.String())
}
func writeAuditTable(out io.Writer, data string) error {
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	if _, err := io.WriteString(w, data); err != nil {
		return err
	}
	return w.Flush()
}

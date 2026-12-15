package main

import (
	"fmt"

	"github.com/AntoineGS/tidydots/internal/audit"
	"github.com/AntoineGS/tidydots/internal/audit/arch"
	"github.com/AntoineGS/tidydots/internal/config"
	"github.com/AntoineGS/tidydots/internal/platform"
	"github.com/AntoineGS/tidydots/internal/tui/auditview"
	"github.com/spf13/cobra"
)

func openAuditSession(cmd *cobra.Command) (*audit.Session, error) {
	if osOverride != "" {
		return nil, fmt.Errorf("audit uses the live platform; --os is not supported")
	}
	plat := platform.Detect()
	if plat.OS != platform.OSLinux || plat.Distro != "arch" {
		return nil, fmt.Errorf("package audit requires a live Arch Linux host")
	}
	metadata, metadataErr := config.LoadAppConfigMetadata()
	root, err := cliPublicRoot(metadata, metadataErr)
	if err != nil {
		return nil, err
	}
	pending, err := pendingTransactionsForCLICommand(cmd, root, metadata)
	if err != nil {
		return nil, err
	}
	w, err := loadSelectedCLIWorkspace(root, selectCLIPrivateRoot(metadata), pending)
	if err != nil {
		return nil, err
	}
	inv, err := arch.Discover(cmd.Context())
	if err != nil {
		return nil, fmt.Errorf("discovering Arch packages: %w", err)
	}
	s := &audit.Session{Workspace: w, Platform: plat, Managers: convertToPackageManagers(platform.DetectAvailableManagers()), Inventory: make([]audit.Package, 0, len(inv))}
	for _, p := range inv {
		s.Inventory = append(s.Inventory, audit.Package{Name: p.Name, Explicit: p.Explicit, Foreign: p.Foreign, Depends: p.Depends, Provides: p.Provides})
	}
	return s, nil
}

func reviewPackages(cmd *cobra.Command, s *audit.Session) error {
	for {
		r, err := s.Report()
		if err != nil {
			return err
		}
		rows := make([]auditview.Row, 0, len(r.Packages))
		for _, p := range r.Packages {
			rows = append(rows, auditview.Row{Name: p.Name, State: p.State, Source: p.Source, Owner: p.Owner, Reason: auditCell(p.Reason)})
		}
		var note string
		err = auditview.Run(rows, len(s.Workspace.Repositories) > 1, dryRun, func(d auditview.Decision) error {
			var applyErr error
			note, applyErr = s.Decide(cmd.Context(), audit.Decision{
				Name: d.Name, Action: d.Action, Owner: d.Owner, Reason: d.Reason,
				ReasonSet: d.Action != auditClear && d.Action != auditManage,
			}, dryRun)
			return applyErr
		})
		if err != nil || note == "" {
			return err
		}
		if dryRun {
			note = "Dry run: " + note
		}
		if _, err := fmt.Fprintln(cmd.OutOrStdout(), note); err != nil || dryRun {
			return err
		}
	}
}

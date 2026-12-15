package workspace

import (
	"context"
	"slices"

	"github.com/AntoineGS/tidydots/internal/config"
)

// SavePackageRules persists one owner's rules via the normal journaled
// document path. No merged applications or other owner's rules are serialized.
func (w *Workspace) SavePackageRules(ctx context.Context, role Role, rules []config.PackageRule, dryRun bool) error {
	repo, err := w.Repository(role)
	if err != nil {
		return err
	}
	if err := w.ValidateFresh(); err != nil {
		return err
	}
	cfg := cloneConfig(repo.Config)
	cfg.Audit.Packages = slices.Clone(rules)
	if err := w.validateCandidate(repo, cfg); err != nil {
		return err
	}
	if dryRun {
		return nil
	}
	return w.saveRepositoryConfig(ctx, repo, cfg)
}

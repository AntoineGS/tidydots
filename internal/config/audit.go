package config

import (
	"fmt"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// AuditConfig records inventory policy, never additional install steps.
type AuditConfig struct {
	Packages []PackageRule `yaml:"packages,omitempty"`
}

// UnmarshalYAML prevents a misspelled provider from silently losing policy.
func (a *AuditConfig) UnmarshalYAML(node *yaml.Node) error {
	type plain AuditConfig
	for i := 0; i < len(node.Content); i += 2 {
		if node.Content[i].Value != "packages" {
			return fmt.Errorf("unknown audit field %q", node.Content[i].Value)
		}
	}
	return node.Decode((*plain)(a))
}

// PackageRule applies to an installed package name, not an application label.
type PackageRule struct {
	Name   string `yaml:"name"`
	Action string `yaml:"action"`
	When   string `yaml:"when,omitempty"`
	Reason string `yaml:"reason,omitempty"`
}

// UnmarshalYAML rejects typos that could silently widen a host-specific rule.
func (r *PackageRule) UnmarshalYAML(node *yaml.Node) error {
	type plain PackageRule
	for i := 0; i < len(node.Content); i += 2 {
		switch node.Content[i].Value {
		case "name", "action", "when", "reason":
		default:
			return fmt.Errorf("unknown package audit field %q", node.Content[i].Value)
		}
	}
	return node.Decode((*plain)(r))
}

func validateAudit(a AuditConfig) []error {
	var errs []error
	seen := make(map[[2]string]bool)
	for i, r := range a.Packages {
		key := [2]string{r.Name, strings.TrimSpace(r.When)}
		if strings.TrimSpace(r.Name) == "" || strings.IndexFunc(r.Name+r.Reason, unicode.IsControl) >= 0 || seen[key] {
			errs = append(errs, fmt.Errorf("%w: invalid or duplicate audit.packages[%d]", ErrInvalidConfig, i))
		}
		seen[key] = true
		switch r.Action {
		case "baseline", "ignore", "defer":
		default:
			errs = append(errs, fmt.Errorf("%w: audit.packages[%d] action must be baseline, ignore or defer", ErrInvalidConfig, i))
		}
	}
	return errs
}

package config

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is the main configuration structure
type Config struct {
	Version         int           `yaml:"version"`
	BackupRoot      string        `yaml:"-"`
	Hostnames       []string      `yaml:"hostnames,omitempty"`
	DefaultManager  string        `yaml:"default_manager,omitempty"`
	ManagerPriority []string      `yaml:"manager_priority,omitempty"`
	Audit           AuditConfig   `yaml:"audit,omitempty"`
	Applications    []Application `yaml:"applications,omitempty"`
}

// URLInstallSpec defines URL-based installation
type URLInstallSpec struct {
	URL     string `yaml:"url"`
	Command string `yaml:"command"`          // Use {file} as placeholder for downloaded file
	Binary  string `yaml:"binary,omitempty"` // Optional executable for installed status
}

// Load reads and parses the configuration file from the given path.
// It supports both v2 and v3 configuration formats, returning an error
// if the version is unsupported or if the file cannot be read or parsed.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path) //nolint:gosec // path is from user config, intentional
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}
	return Parse(data)
}

// Parse validates a configuration from an immutable byte snapshot.
func Parse(data []byte) (*Config, error) {
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config file: %w", err)
	}

	if cfg.Version == 0 {
		cfg.Version = 3
	}

	if cfg.Version != 3 {
		return nil, fmt.Errorf("unsupported config version %d (expected 3)", cfg.Version)
	}

	if validationErrs := ValidateConfig(&cfg); len(validationErrs) > 0 {
		return nil, fmt.Errorf("validating config: %w", errors.Join(validationErrs...))
	}

	return &cfg, nil
}

// ExpandPaths expands environment variables and tilde (~) in all path fields
// of the configuration, including backup paths, target paths, and file paths.
func (c *Config) ExpandPaths(envVars map[string]string) {
	// Expand Applications
	for i := range c.Applications {
		for j := range c.Applications[i].Entries {
			c.Applications[i].Entries[j].Backup = ExpandPath(c.Applications[i].Entries[j].Backup, envVars)
			for k, v := range c.Applications[i].Entries[j].Targets {
				c.Applications[i].Entries[j].Targets[k] = ExpandPath(v, envVars)
			}

			for k := range c.Applications[i].Entries[j].Files {
				c.Applications[i].Entries[j].Files[k] = ExpandPath(c.Applications[i].Entries[j].Files[k], envVars)
			}
		}
	}
}

// GetFilteredApplications returns applications filtered by when expressions.
// Silent on evaluation errors — prefer GetFilteredApplicationsWithLogger.
func (c *Config) GetFilteredApplications(renderer PathRenderer) []Application {
	return c.GetFilteredApplicationsWithLogger(renderer, nil)
}

// GetFilteredApplicationsWithLogger is like GetFilteredApplications but logs
// when-expression render errors at warn level to the supplied logger.
func (c *Config) GetFilteredApplicationsWithLogger(renderer PathRenderer, logger *slog.Logger) []Application {
	result := make([]Application, 0, len(c.Applications))

	for _, app := range c.Applications {
		if EvaluateWhenWithLogger(app.When, renderer, logger) {
			result = append(result, app)
		}
	}

	return result
}

// FilterSubEntries returns sub-entries filtered by when expressions.
// Silent on evaluation errors — prefer FilterSubEntriesWithLogger.
func FilterSubEntries(entries []SubEntry, renderer PathRenderer) []SubEntry {
	return FilterSubEntriesWithLogger(entries, renderer, nil)
}

// FilterSubEntriesWithLogger is like FilterSubEntries but logs when-expression
// render errors at warn level to the supplied logger.
func FilterSubEntriesWithLogger(entries []SubEntry, renderer PathRenderer, logger *slog.Logger) []SubEntry {
	result := make([]SubEntry, 0, len(entries))
	for _, entry := range entries {
		if EvaluateWhenWithLogger(entry.When, renderer, logger) {
			result = append(result, entry)
		}
	}
	return result
}

// GetAllSubEntries returns all sub-entries from all applications filtered by when expressions
func (c *Config) GetAllSubEntries(renderer PathRenderer) []SubEntry {
	apps := c.GetFilteredApplications(renderer)

	filteredEntries := make([][]SubEntry, len(apps))
	// Count exact size to prevent slice growth
	totalEntries := 0
	for i, app := range apps {
		filteredEntries[i] = FilterSubEntries(app.Entries, renderer)
		totalEntries += len(filteredEntries[i])
	}

	result := make([]SubEntry, 0, totalEntries)
	for _, entries := range filteredEntries {
		result = append(result, entries...)
	}

	return result
}

// GetAllConfigSubEntries returns only config type sub-entries from filtered applications
func (c *Config) GetAllConfigSubEntries(renderer PathRenderer) []SubEntry {
	apps := c.GetFilteredApplications(renderer)

	filteredEntries := make([][]SubEntry, len(apps))
	totalEntries := 0
	for i, app := range apps {
		filteredEntries[i] = FilterSubEntries(app.Entries, renderer)
		for _, entry := range filteredEntries[i] {
			if entry.IsConfig() {
				totalEntries++
			}
		}
	}

	result := make([]SubEntry, 0, totalEntries)
	for _, entries := range filteredEntries {
		for _, entry := range entries {
			if entry.IsConfig() {
				result = append(result, entry)
			}
		}
	}

	return result
}

// GetFilteredPackages returns applications with packages, filtered by when expressions
func (c *Config) GetFilteredPackages(renderer PathRenderer) []Application {
	apps := c.GetFilteredApplications(renderer)
	result := make([]Application, 0, len(apps))

	for _, app := range apps {
		if app.HasPackage() {
			result = append(result, app)
		}
	}

	return result
}

// PathRenderer renders template strings. Used to inject the template engine
// into config path expansion without creating a circular dependency.
// The name parameter in RenderString is used for error context in template
// parse failures.
type PathRenderer interface {
	RenderString(name, tmplStr string) (string, error)
}

// ExpandPathWithTemplate first renders any Go template expressions in the path,
// then performs standard ~ and env var expansion. If the path contains no {{ delimiters,
// it falls back directly to ExpandPath for backward compatibility.
func ExpandPathWithTemplate(path string, envVars map[string]string, renderer PathRenderer) string {
	if path == "" || renderer == nil || !strings.Contains(path, "{{") {
		return ExpandPath(path, envVars)
	}

	rendered, err := renderer.RenderString("path", path)
	if err != nil {
		slog.Warn("template rendering failed, falling back to path expansion", "path", path, "error", err)
		return ExpandPath(path, envVars)
	}

	return ExpandPath(rendered, envVars)
}

// ExpandPath expands ~ and environment variables in a single path.
// This should be used when a path is needed for file operations.
// The path is kept unexpanded in the config to maintain portability.
func ExpandPath(path string, envVars map[string]string) string {
	if path == "" {
		return path
	}

	// Expand ~ to home directory
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			path = filepath.Join(home, path[2:])
		}
	} else if path == "~" {
		home, err := os.UserHomeDir()
		if err == nil {
			path = home
		}
	}

	// Expand environment variables from the provided map
	for key, value := range envVars {
		path = strings.ReplaceAll(path, "$"+key, value)
	}

	// Also expand standard environment variables
	path = os.ExpandEnv(path)

	return path
}

// Save writes the config to the specified file path
func Save(cfg *Config, path string) error {
	data, err := marshalYAML(cfg)
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}

	// Use 0600 permissions to restrict access to owner only,
	// as config may contain sensitive path information
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("writing config file: %w", err)
	}

	return nil
}

// marshalYAML encodes a value to YAML with 2-space indentation.
func marshalYAML(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)

	if err := enc.Encode(v); err != nil {
		return nil, err
	}

	if err := enc.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

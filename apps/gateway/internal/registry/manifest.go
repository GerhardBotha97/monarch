package registry

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

const (
	APIVersion = "monarch.io/v1"
	Kind       = "ToolRegistration"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,62}[a-z0-9])$`)

var allowedCapabilities = map[string]bool{
	"report-import":      true,
	"version-tracking":   true,
	"assessment-history": true,
}

var allowedFormats = map[string]bool{
	"json":     true,
	"sarif":    true,
	"markdown": true,
	"csv":      true,
}

type Manifest struct {
	APIVersion string   `yaml:"apiVersion" json:"apiVersion"`
	Kind       string   `yaml:"kind" json:"kind"`
	Metadata   Metadata `yaml:"metadata" json:"metadata"`
	Spec       Spec     `yaml:"spec" json:"spec"`
}

type Metadata struct {
	ID          string `yaml:"id" json:"id"`
	Name        string `yaml:"name" json:"name"`
	Description string `yaml:"description" json:"description"`
	Vendor      string `yaml:"vendor" json:"vendor"`
	License     string `yaml:"license" json:"license"`
}

type Spec struct {
	IntegrationType string        `yaml:"integrationType" json:"integrationType"`
	Documentation   Documentation `yaml:"documentation" json:"documentation"`
	Capabilities    []string      `yaml:"capabilities" json:"capabilities"`
	Reports         Reports       `yaml:"reports" json:"reports"`
	Deployment      Deployment    `yaml:"deployment" json:"deployment"`
	Defaults        Defaults      `yaml:"defaults" json:"defaults"`
}

type Documentation struct {
	Homepage  string `yaml:"homepage" json:"homepage"`
	UserGuide string `yaml:"userGuide" json:"userGuide"`
}

type Reports struct {
	SchemaVersion    string   `yaml:"schemaVersion" json:"schemaVersion"`
	SupportedFormats []string `yaml:"supportedFormats" json:"supportedFormats"`
}

type Deployment struct {
	Management          string `yaml:"management" json:"management"`
	VersionVerification string `yaml:"versionVerification" json:"versionVerification"`
}

type Defaults struct {
	Enabled bool `yaml:"enabled" json:"enabled"`
}

type Loaded struct {
	File     string
	Manifest Manifest
	Seed     model.ToolSeed
}

func LoadDir(dir string) ([]Loaded, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read manifests directory: %w", err)
	}

	var files []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext == ".yaml" || ext == ".yml" {
			files = append(files, entry.Name())
		}
	}
	sort.Strings(files)

	loaded := make([]Loaded, 0, len(files))
	seen := map[string]string{}
	for _, name := range files {
		path := filepath.Join(dir, name)
		item, err := LoadFile(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if previous, exists := seen[item.Seed.Slug]; exists {
			return nil, fmt.Errorf("%s: duplicate tool id %q (already defined in %s)", name, item.Seed.Slug, previous)
		}
		seen[item.Seed.Slug] = name
		loaded = append(loaded, item)
	}
	return loaded, nil
}

func LoadFile(path string) (Loaded, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Loaded{}, fmt.Errorf("read manifest: %w", err)
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var manifest Manifest
	if err := decoder.Decode(&manifest); err != nil {
		return Loaded{}, fmt.Errorf("decode manifest: %w", err)
	}
	if err := Validate(manifest); err != nil {
		return Loaded{}, err
	}

	raw, err := json.Marshal(manifest)
	if err != nil {
		return Loaded{}, fmt.Errorf("encode manifest: %w", err)
	}

	var homepage, userGuide *string
	if manifest.Spec.Documentation.Homepage != "" {
		value := manifest.Spec.Documentation.Homepage
		homepage = &value
	}
	if manifest.Spec.Documentation.UserGuide != "" {
		value := manifest.Spec.Documentation.UserGuide
		userGuide = &value
	}

	return Loaded{
		File:     path,
		Manifest: manifest,
		Seed: model.ToolSeed{
			Slug:             manifest.Metadata.ID,
			Name:             manifest.Metadata.Name,
			Description:      manifest.Metadata.Description,
			Vendor:           manifest.Metadata.Vendor,
			License:          manifest.Metadata.License,
			IntegrationType:  manifest.Spec.IntegrationType,
			Homepage:         homepage,
			UserGuide:        userGuide,
			ReportSchema:     manifest.Spec.Reports.SchemaVersion,
			Capabilities:     manifest.Spec.Capabilities,
			SupportedFormats: manifest.Spec.Reports.SupportedFormats,
			Manifest:         raw,
		},
	}, nil
}

func Validate(manifest Manifest) error {
	if manifest.APIVersion != APIVersion {
		return fmt.Errorf("apiVersion must be %q", APIVersion)
	}
	if manifest.Kind != Kind {
		return fmt.Errorf("kind must be %q", Kind)
	}
	if !slugPattern.MatchString(manifest.Metadata.ID) {
		return errors.New("metadata.id must be 3-64 lowercase letters, digits or hyphens")
	}
	if strings.TrimSpace(manifest.Metadata.Name) == "" || len(manifest.Metadata.Name) > 120 {
		return errors.New("metadata.name is required and must be at most 120 characters")
	}
	if len(manifest.Metadata.Description) > 2000 {
		return errors.New("metadata.description must be at most 2000 characters")
	}
	if len(manifest.Metadata.Vendor) > 120 {
		return errors.New("metadata.vendor must be at most 120 characters")
	}
	if len(manifest.Metadata.License) > 80 {
		return errors.New("metadata.license must be at most 80 characters")
	}
	if manifest.Spec.IntegrationType != "report-import" {
		return errors.New("spec.integrationType must be report-import in this release")
	}
	if manifest.Spec.Deployment.Management != "external" {
		return errors.New("spec.deployment.management must be external")
	}
	if manifest.Spec.Deployment.VersionVerification != "manual" {
		return errors.New("spec.deployment.versionVerification must be manual")
	}
	if manifest.Spec.Defaults.Enabled {
		return errors.New("manifests cannot enable a tool automatically; an administrator must enable it")
	}
	if len(manifest.Spec.Capabilities) == 0 {
		return errors.New("spec.capabilities must contain at least one entry")
	}
	if err := ValidateCapabilities(manifest.Spec.Capabilities); err != nil {
		return err
	}
	if len(manifest.Spec.Reports.SupportedFormats) == 0 {
		return errors.New("spec.reports.supportedFormats must contain at least one entry")
	}
	if err := ValidateFormats(manifest.Spec.Reports.SupportedFormats); err != nil {
		return err
	}
	if len(manifest.Spec.Reports.SchemaVersion) == 0 || len(manifest.Spec.Reports.SchemaVersion) > 40 {
		return errors.New("spec.reports.schemaVersion is required and must be at most 40 characters")
	}
	if err := validateOptionalURL("spec.documentation.homepage", manifest.Spec.Documentation.Homepage); err != nil {
		return err
	}
	if err := validateOptionalURL("spec.documentation.userGuide", manifest.Spec.Documentation.UserGuide); err != nil {
		return err
	}
	return nil
}

func ValidateCapabilities(values []string) error {
	if len(values) == 0 {
		return errors.New("at least one capability is required")
	}
	if len(values) > 16 {
		return errors.New("at most 16 capabilities are allowed")
	}
	for _, value := range values {
		if !allowedCapabilities[value] {
			return fmt.Errorf("unsupported capability %q", value)
		}
	}
	return nil
}

func ValidateFormats(values []string) error {
	if len(values) == 0 {
		return errors.New("at least one report format is required")
	}
	if len(values) > 16 {
		return errors.New("at most 16 report formats are allowed")
	}
	for _, value := range values {
		if !allowedFormats[value] {
			return fmt.Errorf("unsupported report format %q", value)
		}
	}
	return nil
}

func validateOptionalURL(field, value string) error {
	if value == "" {
		return nil
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("%s must be an absolute URL", field)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return fmt.Errorf("%s must use http or https", field)
	}
	return nil
}

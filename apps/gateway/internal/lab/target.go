package lab

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// TargetPolicy turns operator-configured target URLs into a normalized
// allowlist. Lab launches may only scan an explicitly listed origin; an empty
// policy fails closed.
type TargetPolicy struct {
	allowed []normalizedTarget
}

type normalizedTarget struct {
	scheme string
	host   string
	port   string
	path   string
}

func (t normalizedTarget) String() string {
	host := t.host
	if !(t.scheme == "http" && t.port == "80") && !(t.scheme == "https" && t.port == "443") {
		host = net.JoinHostPort(t.host, t.port)
	}
	return t.scheme + "://" + host + t.path
}

// NewTargetPolicy normalizes absolute http(s) URLs. Path prefixes are allowed,
// so an entry for https://app.example.com/api also authorizes subpaths.
func NewTargetPolicy(values []string) (TargetPolicy, error) {
	policy := TargetPolicy{}
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		target, err := parseTarget(value)
		if err != nil {
			return TargetPolicy{}, err
		}
		normalized := target.String()
		if seen[normalized] {
			continue
		}
		seen[normalized] = true
		policy.allowed = append(policy.allowed, target)
	}
	if len(policy.allowed) == 0 {
		return TargetPolicy{}, errors.New("at least one lab target is required")
	}
	return policy, nil
}

// Targets returns the normalized allowlist in stable order.
func (p TargetPolicy) Targets() []string {
	targets := make([]string, 0, len(p.allowed))
	for _, target := range p.allowed {
		targets = append(targets, target.String())
	}
	return targets
}

// Default returns the first configured target.
func (p TargetPolicy) Default() string {
	if len(p.allowed) == 0 {
		return ""
	}
	return p.allowed[0].String()
}

// Validate accepts an empty value (meaning the default target) or a target
// covered by the policy and returns its normalized form.
func (p TargetPolicy) Validate(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return p.Default(), nil
	}
	target, err := parseTarget(raw)
	if err != nil {
		return "", err
	}
	for _, allowed := range p.allowed {
		if target.scheme != allowed.scheme || target.host != allowed.host || target.port != allowed.port {
			continue
		}
		if allowed.path == "" || target.path == allowed.path || strings.HasPrefix(target.path, allowed.path+"/") {
			return target.String(), nil
		}
	}
	return "", fmt.Errorf("target %q is not in the lab allowlist", target.String())
}

// ValidateTarget is a convenience wrapper for callers that only have the
// normalized allowlist strings.
func ValidateTarget(raw string, allowed []string) (string, error) {
	policy, err := NewTargetPolicy(allowed)
	if err != nil {
		return "", err
	}
	return policy.Validate(raw)
}

// NormalizeTarget validates a single lab target and returns its canonical form.
func NormalizeTarget(raw string) (string, error) {
	target, err := parseTarget(raw)
	if err != nil {
		return "", err
	}
	return target.String(), nil
}

func parseTarget(raw string) (normalizedTarget, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return normalizedTarget{}, fmt.Errorf("invalid target URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return normalizedTarget{}, errors.New("target must use http or https")
	}
	if parsed.Host == "" {
		return normalizedTarget{}, errors.New("target must include a host")
	}
	if parsed.User != nil {
		return normalizedTarget{}, errors.New("target must not include embedded credentials")
	}
	if parsed.Fragment != "" || parsed.RawQuery != "" {
		return normalizedTarget{}, errors.New("target must not include a query or fragment")
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return normalizedTarget{}, errors.New("target must include a host")
	}
	port := parsed.Port()
	if port == "" {
		switch parsed.Scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	cleanPath := parsed.Path
	if cleanPath == "/" {
		cleanPath = ""
	}
	cleanPath = strings.TrimRight(cleanPath, "/")
	if strings.Contains(cleanPath, "..") {
		return normalizedTarget{}, errors.New("target path must not traverse directories")
	}
	return normalizedTarget{scheme: parsed.Scheme, host: host, port: port, path: cleanPath}, nil
}

// ScopeForTarget returns the Artex scope entry that authorizes a target host.
func ScopeForTarget(target string) map[string]string {
	parsed, err := url.Parse(target)
	if err != nil || parsed.Hostname() == "" {
		return nil
	}
	host := parsed.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		bits := 32
		if ip.To4() == nil {
			bits = 128
		}
		return map[string]string{"kind": "cidr", "value": fmt.Sprintf("%s/%d", ip.String(), bits), "reason": "Monarch lab approved target"}
	}
	return map[string]string{"kind": "subdomain", "value": host, "reason": "Monarch lab approved target"}
}

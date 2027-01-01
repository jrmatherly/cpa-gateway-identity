package main

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"go.yaml.in/yaml/v3"
)

// decision holds the fields of CPA's FrontendAuthResponse, whose JSON names are
// the Go names.
type decision struct {
	Authenticated  bool
	Principal      string `json:",omitempty"`
	DenyStatusCode int    `json:",omitempty"`
	DenyMessage    string `json:",omitempty"`
}

// secretFrom reads the plugin's one setting. CPA passes the YAML as the operator
// wrote it. Settings that do not parse give no secret, so the plugin declines.
func secretFrom(configYAML []byte) string {
	var config struct{ Secret string }
	if err := yaml.Unmarshal(configYAML, &config); err != nil {
		return ""
	}
	return config.Secret
}

// decide trusts the identity headers only beside the secret. The zero decision
// declines, and CPA then tries its client keys.
func decide(secret string, headers http.Header) decision {
	if secret == "" || subtle.ConstantTimeCompare([]byte(secret), []byte(headers.Get("x-gateway-token"))) != 1 {
		return decision{}
	}
	if email := strings.ToLower(strings.TrimSpace(headers.Get("x-claude-gateway-user-email"))); email != "" {
		return decision{Authenticated: true, Principal: email}
	}
	if id := strings.TrimSpace(headers.Get("x-claude-gateway-user-id")); id != "" {
		return decision{Authenticated: true, Principal: "subject:" + id}
	}
	return decision{DenyStatusCode: http.StatusUnauthorized, DenyMessage: "the gateway sent no identity"}
}

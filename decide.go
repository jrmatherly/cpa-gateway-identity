package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"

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

// secretVariable names the environment variable of the CPA process that holds the
// secret when the setting is empty.
const secretVariable = "GATEWAY_IDENTITY_SECRET"

// secretFrom reads the plugin's one setting. CPA passes the YAML as the operator
// wrote it. Settings that do not parse give no secret, so the plugin declines.
func secretFrom(configYAML []byte) string {
	var config struct{ Secret string }
	if err := yaml.Unmarshal(configYAML, &config); err != nil {
		return ""
	}
	if config.Secret != "" {
		return config.Secret
	}
	// A secret that comes from a file often ends in a line break.
	return strings.TrimSpace(os.Getenv(secretVariable))
}

// minSecretLength keeps the secret out of reach of somebody who knows an email and
// its caller's name and tries secrets until they match.
const minSecretLength = 32

func isShort(secret string) bool {
	return utf8.RuneCountInString(secret) < minSecretLength
}

// decide trusts the identity headers only beside the secret. The zero decision
// declines, which leaves the request to CPA's client keys. The text says what the operator must
// repair, if the settings alone do not show it.
func decide(secret string, headers http.Header) (decision, string) {
	token := headers.Get("x-gateway-token")
	if secret == "" {
		return decision{}, ""
	}
	if token == "" {
		if headers.Get("x-claude-gateway-user-email") != "" || headers.Get("x-claude-gateway-user-id") != "" {
			return decision{}, warnNoToken
		}
		return decision{}, ""
	}
	if subtle.ConstantTimeCompare([]byte(secret), []byte(token)) != 1 {
		return decision{}, warnWrongSecret
	}
	if isShort(secret) {
		return decision{DenyStatusCode: http.StatusUnauthorized, DenyMessage: "the plugin's secret is shorter than 32 characters"}, ""
	}
	email := strings.Map(lowerASCII, identity(headers, "x-claude-gateway-user-email"))
	// An email that reads like a subject would name somebody else.
	if email != "" && !strings.HasPrefix(email, "subject:") {
		return decision{Authenticated: true, Principal: callerName(secret, email)}, ""
	}
	if id := identity(headers, "x-claude-gateway-user-id"); id != "" {
		return decision{Authenticated: true, Principal: callerName(secret, "subject:"+id)}, ""
	}
	return decision{DenyStatusCode: http.StatusUnauthorized, DenyMessage: "the gateway sent no identity"}, warnNoIdentity
}

// callerName adds an ending that only a holder of the secret can compute. Another
// plugin may take a caller's name as a key, so an email alone must not be one.
func callerName(secret, person string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("caller\x00" + person))
	return person + "#" + hex.EncodeToString(mac.Sum(nil)[:16])
}

// identity reads a header that the gateway percent-encodes. It gives nothing for
// a value with damaged letters, because two people could share what is left.
func identity(headers http.Header, name string) string {
	value, err := url.PathUnescape(headers.Get(name))
	if err != nil || strings.ContainsRune(value, utf8.RuneError) {
		return ""
	}
	return strings.TrimSpace(value)
}

// lowerASCII leaves other letters alone. Unicode's lower case turns the Kelvin
// sign into a plain k, which would give two people one name.
func lowerASCII(letter rune) rune {
	if 'A' <= letter && letter <= 'Z' {
		return letter + 'a' - 'A'
	}
	return letter
}

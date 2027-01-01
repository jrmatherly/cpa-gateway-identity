package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestSecretFrom(t *testing.T) {
	for name, c := range map[string]struct{ config, want string }{
		"plain":        {"secret: s3cret", "s3cret"},
		"quoted":       {`secret: "s3cret"`, "s3cret"},
		"one line":     {"{enabled: true, secret: s3cret}", "s3cret"},
		"with a note":  {"secret: s3cret # note", "s3cret"},
		"no secret":    {"enabled: true", ""},
		"invalid YAML": {"secret: s3cret\nother: [", ""},
		"nested":       {"other: {secret: s3cret}", ""},
	} {
		if got := secretFrom([]byte(c.config)); got != c.want {
			t.Errorf("%s: secretFrom(%q) = %q, want %q", name, c.config, got, c.want)
		}
	}
}

func TestCallerName(t *testing.T) {
	const jane = "jane@example.com"
	if got, want := callerName("s", jane), "jane@example.com#d85ac63819c9e373b1da617cccc6a402"; got != want {
		t.Errorf("callerName = %q, want %q", got, want)
	}
	if callerName("s", jane) == callerName("t", jane) {
		t.Error("two secrets give one name")
	}
	if name := callerName("s", "a#b@example.com"); name[:strings.LastIndexByte(name, '#')] != "a#b@example.com" {
		t.Errorf("the person cannot be read from %q", name)
	}
}

func TestDecide(t *testing.T) {
	const token, email, id = "X-Gateway-Token", "X-Claude-Gateway-User-Email", "X-Claude-Gateway-User-Id"
	const secret = "0123456789abcdef0123456789abcdef"
	short := secret[:31]
	for name, c := range map[string]struct {
		secret  string
		headers map[string]string
		want    decision
	}{
		"email":            {secret, map[string]string{token: secret, email: " Jane@Example.com ", id: "1"}, decision{Authenticated: true, Principal: "jane@example.com"}},
		"id only":          {secret, map[string]string{token: secret, id: "1"}, decision{Authenticated: true, Principal: "subject:1"}},
		"encoded email":    {secret, map[string]string{token: secret, email: "Jos%C3%A9%2541+x@Example.com", id: "1"}, decision{Authenticated: true, Principal: "josé%41+x@example.com"}},
		"lookalike letter": {secret, map[string]string{token: secret, email: "%E2%84%AAate@example.com"}, decision{Authenticated: true, Principal: "\u212aate@example.com"}},
		"encoded id":       {secret, map[string]string{token: secret, id: "S%C3%BCb%2541"}, decision{Authenticated: true, Principal: "subject:Süb%41"}},
		"damaged email":    {secret, map[string]string{token: secret, email: "jos\xe9@example.com", id: "1"}, decision{Authenticated: true, Principal: "subject:1"}},
		"broken encoding":  {secret, map[string]string{token: secret, email: "jane%zz@example.com", id: "1"}, decision{Authenticated: true, Principal: "subject:1"}},
		"email as subject": {secret, map[string]string{token: secret, email: "Subject:2", id: "1"}, decision{Authenticated: true, Principal: "subject:1"}},
		"no identity":      {secret, map[string]string{token: secret}, decision{DenyStatusCode: 401, DenyMessage: "the gateway sent no identity"}},
		"wrong secret":     {secret, map[string]string{token: "t", email: "jane@example.com"}, decision{}},
		"no token":         {secret, map[string]string{email: "jane@example.com"}, decision{}},
		"short secret":     {short, map[string]string{token: short, email: "jane@example.com"}, decision{DenyStatusCode: 401, DenyMessage: "the plugin's secret is shorter than 32 characters"}},
		"short, not sent":  {short, map[string]string{token: secret, email: "jane@example.com"}, decision{}},
		"no secret is set": {"", map[string]string{token: "", email: "jane@example.com"}, decision{}},
	} {
		headers := http.Header{}
		for key, value := range c.headers {
			headers.Set(key, value)
		}
		if c.want.Authenticated {
			c.want.Principal = callerName(c.secret, c.want.Principal)
		}
		if got := decide(c.secret, headers); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

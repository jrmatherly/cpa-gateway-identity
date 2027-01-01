package main

import (
	"net/http"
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

func TestDecide(t *testing.T) {
	const token, email, id = "X-Gateway-Token", "X-Claude-Gateway-User-Email", "X-Claude-Gateway-User-Id"
	for name, c := range map[string]struct {
		secret  string
		headers map[string]string
		want    decision
	}{
		"email":            {"s", map[string]string{token: "s", email: " Jane@Example.com ", id: "1"}, decision{Authenticated: true, Principal: "jane@example.com"}},
		"id only":          {"s", map[string]string{token: "s", id: "1"}, decision{Authenticated: true, Principal: "subject:1"}},
		"no identity":      {"s", map[string]string{token: "s"}, decision{DenyStatusCode: 401, DenyMessage: "the gateway sent no identity"}},
		"wrong secret":     {"s", map[string]string{token: "t", email: "jane@example.com"}, decision{}},
		"no token":         {"s", map[string]string{email: "jane@example.com"}, decision{}},
		"no secret is set": {"", map[string]string{token: "", email: "jane@example.com"}, decision{}},
	} {
		headers := http.Header{}
		for key, value := range c.headers {
			headers.Set(key, value)
		}
		if got := decide(c.secret, headers); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func call(t *testing.T, method string, request any) string {
	t.Helper()
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := json.Marshal(handleMethod(method, raw))
	if err != nil {
		t.Fatal(err)
	}
	return string(answer)
}

func TestHandleMethod(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	t.Setenv(secretVariable, "")
	var logged []string
	old := warner
	warner = &warnings{write: func(message string) { logged = append(logged, message) }}
	t.Cleanup(func() { warner = old })

	registered := call(t, "plugin.register", map[string]any{"config_yaml": []byte("{enabled: true, secret: " + secret + "}")})
	if !strings.Contains(registered, `"Version":"dev"`) || strings.Contains(registered, secret) {
		t.Errorf("registration = %s", registered)
	}

	accepted := `{"ok":true,"result":{"Authenticated":true,"Principal":"` + callerName(secret, "jane@example.com") + `"}}`
	const declined = `{"ok":true,"result":{"Authenticated":false}}`
	headers := map[string][]string{"X-Gateway-Token": {secret}, "X-Claude-Gateway-User-Email": {"jane@example.com"}}
	if got := call(t, authenticateMethod, map[string]any{"Headers": headers}); got != accepted {
		t.Errorf("with the secret: %s", got)
	}
	if got := call(t, authenticateMethod, "no object"); got != declined {
		t.Errorf("a request that does not parse: %s", got)
	}

	// Without an access provider and without a client key, CPA lets everybody in.
	for _, settings := range []string{"secret: short", "secret: ["} {
		if got := call(t, "plugin.reconfigure", map[string]any{"config_yaml": []byte(settings)}); got != registered {
			t.Errorf("registration with %q = %s", settings, got)
		}
	}
	if got := call(t, authenticateMethod, map[string]any{"Headers": headers}); got != declined {
		t.Errorf("after invalid settings: %s", got)
	}

	call(t, "plugin.reconfigure", map[string]any{"config_yaml": []byte("secret: " + secret)})
	call(t, authenticateMethod, map[string]any{"Headers": map[string][]string{"X-Gateway-Token": {"wrong"}}})
	if want := []string{warnShortSecret, warnNoSecret, warnWrongSecret}; !slices.Equal(logged, want) {
		t.Errorf("logged %q, want %q", logged, want)
	}
}

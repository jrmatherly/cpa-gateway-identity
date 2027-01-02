package main

import (
	"sync"
	"time"
)

// What can go wrong without any other sign than a 401. No text may hold a secret or
// a person, because CPA's log keeps it.
const (
	warnNoSecret    = "no secret is set, or the settings cannot be read, so the plugin accepts no request"
	warnShortSecret = "the secret is shorter than 32 characters, so the plugin accepts no request"
	warnWrongSecret = "a request carried an x-gateway-token that is not the plugin's secret"
	warnNoToken     = "a request named a person but carried no x-gateway-token: set the header in the gateway"
	warnNoIdentity  = "a request with the right secret named nobody: set forward_user_identity in the gateway"
)

// warnings writes each problem to CPA's log at most once a minute. CPA registers a
// plugin several times in one start, and anybody who reaches CPA can send a wrong secret.
type warnings struct {
	write func(problem string)

	mu   sync.Mutex
	last map[string]time.Time
}

func (w *warnings) report(problem string, now time.Time) {
	if problem == "" {
		return
	}
	w.mu.Lock()
	last, seen := w.last[problem]
	isDue := !seen || now.Sub(last) >= time.Minute
	if isDue {
		if w.last == nil {
			w.last = map[string]time.Time{}
		}
		w.last[problem] = now
	}
	w.mu.Unlock()
	if isDue {
		w.write(problem)
	}
}

func settingsProblem(secret string) string {
	switch {
	case secret == "":
		return warnNoSecret
	case isShort(secret):
		return warnShortSecret
	}
	return ""
}

# cpa-gateway-identity

A plugin for [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) (CPA).
It names the person behind each request that comes through a
[Claude apps gateway](https://code.claude.com/docs/en/claude-apps-gateway-config),
so CPA counts the request as theirs.

To install it, add this address to the plugin sources of CPA's store
(`plugins.store-sources`), then install **Gateway identity** from there:

```text
https://raw.githubusercontent.com/jrmatherly/cpa-gateway-identity/main/registry.json
```

## What it does

The plugin looks for the `x-gateway-token` header. When it holds your secret, the
caller is:

1. the email in `x-claude-gateway-user-email`, with A to Z in lower case, or
2. without an email, `subject:` and the value of `x-claude-gateway-user-id`.

The gateway percent-encodes both values, and the plugin decodes them. An email
that it cannot read counts as no email.

The plugin then adds `#` and 32 hex digits, which it computes from the name and your
secret. Other plugins may accept a caller's name as a key: `cpa-key-billing` shows
somebody's usage to whoever sends it and, where `allow_api_key_quota_reset` is on,
lets them reset the quota of a provider account. With the ending, knowing an email is
not enough. Oh My CPA cuts the ending off again and needs no secret for that.

When you change the secret, each person gets a new ending. Oh My CPA still counts
them as one person. `cpa-key-billing` does not: it starts again without their plan
and without the quota they had used. Sessions and prompt caches in CPA start again
once.

If the secret leaked, change it and also delete the old records in `cpa-key-billing`.
Whoever has the old secret and knows an email can still read that person's earlier
usage there.

Nobody can open their own page in `cpa-key-billing` through the gateway, because
nobody is told their full name. Oh My CPA shows people their own usage.

With the secret and neither header, the answer is 401. Without the right secret,
the plugin declines, and only a client key of CPA lets the request in.

## What it trusts

- **The secret is the whole proof.** Whoever has it can name anybody. Give it to
  your gateway and CPA alone. Every other plugin in CPA can read the headers of a
  request, and so this secret and the email. Install only plugins that you trust
  with both.
- **CPA shows both to its operators.** Whoever can read CPA's configuration, also
  through its management API, can read a secret that is set there. CPA's request and
  error logs hold the email in plain text.
- **Keep at least one client key in CPA.** Without one, CPA lets everybody in
  while this plugin is off or does not load.
- **The gateway's credential for CPA must not be one of CPA's client keys.**
  With a real client key there, requests count for that key and not for the
  person, and the plugin cannot see it.

## The setting

The plugin has one setting of its own, `secret`. Without a secret, or when the settings
are not valid YAML, the plugin declines every request.

```yaml
plugins:
  enabled: true
  configs:
    gateway-identity:
      enabled: true
      secret: "<the value of x-gateway-token>"
```

Make the secret with `openssl rand -hex 32`. The plugin refuses one that is shorter
than 32 characters. CPA then answers the gateway's requests with 401, and a gateway
with a second upstream serves people there instead.

To keep the secret out of CPA's configuration, leave `secret` out and set the environment
variable `GATEWAY_IDENTITY_SECRET` for the CPA process. The setting wins if you use both.
Restart CPA after you change the variable. With Docker, recreate the container, because a
restart keeps the old environment. The plugin does not see a variable from CPA's own `.env`
file. Every plugin in CPA can read the variable too.

Configure your gateway to forward the user's identity and to send the same value
in the `x-gateway-token` header.

With Oh My CPA, use a version whose release notes name the Claude apps gateway. An
older one stores the first 8 characters of the email and cannot match the person.

## When requests are refused

CPA's log says why, in a line that contains `gateway-identity:`.

| The line says | What to do |
| --- | --- |
| no secret is set, or the settings cannot be read | Set `secret` to a text in quotes, or remove it and set `GATEWAY_IDENTITY_SECRET` |
| the secret is shorter than 32 characters | Make a longer one and give it to the gateway too |
| a request carried an x-gateway-token that is not the plugin's secret | Give both sides the same secret. Somebody who tries secrets also causes this line |
| a request named a person but carried no x-gateway-token | Add the header to the gateway's CPA upstream |
| a request with the right secret named nobody | Set `forward_user_identity: true` on the gateway's CPA upstream |

The first two appear when CPA loads the plugin or its settings change, and the others
when such a request comes. Each appears at most once a minute. No line holds a secret or
a person.

The plugin cannot warn when the gateway sends one of CPA's client keys. CPA then accepts
the key and does not ask the plugin.

## Limits, and `cpa-key-billing`

**Limit people in the gateway, not in `cpa-key-billing`.** The gateway has its own
[spend limits](https://code.claude.com/docs/en/claude-apps-gateway-spend-limits).
Set a default for the whole organization first. It is a limit for each person and not
a shared budget. A limit for a group or for one person replaces it only for the same
period: a weekly limit does not lift a monthly default. The default holds from the
first request, also for somebody whose sign-in provider sends no email, and the gateway
does not try another upstream after it. A limit caps the estimated cost in dollars for
a day, a week or a month. Requests that somebody sends at the same moment can
together go over it. Without its database the gateway lets requests through, unless
you set `enforcement.fail_closed_on_error`.

A plan in `cpa-key-billing` is weaker for people who come through the gateway. You
can give one only after the first request. When it is used up and the gateway has a
second upstream, somebody without an email is served there.

**Prices.** With `allow_unpriced_models: false`, which is the default, a model
without a price is refused, and the person sees only "all upstreams failed". With a
second upstream they are served there, and CPA counts nothing.
`cpa-key-billing` loads prices from models.dev by itself, so CPA must be able to
reach it. Set a price by hand for a model that models.dev does not list. Send one
request to each model of your gateway before people use it.

## Run the tests

You need Go and a C compiler.

```sh
go test ./...
go vet ./...
```

## Build and load-test

You need Go, [Zig](https://ziglang.org) and `zip`. This builds the plugin for
Linux on amd64 and arm64, with `checksums.txt`, into `dist/`:

```sh
./build.sh 0.1.0
```

The load test puts a built file into a real CPA container and checks who gets in.
It needs Docker, `curl`, `jq` and `unzip`:

```sh
./loadtest.sh dist/gateway-identity_0.1.0_linux_arm64.zip v8.1.43
```

It uses the CPA image for the file's architecture that is already on your
machine. Put `PULL=missing` in front to download a missing one, and
`SECRET_IN=environment` to test the environment variable.

## License

[MIT](LICENSE). The C interface in `main.go` comes from CPA's example plugin,
whose copyright notice is in the license. What else the built library contains is
in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).

# cpa-gateway-identity

A plugin for [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) (CPA).
It names the person behind each request that comes through a
[Claude apps gateway](https://code.claude.com/docs/en/claude-apps-gateway-config),
so CPA counts the request as theirs.

Until the [releases page](https://github.com/jrmatherly/cpa-gateway-identity/releases)
lists a version, there is nothing to install.

## What it does

The plugin looks for the `x-gateway-token` header. When it holds your secret, the
caller is:

1. the email in `x-claude-gateway-user-email`, with A to Z in lower case, or
2. without an email, `subject:` and the value of `x-claude-gateway-user-id`.

The gateway percent-encodes both values, and the plugin decodes them. An email
that it cannot read counts as no email.

The plugin then adds `#` and 32 hex digits, which it computes from the name and your
secret. Other plugins may accept a caller's name as a key: `cpa-key-billing` shows
somebody's usage to whoever sends it. With the ending, knowing an email is not
enough. Oh My CPA cuts the ending off again and needs no secret for that.

When you change the secret, each person gets a new ending. Oh My CPA still counts
them as one person. `cpa-key-billing` does not: it starts again without their plan
and without the quota they had used. Sessions and prompt caches in CPA start again
once.

Nobody can open their own page in `cpa-key-billing` through the gateway, because
nobody is told their full name. Oh My CPA shows people their own usage.

With the secret and neither header, the answer is 401. Without the right secret,
the plugin declines, and CPA checks its client keys as usual.

## What it trusts

- **The secret is the whole proof.** Whoever has it can name anybody. Give it to
  your gateway and CPA alone.
- **Keep at least one client key in CPA.** Without one, CPA lets everybody in
  while this plugin is off or does not load.
- **The gateway's credential for CPA must not be one of CPA's client keys.**
  With a real client key there, requests count for that key and not for the
  person, and the plugin cannot see it.

## The setting

The plugin has one setting of its own, `secret`. Without it, or when the settings
are not valid YAML, the plugin declines every request.

```yaml
plugins:
  enabled: true
  configs:
    gateway-identity:
      enabled: true
      secret: "<the value of x-gateway-token>"
```

Configure your gateway to forward the user's identity and to send the same value
in the `x-gateway-token` header.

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
machine. Put `PULL=missing` in front to download a missing one.

## License

[MIT](LICENSE). The C interface in `main.go` comes from CPA's example plugin,
whose copyright notice is in the license. What else the built library contains is
in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).

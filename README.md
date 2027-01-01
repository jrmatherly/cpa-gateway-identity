# cpa-gateway-identity

A plugin for [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) (CPA).
It names the person behind each request that comes through a
[Claude apps gateway](https://code.claude.com/docs/en/claude-apps-gateway-config),
so CPA counts the request as theirs.

**It is not released yet.** There is nothing to download or install.

## What it does

The plugin looks for the `x-gateway-token` header. When it holds your secret, the
caller is:

1. the email in `x-claude-gateway-user-email`, in lower case, or
2. without an email, `subject:` and the value of `x-claude-gateway-user-id`.

With the secret and neither header, the answer is 401. Without the right secret,
the plugin declines, and CPA checks its client keys as usual.

## What it trusts

- **The secret is the whole proof.** Whoever has it can name anybody. Give it to
  your gateway and CPA alone.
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

## License

[MIT](LICENSE). The C interface in `main.go` comes from CPA's example plugin,
whose copyright notice is in the license.

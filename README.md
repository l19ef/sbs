# sbs — sing-box subscriptions

CLI tool for generating sing-box configurations from templates with subscription support.

The host config, sing-box templates, and token files accept `//` line comments, `/* ... */` block comments, and a trailing comma after the last array element or object member. This works with the existing `.json` filenames. Generated configs and HTTP responses use standard JSON.

## Installation

```bash
go build ./cmd/sbs
```

## Commands

### generate

Generate config from template:

```bash
sbs generate template.json
sbs generate template.json --out output.json
```

When `--out` is set, output is written to the target file atomically.

### serve

Start config server:

```bash
sbs serve config.json
sbs serve config.json --port 443 --tls-cert cert.pem --tls-key key.pem
```

`config.json` example:

```jsonc
{
  "tls_cert": "/path/to/cert.pem",
  "tls_key": "/path/to/key.pem",
  "port": 443,
  // Both clients use this subscription.
  "subscriptions": [
    { "tag": "shared", "url": "https://example.com/sub-shared", "emojify": true },
  ],
  "templates": [
    {
      "tag": "Alice",
      "path": "template.json",
      "token": "token-alice",
      "subscriptions": [
        "shared",
        { "url": "https://example.com/sub-alice", "emojify": true }
      ]
    },
    {
      "tag": "Bob",
      "path": "template.json",
      "subscriptions": [
        { "tag": "personal", "url": "https://example.com/sub-bob" },
        "shared"
      ]
    }
  ]
}
```

The server watches the directories containing the host config and its token file for changes, including atomic replacement by an editor. Valid changes to templates, subscriptions, the port, and TLS paths take effect together. CLI flags keep their precedence on reload. If reading or applying the file fails, the server logs the error, keeps the previous configuration, and retries after one second.

On startup and after a successful reload, the server prints a URL for each template:

```
Config server running on https://example.com
URLs:
  Alice: https://example.com/config?token=token-alice
  Bob:   https://example.com/config?token=K8w2DnR7aZt4uCq6BjX9vGm3sLp5eFh1
```

An explicit `templates[].token` takes precedence. If omitted, the server looks up the template’s `tag` in its token file. Each missing entry gets a cryptographically random 32-character alphanumeric token, saved atomically with owner-only permissions (0600 on Unix). The same client tag keeps its token across restarts and template reordering.

#### Local web console

`sbs serve` starts the web console at `http://127.0.0.1:8888` by default. Use `--console-port 9000` to choose another port or `--console-port 0` to disable the console. Set `--hostname` to the public hostname you want to use in client links.

```sh
sbs serve config.json --hostname vpn.example.com
```

Forward the editor port from your workstation and open **http://127.0.0.1:8888** in your browser.

```sh
ssh -N -L 127.0.0.1:8888:127.0.0.1:8888 user@server
```

The editor has no login. Anyone with access to this loopback port can read client URLs and change the configuration. Its API and assets are served only on the editor port.

- In **Клиенты**, add or duplicate a client, select shared subscriptions, edit personal subscriptions and copy the effective client URL. A duplicate inherits the template and subscriptions and gets its own token. Clients with automatic tokens are identified by tag, so renaming one changes its URL unless you migrate its token first.
- In **Подписки**, create a shared source once and select it for multiple clients. Changes to a shared source apply to all its clients. Renaming it also updates references in the host config. Update named references in external template files separately.
- Open **Исключения** on a shared or personal source to load the feed, search for individual proxies, or exclude whole protocols and countries. Checked boxes mean **exclude**. The remaining node count combines all filters, including case-sensitive substring rules. The two-letter country prefix follows the same rule as `emojify` and also works when emoji tags are off.
- In **Сервер**, edit the public port and TLS paths. CLI overrides still take precedence.

Saving validates the host configuration, preserves HuJSON comments on untouched fields and atomically replaces the config file. The service user needs write access to the config directory to save edits. If validation or replacement fails, the editor shows the error and the public server keeps the previous configuration. A stale browser edit is rejected if the file changed. The editor manages the host config. Sing-box template contents are edited in their own files.

The compiled Vue interface, icons and fonts ship in the Go binary. Building or running sbs uses the checked-in assets. After changing the front end, rebuild the assets from the UI sources:

```sh
(cd ui && npm ci && npm run build)
go build ./cmd/sbs
```

#### Token storage

| Installation | Token file location |
|---|---|
| User | Under `$XDG_STATE_HOME/sbs`, defaulting to `~/.local/state/sbs` |
| systemd service | Under `$STATE_DIRECTORY` when supplied by systemd (the first directory if several are configured) |
| Portable or container | Set `--tokens-file` to an exact path. This flag takes priority. Relative paths start at the working directory. |

For a system service, add these lines to the unit:

```ini
[Service]
StateDirectory=sbs
StateDirectoryMode=0700
```

systemd creates `/var/lib/sbs` for the service user. The host config can stay in a read-only directory such as `/etc/sbs`.

For a portable installation, run from the installation directory and move the token file together with the config:

```sh
./sbs serve ./config.json --tokens-file ./tokens.json
```

With the default location, the filename includes a digest of the absolute host config path. This gives independent configs separate tokens even when their client tags match. The server logs the exact token file path when it first needs it. If you move the config, pass the previous token file to `--tokens-file` to keep the same URLs.

When the default state file is missing, the server imports existing entries from `<config-path>.tokens.json` if present. Subsequent edits belong in the state file. You can archive the old copy after verifying the migration.

You can create or edit the file directly. Its values can be any non-empty token strings. For example, to set Bob’s token:

```json
{
  "Bob": "my-custom-token"
}
```

Saving a new token takes effect on reload and invalidates the old URL. Deleting an entry generates a replacement if the client still needs one. To rename a client and keep its URL, copy its entry under the new tag before changing the host config.

If a build fails, the server logs the error and continues serving the last successfully generated config for that token.

Validation rules for effective serve config (JSON + CLI flags):

- `tls_cert` and `tls_key` are required in the final merged config
- `port` must be in range `0..65535` (`0` means random free port)
- every subscription requires a non-empty `url`. Top-level subscriptions also require a `tag`. Tags must be unique in the top-level list and within each client’s selected subscriptions
- at least one template is required
- each template requires a non-empty `tag` and `path`. Effective tokens must be unique, and templates using the token file must have distinct tags
- in `templates[].subscriptions`, a string selects a top-level subscription by tag. An object defines a subscription for that client and accepts the same options as a top-level subscription. Its `tag` is optional when using `["*"]` in the template. Give it a tag to select it by name. Different clients can use the same local tag for different URLs

## Template format

```json
{
  "outbounds": [
    { "tag": "direct", "type": "direct" },
    { "tag": "proxy",  "type": "selector", "subscriptions": ["*"] }
  ],
  "route": { "final": "proxy" }
}
```

The `subscriptions` field on an outbound accepts a list of subscription tags to pull nodes from. The special tag `"*"` expands to all subscriptions available for the current client (defined in the server config or in the template itself), in definition order.

Subscriptions can also be defined directly in the template — useful with `generate`:

```json
{
  "outbounds": [
    { "tag": "proxy", "type": "selector", "subscriptions": ["main"] }
  ],
  "subscriptions": [
    {
      "tag": "main",
      "url": "https://example.com/sub",
      "emojify": true,
      "exclude": ["ads"],
      "exclude_protocols": ["hysteria2"]
    }
  ]
}
```

If a tag is defined both in the template and in the serve config for the same client, the build fails with an error.

Outbounds can also be defined inline using a `link` field:

```json
{ "link": "trojan://secret@example.com:443#My Node" }
```

### Subscription options

| Option | Type | Description |
|--------|------|-------------|
| `emojify` | bool | Add country flag emojis to tags |
| `exclude` | string[] | Substrings to exclude by tag |
| `exclude_protocols` | string[] | Protocol types to exclude |
| `exclude_countries` | string[] | Country prefixes to exclude (e.g. `["FR","GB"]`, with `UK` treated as `GB`) |
| `exclude_nodes` | string[] | Exact source-entry IDs selected in the editor. IDs survive feed reordering. A changed source entry can get a new ID. |
| `encoding` | string | `auto` (default), `plain`, or `base64` |
| `format` | string | `auto` (default), `uri`, or `clash` |

#### Emoji tags

With `"emojify": true`, country codes are converted to flag emojis:

| Tag | Result |
|-----|--------|
| US / Trojan | 🇺🇸 US / Trojan |
| JP-Tokyo | 🇯🇵 JP-Tokyo |
| DE Germany | 🇩🇪 DE Germany |

### Supported protocols

- **Shadowsocks** — `ss://...`
- **VMess** — `vmess://...` (base64 JSON)
- **VLESS** — `vless://...`
- **Trojan** — `trojan://...`
- **Hysteria2** — `hysteria2://...` or `hy2://...`
- **Naive** — `http2://...`
- **SOCKS5** — `socks5://...` or `socks://...`
- **HTTP/HTTPS** — `http://...` or `https://...`

### Supported subscription formats

- **URI** — newline-separated protocol links, optionally base64-encoded
- **Clash YAML** — `proxies:` list (group sections are ignored)

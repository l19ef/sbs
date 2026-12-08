# sbs — sing-box subscriptions

CLI tool for generating sing-box configurations from templates with subscription support.

The host config and token files accept `//` line comments, `/* ... */` block comments, and a trailing comma after the last array element or object member. This works with the existing `.json` filenames. Sing-box templates, generated configs and HTTP responses use standard JSON.

## Installation

```bash
go build ./cmd/sbs
```

### Docker Compose on Linux

Run these commands once in the repository to prepare the local directories and settings:

```sh
mkdir -p config state
cp -n .env.example .env
```

Set `SBS_HOSTNAME` in `.env` to the hostname used in client URLs and `SBS_USER` to your numeric UID and GID (`id -u` and `id -g`). Place the host config at `./config/config.json` and its templates in `./config/`. Paths such as `whitelist.json` in the host config resolve under `/etc/sbs` inside the container. The editor needs write access to this directory. Generated tokens are stored at `./state/tokens.json`. To keep existing generated client URLs when migrating, copy the active token file there before the first start. Git ignores both directories and `.env`.

For TLS, put the certificate and key in `./config/` and use their relative paths, or enable the Let's Encrypt override in `.env` to use existing `/etc/letsencrypt/live/<name>/...` paths. The override mounts that certificate’s live and archive directories read-only. Set `SBS_CERT_GID` to the numeric group that can read the key (check with `stat -Lc %g /etc/letsencrypt/live/<name>/privkey.pem`). The certificate name defaults to `SBS_HOSTNAME`.

Start the service, or rebuild and replace it after editing Go or Vue code:

```sh
docker compose up -d --build
```

The container appears as `sbs` in `docker ps`. Use `docker compose logs -f sbs` to follow its output. Compose uses the host network, so the public HTTPS port comes from the config and the console stays on `127.0.0.1:13873` for SSH forwarding. On first switching from a native instance, stop that instance before starting Compose on the same ports. The restart policy is `unless-stopped`. On the Linux Docker host, `ss -ltn 'sport = :13873'` shows the loopback listener even though `docker compose ps` shows no published ports in host network mode.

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

The startup banner includes the process ID and is followed by all client URLs. A live reload logs its source (config file, token file, web console, or watcher resync) and the settings it applied. It prints URLs only for new clients or changed links. A public port change moves the HTTPS listener and updates all links. Other edits keep the listener running. Saving the same settings again is silent. Each log entry goes to stderr with one local timestamp to millisecond precision. The profile list is a single entry. Timestamps appear gray in a terminal. Set `NO_COLOR=1` to disable color.

```
2026/12/07 21:10:48.071 SBS started (PID 42), listening at https://example.com (web console at http://127.0.0.1:13873)
2026/12/07 21:10:48.072 URLs:
                          Alice: https://example.com/config?token=token-alice
                          Bob:   https://example.com/config?token=K8w2DnR7aZt4uCq6BjX9vGm3sLp5eFh1
2026/12/07 21:14:08.215 Applied configuration changes (web console save): subscription "Europe" (exclude_protocols)
```

An explicit `templates[].token` takes precedence. If omitted, the server looks up the template’s `tag` in its token file. Each missing entry gets a cryptographically random 32-character alphanumeric token, saved atomically with owner-only permissions (0600 on Unix). The same client tag keeps its token across restarts and template reordering.

#### Local web console

`sbs serve` starts the web console at `http://127.0.0.1:13873` by default. Use `--console-port 9000` to choose another port or `--console-port 0` to disable the console. Set `--hostname` to the public hostname you want to use in client links.

```sh
sbs serve config.json --hostname vpn.example.com
```

**From a Mac.** Open Terminal on your Mac and run the following command, replacing `user@server` with the SSH login you use for the SBS host.

```sh
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:13873:127.0.0.1:13873 user@server
```

After signing in, leave Terminal running and open <http://127.0.0.1:13873> in your Mac’s browser. Press Ctrl-C in Terminal to close the tunnel.

**From an iPhone or Android phone with Termius.**

1. In **Port Forwarding**, create a **Local** rule and select the SSH host you use to connect to the SBS server.
2. Set the local bind address to `127.0.0.1` and the local port to `13873`. For the destination on the server, enter `127.0.0.1` and port `13873` (or your configured `--console-port`).
3. Save and start the rule. While it is active, open <http://127.0.0.1:13873> in the phone’s browser.

For an illustrated mobile example, see [tip 4 in the Termius guide](https://termius.com/blog/8-tips-for-using-ai-agents-on-mobile-in-termius).

The editor has no login. Anyone with access to this loopback port can read client URLs and change the configuration. Its API and assets are served only on the editor port.

The console follows the device color scheme by default. The sun/moon button in the top bar switches themes and remembers the selection in this browser.

The console opens on an overview with links to clients, subscriptions, templates and server settings. Select **Configuration** in the top bar to return to it. Each console section and editor has a bookmarkable URL. For example, `/#/subscriptions` opens the shared subscriptions list and `/#/clients?client=Alice` opens Alice’s editor. Reloading opens the saved configuration for the same selection. The browser’s Back and Forward buttons navigate between selections.

- In **Clients**, use the pencil, name or avatar to open the client dialog, or add or duplicate a client. Select shared subscriptions and edit personal sources and their filters in that dialog. **Save client** applies the whole draft in one save. The link button in the list copies the effective client URL. A duplicate inherits the template and subscriptions and gets its own token. Clients with automatic tokens are identified by tag, so renaming one changes its URL unless you migrate its token first.
- In **Subscriptions**, open a shared source with the pencil or create one. Under **Clients**, check or uncheck clients and click **Save subscription**. One save updates the source and its tag references in the selected clients’ `subscriptions` lists. The list shows the clients using each source and its exclusion rules. Changes to a shared source apply to all its clients. Renaming it also updates references in the host config. Update named references in external template files separately.
- Under **Exclusions** on a shared or personal source, choose **Configure** to load the feed, search for individual proxies, or exclude whole protocols, individual protocol variants, countries, or individual US cities. Checked boxes mean **exclude**. The remaining node count combines all filters, including case-sensitive substring rules. The country filter reads a leading flag (such as 🇺🇸) or uppercase country code (such as `US-`) from each node name, even when `emojify` is off.
- In **Templates**, use the pencil to open a shared file in a dialog with JSON syntax highlighting and line numbers. The toolbar shows up to three clients using the file, including clients whose paths resolve to the same symlink target. Hover over **+N** to see the remaining names. **Format** indents the JSON draft. **Save** writes the file atomically and takes effect on the next client request. The console checks the JSON object and local outbound/subscription structure without downloading subscriptions. A conflicting file edit requires reloading the template.
- In **Server**, edit the public port and TLS paths. CLI overrides still take precedence.

Saving validates the host configuration, preserves HuJSON comments on untouched fields and atomically replaces the config file. The service user needs write access to the config directory to save edits. If validation or replacement fails, the editor shows the error and the public server keeps the previous configuration. A stale browser edit is rejected if the file changed. Template files are saved in their own directories, which must also be writable to edit them.

Client `path` values continue to work directly and are relative to the service working directory unless absolute. The template list includes those paths automatically. To keep additional templates available before assigning them to clients, add them in **Templates** or set the optional host config field `"template_files": ["templates/shared.json", "templates/mobile.json"]`. Adding a path opens the existing file or offers an initial template for a new file in an existing directory. New template files use `.json`. Removing an unused path from the list keeps the file on disk. A client's path field suggests known paths and also accepts a path entered manually.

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
| `exclude_protocols` | string[] | Protocol families or individual variants, e.g. `["vmess", "vless/ws+tls", "shadowsocks/plain"]` |
| `exclude_countries` | string[] | Country codes to exclude by leading flag or country code (e.g. `["FR","GB"]`, with `UK` treated as `GB`) |
| `exclude_servers` | string[] | Exact server group IDs, e.g. `["tr-global0","proxy.example.org"]` |
| `exclude_cities` | string[] | US city IDs from node names, e.g. `["us-nyc","us-lv"]` |
| `exclude_nodes` | string[] | Exact source-entry IDs selected in the editor. IDs survive feed reordering. A changed source entry can get a new ID. |
| `encoding` | string | `auto` (default), `plain`, or `base64` |
| `format` | string | `auto` (default), `uri`, or `clash` |

#### Protocol variants

In **Exclusions → Protocols**, each protocol family is a parent checkbox. Indented checkboxes select individual transports or plugins. For example, `vless/ws+tls` and `vless/tcp+reality` are independent, as are `trojan/tcp+tls` and `trojan/ws+tls`. For Shadowsocks, use `shadowsocks/plain` for nodes without a plugin and `shadowsocks/v2ray` for the v2ray plugin. Selecting a whole family under **Protocols** covers all its variants. Clearing it restores the individual selections.

SBS reads connection settings from Clash or URI entries. It also recognizes Xeovo-style name suffixes such as `(VLESS (TCP + REALITY))` and `(Shadowsocks (v2ray))` when the source omits the corresponding details. The preview lists variants found in the feed and retains saved exclusions if a variant disappears.

#### Server groups

Under **Exclusions → Servers**, each server shows its endpoint count. All servers show their endpoints by default. **Hide nodes excluded by other filters** hides endpoints excluded by country, city, protocol, variant or a name fragment. A partially visible group shows how many endpoints those rules hid. Server and individual endpoint selections stay available for editing. Search this tree by server, node name, address or protocol. A server checkbox always applies to the whole group, including endpoints hidden by the search. A checkbox with a dash indicates individual selections. Checking the server excludes every endpoint in the group. Clearing it restores the individual selections. For Xeovo names such as `🇹🇷 xeo tr-global0 (Trojan (TLS))`, SBS uses the full token after `xeo` or `xeovo`. When the name has no such token, a hostname like `tr-global0.xeovo.eu` or `tr-global0.xeovo.net` also maps to `tr-global0`. Other entries use their server hostname or IP address. IDs match exactly, ignoring case. Selecting `tr-global0` also excludes future endpoints in that group while keeping `ca-global0` and `tr-global01`.

#### US city filters

The console groups US nodes by the **naming convention used in Xeovo feeds**. For a node already identified as US by its leading flag or country code, SBS looks for a token starting with `us-<code>-` at the start of the name or after whitespace. The code is two or three ASCII letters, matched case-insensitively. For example, `🇺🇸 xeo us-nyc-GlobalCDN1` belongs to `us-nyc`. Both URI and Clash subscriptions use the node name for this lookup.

In **Exclusions → Countries**, each US city in the feed has its own chip, such as **🇺🇸 US — Miami**, next to the **🇺🇸 US** country chip. Recognized names include `us-dal` (Dallas), `us-mia` (Miami), `us-slc` (Salt Lake City), `us-nyc` (New York) and `us-lv` (Las Vegas). Other matching codes appear as IDs. Hosts and IP addresses are not used to infer a location. A US node without a matching city token can still be excluded with the **US** checkbox. Selecting **US** covers every US node; clearing it restores the individual city selections.

#### Emoji tags

With `"emojify": true`, SBS adds the country flag to names with a recognized country prefix and uses 🏳️‍🌈 when the country is unknown.

| Tag | Result |
|-----|--------|
| US / Trojan | 🇺🇸 US / Trojan |
| JP-Tokyo | 🇯🇵 JP-Tokyo |
| DE Germany | 🇩🇪 DE Germany |
| 🇺🇸 xeo us-slc | 🇺🇸 xeo us-slc |
| Node 01 | 🏳️‍🌈 Node 01 |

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
- **Clash YAML** — a document with a `proxies:` list or a top-level list of proxy definitions. A `type: select` group references nodes by name. SBS imports the connection settings from the proxy definitions, including `reality-opts` for VLESS over TCP. Both URI and Clash subscriptions can be base64-encoded.

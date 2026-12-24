# F50 hotspot WebUI integration

Open **Profiles** and use the existing node and route-rule editors on **Active configuration**. Those editors read from and save to the one root-managed sing-box configuration. There is no separate hotspot page, persisted GUI profile, or WebUI-managed core in this mode. Its HTTP routes require an authenticated WebUI with a configured password. The unprivileged WebUI calls a root companion over a local Unix socket; the manager accepts the root or Android shell UID and exposes only the bounded hotspot policy. It never returns existing node passwords or the selector API credential.

Build with the same Android Go target used for the WebUI, with frontend assets built first:

```sh
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o webui.for.singbox .
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o hotspot-manager ./cmd/f50-hotspot-manager
```

The managed deployment uses root-only configuration and binaries in `/data/adb/f50-hotspot-proxy`. It requires an existing validated `pilot.json`, `sing-box`, `clash.curlrc`, rule-set files, and the existing reversible `firewall.sh` and `failover.sh`. Place `hotspot-manager` alongside them, and use the accompanying `supervisor.sh` and `boot-entry.sh` for Magisk late-start. Never copy live secrets into the repository. This does not start the WebUI itself at boot. Start the WebUI service with `WEBUI_MANAGED_HOTSPOT=1`, so it cannot start a standalone core even if the manager is still starting. The active configuration will appear unavailable if the manager is down (never replaced by a local profile).

The UI can change Trojan nodes and add domain-suffix routing rules. Silk and Soul are reserved; default fallback, OpenAI routing, the mainland rule sets, interface scope, and EasyTier/FRP bypass remain separate fixed policy. Use only a trusted management LAN; the private HTTP address itself does not add HTTPS encryption. Adding or changing a node requires a public address and certificate hostname. An empty password in the node editor preserves the existing credential. Existing passwords are never sent back to the browser.

The companion runs sing-box validation before an atomic write, rejects stale changes, and signals the supervisor to reload only the hotspot. It waits for a replacement process and tries to restore the last known configuration on failure. A successful apply can briefly interrupt hotspot traffic. The previous configuration is held in the root-only `pilot.previous.json`. Do not start the old trial and the managed hotspot supervisor together.

## Managed pages and staged imports

The overview reads the actual supervisor-backed status, failover probes and aggregate core traffic. No individual connections or controller credentials are returned. The rulesets page lists the active fixed rule sets separately from the resource library; binary or compound rules are not silently flattened to domain matches.

Subscriptions and rulesets use the original library editor and update functions. A subscription refresh or a scheduled update changes only the library, never the running policy. Use the explicit import action to select compatible Trojan nodes or simple source domain-suffix rules and apply them through the root companion's existing revision check, bounds, sing-box validation and rollback. Existing active nodes and rules are not replaced. An apply may briefly reload the actual hotspot, but browsing or updating the library does not.

The original scheduled task runner is active in managed mode for resource refresh only; standalone auto-start and resource-triggered kernel restart remain disabled.

# F50 hotspot WebUI integration

The Android-only **Hotspot** tab manages the running Magisk hotspot profile, not a second WebUI-managed core. Its HTTP routes require an authenticated WebUI with a configured password. The unprivileged WebUI calls a root companion over a local Unix socket; the manager accepts the root or Android shell UID and exposes only the bounded hotspot policy. It never returns existing node passwords or the selector API credential.

Build with the same Android Go target used for the WebUI, with frontend assets built first:

```sh
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o webui.for.singbox .
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -o hotspot-manager ./cmd/f50-hotspot-manager
```

The managed deployment uses root-only configuration and binaries in `/data/adb/f50-hotspot-proxy`. It requires an existing validated `pilot.json`, `sing-box`, `clash.curlrc`, rule-set files, and the existing reversible `firewall.sh` and `failover.sh`. Place `hotspot-manager` alongside them, and use the accompanying `supervisor.sh` and `boot-entry.sh` for Magisk late-start. Never copy live secrets into the repository. This does not start the separate WebUI itself at boot.

The UI can change Trojan nodes and add domain-suffix routing rules. Silk and Soul are reserved; default fallback, OpenAI routing, the mainland rule sets, interface scope, and EasyTier/FRP bypass remain separate fixed policy. Use only a trusted management LAN; the private HTTP address itself does not add HTTPS encryption. Adding or changing a node requires a public address and certificate hostname. Empty password preserves an existing node credential.

The companion runs sing-box validation before an atomic write, rejects stale changes, and signals the supervisor to reload only the hotspot. It waits for a replacement process and tries to restore the last known configuration on failure. A successful apply can briefly interrupt hotspot traffic. The previous configuration is held in the root-only `pilot.previous.json`. Do not start the old trial and the managed hotspot supervisor together.

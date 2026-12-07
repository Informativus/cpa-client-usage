<img src="assets/logo.svg" width="88" height="88" alt="CPA Client Usage logo">

# CPA Client Usage

Per-client API key usage analytics for [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI).

[中文安装与使用说明](README_CN.md)

The native plugin records official usage records in SQLite and serves a dashboard inside the management center. Filter by client key, provider, model, account, date, and outcome. The dashboard includes token and record trends, provider share, client rankings, P95 latency and streaming time to first token, HTTP failure groups, and CSV export.

The date calendar follows the CPAMC theme and dropdown styling, with keyboard navigation, inclusive range limits, and viewport-aware positioning.

## Install

Download the archive matching the **CPA server's** platform from [Releases](https://github.com/XuPaoYe/cpa-client-usage/releases). Release packages are available for Linux, macOS, and Windows on both amd64 and arm64. Linux libraries target Debian 12 / glibc 2.36.

Extract the library into the corresponding plugin directory, for example:

```text
plugins/linux/amd64/client-usage.so
plugins/linux/arm64/client-usage.so
plugins/darwin/amd64/client-usage.dylib
plugins/darwin/arm64/client-usage.dylib
plugins/windows/amd64/client-usage.dll
plugins/windows/arm64/client-usage.dll
```

Merge this block into the existing CPA configuration:

```yaml
plugins:
  enabled: true
  dir: "plugins"
  configs:
    client-usage:
      enabled: true
      database_path: "./data/client-usage.sqlite"
      timezone: "Asia/Shanghai"
      retention_days: 0
```

On Windows, keep the database in a directory whose permissions restrict access to the CPA service account and administrators. The database and its companion files inherit that directory’s access rules.

Restart CPA and open **用量统计** in the management center's plugin section. The dashboard currently uses Chinese labels.

The stable plugin is listed in the official store as **CPA Client Usage** (客户端 Key 用量统计). An optional alternate registry is:

```yaml
plugins:
  store-sources:
    - "https://raw.githubusercontent.com/XuPaoYe/cpa-client-usage/main/registry.json"
```

Starting with v0.1.16, the dashboard uses the current CPA login and has no separate password form. **Update the companion `management-client-usage.html` before updating the native plugin.** Stock CPAMC does not implement the session bridge yet. The [panel patch](integrations/cpamc-client-usage.patch) adds authenticated document loading, scoped data requests, and header refresh. Login works without remembering the password. Direct navigation to the old public dashboard returns 401; HTML, statistics, and CSV are served through CPA management authentication. The iframe never receives the management key.

v0.1.16 is a prerelease requiring the companion panel; v0.1.15 remains the plugin-store stable release until official panel integration is available. Existing collection and stored history are retained. See the [Chinese guide](README_CN.md) for installation and the pinned panel baseline.

## Accounting and storage

- Counts represent deduplicated **usage records**, including retries, account switches, and additional-model billing records. They are not exact client or upstream request counts. Rates and latency summaries use the same record unit.
- Total tokens use CPA's reported total. Cache and reasoning counters can overlap with input or output counters.
- Missing usage remains visible in record and failure counts. Partial records without a reported total are explicitly flagged, without guessing a sum.
- Explicit zero cache reads remain zero. Ambiguous historical or legacy cache counters are marked for review; raw counters remain available through JSON and CSV.
- Back up before upgrading. Versions from 0.1.13 migrate the database to schema 2 while preserving history and identities; downgrades require a pre-upgrade backup.
- Average latency and P95 exclude missing or zero measurements. Streaming TTFT uses reported positive measurements from streaming executions.
- The database stores HMAC key identifiers and masked key suffixes. Raw keys, request bodies, response bodies, and response headers are not persisted.
- WAL read snapshots allow report queries alongside ingestion. Event delivery still depends on the CPA host's in-memory queue.
- The default retention setting preserves all history. A positive day count enables irreversible cleanup of expired events, which removes those events from reports.

## Build and validate

Requires Go 1.26+, a C compiler, Node.js 24+, npm, and Python 3.

```sh
make verify
make package
```

Build Linux packages with the Debian 12 toolchain:

```sh
docker build --output type=local,dest=dist -f Dockerfile.linux .
python3 scripts/container-smoke.py dist/client-usage_0.1.16_linux_amd64.zip --platform linux/amd64
```

Use arm64 in the filename and platform option on Linux arm64. The container test uses the official CPA image and local synthetic Codex/Gemini upstreams.

Compatibility was checked against CPA v8.1.16 and CPAMC commit d4c948e95278cd73f8b9f9a1d949bb43f90cdd3d. See the [validation record](docs/VALIDATION_CN.md) for test scope.

## License

MIT. See [third-party notices](THIRD_PARTY_NOTICES.md) for the management panel components and dependency licenses.

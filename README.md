<p align="center">
  <a href="https://www.upti.my/?utm_source=github&utm_medium=readme&utm_campaign=uptimyctl">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://www.upti.my/brand/uptimy-logo-white.svg">
      <img src="https://www.upti.my/brand/uptimy-logo.svg" alt="Uptimy" height="48">
    </picture>
  </a>
</p>

<h3 align="center">uptimyctl</h3>

<p align="center">
  Uptimy from your terminal.<br>
  Manage monitors, cron jobs, incidents, status pages, alerts and reports, or keep a whole workspace in one file your agent edits.
</p>

<p align="center">
  <a href="https://github.com/uptimy/uptimyctl/releases/latest"><img src="https://img.shields.io/github/v/release/uptimy/uptimyctl" alt="Release"></a>
  <a href="https://github.com/uptimy/uptimyctl/actions/workflows/ci.yml"><img src="https://github.com/uptimy/uptimyctl/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/uptimy/uptimyctl" alt="License"></a>
</p>

<p align="center">
  <a href="#installation">Install</a> ·
  <a href="#workspace-as-a-file-export--plan--apply">Workspace as a file</a> ·
  <a href="https://www.upti.my/docs/cli">Docs</a>
</p>

---

The command-line tool for [Uptimy](https://www.upti.my) workspaces, for you, for CI and for coding agents. Every command takes `-o json`; [AGENTS.md](AGENTS.md) is the guide for agents.

## Installation

### Quick install (Linux / macOS)

```bash
curl -sSfL https://raw.githubusercontent.com/uptimy/uptimyctl/master/scripts/install.sh | sudo bash
```

To install a specific version:

```bash
curl -sSfL https://raw.githubusercontent.com/uptimy/uptimyctl/master/scripts/install.sh | UPTIMYCTL_VERSION=1.0.0 sudo bash
```

### Install with `go install`

```bash
go install github.com/uptimy/uptimyctl@latest
```

### Build from source

Requires Go 1.25+.

```bash
git clone https://github.com/uptimy/uptimyctl.git
cd uptimyctl
make build
```

The binary is placed in `bin/uptimyctl`. To install it system-wide:

```bash
sudo cp bin/uptimyctl /usr/local/bin/
```

### Update

```bash
uptimyctl update          # sudo uptimyctl update if it's in /usr/local/bin
uptimyctl update --check  # only tell me whether there's a newer release
```

`update` installs the latest release for your platform, checked against its
`checksums.txt`, like the install script does. Builds from source (`go install`,
`make build`) report version `dev` and are updated the way they were built.

In a terminal, uptimyctl says when a newer release is out, after a command's
output (failed commands included). It looks this up on GitHub at most once a
day and caches it in `~/.config/uptimyctl/update-check.json`. It stays quiet
with `-o json`, in CI (`CI` set), when stderr isn't a terminal, and with
`UPTIMYCTL_NO_UPDATE_CHECK=1`.

### Uninstall

```bash
curl -sSfL https://raw.githubusercontent.com/uptimy/uptimyctl/master/scripts/uninstall.sh | sudo bash
```

To keep your config (`~/.config/uptimyctl`):

```bash
curl -sSfL https://raw.githubusercontent.com/uptimy/uptimyctl/master/scripts/uninstall.sh | UPTIMYCTL_KEEP_CONFIG=1 sudo bash
```

## Authentication

```bash
# Opens your browser: pick a workspace and approve. uptimyctl exchanges the
# one-time code it gets back (OAuth with PKCE) for an API key and saves it to
# ~/.config/uptimyctl/config.yaml. Keys are named "uptimyctl (<hostname>)"
# and expire after 90 days.
uptimyctl auth login

# Over SSH or on a headless machine: open the printed URL anywhere, paste the code
uptimyctl auth login --no-browser

# Or pipe an existing key (create one at Settings > API Keys)
echo "$UPTIMY_KEY" | uptimyctl auth login

# Or use environment variable
export UPTIMYCTL_API_KEY=upt_abc123...

# Or pass per-command
uptimyctl --api-key upt_abc123... applications list
```

## Commands

### Applications

```bash
uptimyctl applications list
uptimyctl apps list                              # alias
uptimyctl applications get <uuid>
uptimyctl applications create --name "api" --description "Public API"
uptimyctl applications update <uuid> --name "api-v2"
uptimyctl applications delete <uuid>             # deletes its healthcheck too
```

### Healthchecks

```bash
uptimyctl healthchecks list
uptimyctl hc list                                # alias
uptimyctl healthchecks get <uuid>
uptimyctl healthchecks upsert --application <app-uuid> -f check.json   # create or update
uptimyctl healthchecks bulk -f monitors.json     # create apps + checks in one call
uptimyctl healthchecks trigger <uuid>            # trigger immediate check
uptimyctl healthchecks pause <uuid>              # disable/pause healthcheck
uptimyctl healthchecks resume <uuid>             # enable/resume healthcheck
uptimyctl healthchecks tag <uuid> --tag production --tag api   # replace its tags (names or ids)
uptimyctl healthchecks tag <uuid> --clear        # remove all tags
uptimyctl healthchecks delete <uuid>             # delete healthcheck
```

See `uptimyctl healthchecks upsert --help` and `uptimyctl healthchecks bulk --help` for the JSON spec formats.

When a healthcheck counts as down or degraded, and whether degraded opens an incident, are fields of its spec (`confirmRegions`, `slowThresholdMs`, `slowWindowMinutes`, `alertOnDegraded`); see `uptimyctl healthchecks upsert --help`.

### Status Pages

```bash
uptimyctl status-pages list
uptimyctl sp list                                # alias
uptimyctl status-pages get <uuid>
uptimyctl status-pages create -f page.json
uptimyctl status-pages update <uuid> -f page.json
uptimyctl status-pages delete <uuid>

uptimyctl status-pages groups list <status-page-uuid>
uptimyctl status-pages groups create <status-page-uuid> -f group.json
uptimyctl status-pages groups update <status-page-uuid> <group-uuid> -f group.json
uptimyctl status-pages groups delete <status-page-uuid> <group-uuid>
```

### Analytics

```bash
# Check history: every result, as far back as your plan's window.
# --from/--to take RFC3339 timestamps or a duration back from now (12h, 7d)
uptimyctl analytics results <healthcheck-uuid>                  # newest first, 100 a page
uptimyctl analytics results <healthcheck-uuid> --failures --from 7d --all
uptimyctl analytics summary <healthcheck-uuid> --by-region --compare   # exact p50/p95/p99, failure causes
uptimyctl analytics export <healthcheck-uuid> --from 30d --file results.csv   # CSV or --format ndjson, 31 days a file

# Checks, uptime and exact percentiles per minute, hour, day or month (step follows the range)
uptimyctl analytics series <healthcheck-uuid>                   # last 24 hours, hourly
uptimyctl analytics series <healthcheck-uuid> --from 2h --by-region --phases
uptimyctl analytics series <healthcheck-uuid> --from 90d --step 1d --tz Europe/Berlin
```

### Incidents

```bash
uptimyctl incidents list
uptimyctl incidents list --status Resolved --severity critical
uptimyctl incidents get <uuid>                   # includes who the on-call escalation paged
uptimyctl incidents stats

# "I'm on it": acknowledge as yourself, which stops the on-call escalation
uptimyctl incidents ack <uuid>

# Create an incident and publish it to a status page in one call
uptimyctl incidents create --title "API Down" --severity critical \
  --status-page <status-page-uuid>

# Partial update: only the flags you pass are changed
uptimyctl incidents update <uuid> --status Investigating

# Post a public update, optionally transitioning status in the same command
uptimyctl incidents add-update <uuid> --message "Root cause found" --status Identified
uptimyctl incidents updates <uuid>               # list the timeline

# Publish/unpublish on status pages without touching other fields
uptimyctl incidents publish <uuid> --status-page <status-page-uuid>
uptimyctl incidents unpublish <uuid> --all

# Resolve with a final public note
uptimyctl incidents resolve <uuid> --message "Fix deployed, all systems normal."

# Attach a post-mortem (appended to the description and posted as a public update)
uptimyctl incidents post-mortem <uuid> -f post-mortem.md
```

Incident statuses: `Created`, `Acknowledged`, `Investigating`, `Identified`, `Monitoring`, `Resolved`. An incident is visible on a status page once published to it; individual updates appear publicly only when posted with `--public=true` (the default).

### On-call

```bash
uptimyctl on-call             # who's on call now in each schedule, until when, and who's next
uptimyctl on-call -o json     # the next 7 days of shifts, with emails
```

Schedules are set up in the Uptimy app.

### Deploys

Record a deploy when your pipeline ships a change. An incident that opens on one of its monitors within the hour after it is linked to it, and its alerts and "Investigate with AI" prompt name the deploy. Railway, Render and Vercel deploys of imported services are recorded on their own.

```bash
# One call after the deploy finished
uptimyctl deploy start --service checkout-api --monitors tag:checkout --status succeeded

# Around the deploy (prints the uuid only, for scripts)
DEPLOY=$(uptimyctl deploy start --service checkout-api --url "$PR_URL" --author claude-code --monitors tag:checkout)
uptimyctl deploy finish "$DEPLOY"                  # or --status failed --reason "<CI error>"

uptimyctl deploy list --monitor "Checkout API"
```

`--version` defaults to the current git commit and `--author` to `$UPTIMY_DEPLOY_AUTHOR`, then the commit author. `--monitors` takes `tag:<name>`, monitor or cron monitor names and uuids; without it the deploy covers every monitor in the workspace. A failed deploy opens an incident for its service, with `--reason` as its error, so whoever shipped it hears about it; retries repeat on that incident and the next successful deploy of the service resolves it. It isn't counted as downtime, and monitors' incidents are never linked to a failed deploy.

### Verify

Check that a deploy works before you call it done: `verify` runs the monitors' checks now, from every region they run in, and waits for the results. It exits 1 if any region fails or doesn't report in time, so a pipeline can stop or roll back.

```bash
uptimyctl deploy start --service checkout-api --monitors tag:checkout --status succeeded
uptimyctl verify --monitors tag:checkout                 # waits up to 5m (--within)
uptimyctl verify --monitors "Checkout API" -o json       # passed, and each region's result
```

`--monitors` takes `tag:<name>`, monitor names and uuids. Cron monitors can't be run on demand and monitors an Uptimy Agent runs can't be triggered from Cloud, so both are skipped with a note. A failed check has already been rechecked by the checker, as on a scheduled run.

### Maintenances

```bash
uptimyctl maintenances list
uptimyctl maint list                             # alias

uptimyctl maintenances create \
  --title "Database migration" \
  --start-at "2026-04-10T02:00:00Z" \
  --finish-at "2026-04-10T04:00:00Z" \
  --description "Primary DB failover, expect brief write errors" \
  --status-page <status-page-uuid>

uptimyctl maintenances update <uuid> --finish-at "2026-04-10T05:00:00Z"
uptimyctl maintenances start <uuid>              # -> In Progress
uptimyctl maintenances resolve <uuid>            # -> Completed
uptimyctl maintenances cancel <uuid>             # -> Cancelled
uptimyctl maintenances delete <uuid>
```

### Heartbeats

Dead man's switches for cron jobs and workers: a heartbeat alerts when check-ins stop.

```bash
uptimyctl heartbeats list
uptimyctl heartbeats create --name "Nightly backup" --interval 24h --grace 30m   # prints the ping URL
uptimyctl heartbeats create --name "Report" --cron "0 9 * * 1-5" --timezone Europe/Berlin   # at set times
uptimyctl heartbeats create -f heartbeat.json            # full spec, e.g. multi-step heartbeats
uptimyctl heartbeats create --name "Backup" --client-ref backup-prod             # idempotent: reruns reuse it
uptimyctl heartbeats get <uuid>                          # includes pingUrl
uptimyctl heartbeats update <uuid> --interval 12h        # only the flags you pass change
uptimyctl heartbeats pause <uuid>
uptimyctl heartbeats resume <uuid>
uptimyctl heartbeats ping <uuid>                         # send a test check-in
uptimyctl heartbeats tag <uuid> --tag production,cron    # replace its tags; --clear removes them
uptimyctl heartbeats export <uuid> --from 30d --file runs.csv   # its runs (ended cycles), CSV or --format ndjson
uptimyctl heartbeats delete <uuid>
```

Durations accept `90s`, `5m`, `1h`, `24h` or plain seconds. New heartbeats default to `--interval 1h --grace 5m`, like the web app. `--cron` takes a five-field expression or `@daily`-style shortcut in `--timezone` (default UTC) instead of an interval; `--interval` on a cron heartbeat switches it back. In the monitored job itself, call the ping URL directly (no API key needed):

```bash
0 3 * * *  /usr/local/bin/backup.sh && curl -fsS https://ping.upti.my/<id>
```

Or let uptimyctl run the job and check in with its exit code (`?exit_code=N`). Create the heartbeat with `--check-exit-code` so a non-zero code fails the run (a rule on its step; plain check-ins without an exit code fail too). The output stays on your terminal and uptimyctl exits with the job's code. A ping URL needs no API key; `--step` completes one step of a heartbeat with steps, e.g. each stage of an agent pipeline.

```bash
uptimyctl heartbeats create --name "Backup" --interval 24h --check-exit-code
uptimyctl heartbeats run https://ping.upti.my/<id> -- /usr/local/bin/backup.sh
uptimyctl heartbeats run "$PING_URL" --step code -- claude -p "Fix issue 42"
```

### Tags

```bash
uptimyctl tags list                                      # the workspace's tags (create them in the app)
```

Tags filter the lists in the app and workflow Filter nodes. `healthchecks tag` and `heartbeats tag` replace a monitor's tags, agent-managed monitors included.

### Secrets

Passwords and tokens checks use as `{{secret.NAME}}`: in HTTP, GraphQL and MCP URLs, headers and bodies, and in browser check environment variables. Values are stored encrypted, masked as `***` in results and never shown again.

```bash
uptimyctl secrets list                                   # names, where they may be sent, the checks that use them
uptimyctl secrets set API_TOKEN                          # asks for the value without echo
printf %s "$TOKEN" | uptimyctl secrets set API_TOKEN \
  --allowed-host api.example.com                         # or from stdin, sent only to that host
uptimyctl secrets set API_TOKEN --keep-value --any-host  # change the hosts, keep the value
uptimyctl secrets delete API_TOKEN                       # refused while a check uses it
```

In `uptimy.yaml`, reference a secret where the value goes; `export` writes references, never values, so the file is safe to commit:

```yaml
monitors:
  - name: Account API
    target: https://api.example.com/me
    config:
      headers:
        Authorization: "Bearer {{secret.API_TOKEN}}"
```

`plan` and `apply` stop when the file uses a secret the workspace doesn't have, with the `secrets set` command that creates it.

### Dependencies

Follow the third-party services Uptimy measures (GitHub, Cloudflare, Stripe, ...). When a followed service goes down, your workspace gets its own incident and your alert workflows run.

```bash
uptimyctl dependencies catalog                   # every service you can follow, with status and 30-day uptime
uptimyctl dependencies list                      # what this workspace follows
uptimyctl dependencies get github                # probes (website, API, ...), their status, which ones you follow
uptimyctl dependencies follow github             # follow every probe
uptimyctl dependencies follow github --probe rest-api --probe git-operations   # exactly these probes
uptimyctl dependencies unfollow github           # also resolves its open incident here
```

### Reports

Uptime reports: availability against the SLA target, downtime, incidents and planned maintenance for any period. Months, quarters, ranges and the current week need the Growth plan or above; the sent weekly report (`--week`) is on every plan.

```bash
uptimyctl reports list                                   # the workspace's reports
uptimyctl reports get                                    # last 30 days, every monitor
uptimyctl reports get --last 7d --report Acme            # a client's report by name
uptimyctl reports get --week                             # the latest sent weekly report
uptimyctl reports get --month 2026-09
uptimyctl reports get --quarter 2026-Q3 -o json
uptimyctl reports get --from 2026-09-01 --to 2026-09-15 --csv days > days.csv
```

`--csv` prints `monitors`, `days`, `incidents` or `maintenance` rows.

### Schedulers (Regions)

```bash
uptimyctl schedulers list                        # Default = where new checks run
uptimyctl regions list                           # alias
uptimyctl schedulers get <uuid>
```

### Workspace as a file (export / plan / apply)

```bash
uptimyctl export -f uptimy.yaml                  # monitors, heartbeats, status pages, alerts, fixes, reports
uptimyctl plan -f uptimy.yaml                    # what applying it would change
uptimyctl apply -f uptimy.yaml                   # show the plan, ask, apply
uptimyctl apply -f uptimy.yaml --yes --prune     # no question; also remove what the file lacks
```

Matched by name. Things not in the file are kept unless `--prune` is given.
Agent-managed monitors and workflows made in the workflow editor are never
exported or changed. The file format is in [AGENTS.md](AGENTS.md#the-workspace-as-a-file).

### Version

```bash
uptimyctl version
```

## Global Flags

| Flag | Description |
|------|-------------|
| `--api-key` | API key (overrides config and env) |
| `--api-url` | API base URL (overrides config and env) |
| `--incidents-api-url` | API base URL for incidents and maintenances (overrides config and env) |
| `--heartbeats-api-url` | API base URL for heartbeats (overrides config and env) |
| `--reports-api-url` | API base URL for uptime reports (overrides config and env) |
| `--analytics-api-url` | API base URL for check history: results, summaries, exports (overrides config and env) |
| `-o, --output` | Output format: `table` (default), `json` |

## Automation

`uptimyctl` is designed to work well in CI, scripts, and AI-driven tooling.

```bash
# Non-interactive auth
UPTIMYCTL_API_KEY=upt_abc123... uptimyctl applications list -o json

# Pause or resume a healthcheck
UPTIMYCTL_API_KEY=upt_abc123... uptimyctl healthchecks pause <uuid> -o json
UPTIMYCTL_API_KEY=upt_abc123... uptimyctl healthchecks resume <uuid> -o json

# Copy a workspace's setup to another one
UPTIMYCTL_API_KEY=upt_prod... uptimyctl export -f uptimy.yaml
UPTIMYCTL_API_KEY=upt_staging... uptimyctl apply -f uptimy.yaml --yes -o json

# Inspect auth or version as JSON
uptimyctl auth status -o json
uptimyctl version -o json
```

Config file location: `~/.config/uptimyctl/config.yaml`

```yaml
api_url: https://api.upti.my
incidents_api_url: https://workflows.upti.my
heartbeats_api_url: https://heartbeats.upti.my
reports_api_url: https://reports.upti.my
api_key: upt_abc123...
```

> `incidents` and `maintenances` are served from a separate domain (`incidents_api_url`), `heartbeats` from another (`heartbeats_api_url`) and `reports` from a third (`reports_api_url`); all other resources use `api_url`.

Environment variables override the config file:

| Variable | Description |
|---|---|
| `UPTIMYCTL_API_KEY` | API key |
| `UPTIMYCTL_API_URL` | API base URL |
| `UPTIMYCTL_INCIDENTS_API_URL` | API base URL for incidents and maintenances |
| `UPTIMYCTL_HEARTBEATS_API_URL` | API base URL for heartbeats |
| `UPTIMYCTL_REPORTS_API_URL` | API base URL for uptime reports |
| `UPTIMYCTL_ANALYTICS_API_URL` | API base URL for check history |

## Help & support

- **Questions and setup help:** ask in [Discord](https://www.upti.my/discord), in the **#help** forum. Say which version you run (`uptimyctl version`) and the command you ran.
- **Bugs and feature requests:** [open an issue](https://github.com/uptimy/uptimyctl/issues/new/choose).
- **Security issues:** report them privately, see [SECURITY.md](SECURITY.md).
- **Uptimy account or billing:** [support@upti.my](mailto:support@upti.my).

## Contributing

Bug reports, fixes and new commands are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for setup and how the code is laid out. Report security issues privately ([SECURITY.md](SECURITY.md)).

```bash
make test         # tests with the race detector
make lint         # golangci-lint, as in CI
make build        # bin/uptimyctl
```

## License

[Apache-2.0](LICENSE)

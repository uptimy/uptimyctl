# AGENTS.md

This repository is a Go CLI for managing upti.my workspaces.

## Build and Validation

- Build: `make build`
- Test: `make test`
- Lint: `make lint`
- Format: `make fmt`

## Authentication

- Preferred non-interactive auth for automation: `UPTIMYCTL_API_KEY=upt_...`
- Config file path: `~/.config/uptimyctl/config.yaml`
- Default API URL: `https://api.upti.my`
- Optional override for non-production or local API usage: `--api-url` or `UPTIMYCTL_API_URL`
- `incidents` and `maintenances` use a separate domain (default `https://workflows.upti.my`), overridable via `--incidents-api-url` or `UPTIMYCTL_INCIDENTS_API_URL`
- `heartbeats` use a separate domain (default `https://heartbeats.upti.my`), overridable via `--heartbeats-api-url` or `UPTIMYCTL_HEARTBEATS_API_URL`
- `reports` use a separate domain (default `https://reports.upti.my`), overridable via `--reports-api-url` or `UPTIMYCTL_REPORTS_API_URL`
- check history (`analytics results`, `summary`, `export`, `heartbeats export`) uses a separate domain (default `https://analytics.upti.my`), overridable via `--analytics-api-url` or `UPTIMYCTL_ANALYTICS_API_URL`

## Secrets

- Credentials in checks are workspace secrets: `{{secret.NAME}}` in headers, URLs, bodies or browser env values, never the literal value in `uptimy.yaml`.
- Create one with `printf %s "$VALUE" | uptimyctl secrets set NAME` (stdin, so it stays out of shell history); nothing reads a value back.

## Machine-Friendly Usage

- Prefer `-o json` for automation and AI agents.
- Use environment variables instead of interactive login in CI.
- Example:

```bash
UPTIMYCTL_API_KEY=upt_... uptimyctl applications list -o json
UPTIMYCTL_API_KEY=upt_... uptimyctl healthchecks pause <uuid> -o json
UPTIMYCTL_API_KEY=upt_... uptimyctl export -f uptimy.yaml
```

## The Workspace as a File

The way to set up a whole workspace: keep it in `uptimy.yaml` in the repo,
change the file, show the plan, apply it. Monitors, heartbeats, status pages,
alerts, fix workflows and reports are matched by name.

```bash
uptimyctl export -f uptimy.yaml                    # Start from the live workspace
# ... edit uptimy.yaml ...
uptimyctl plan -f uptimy.yaml                      # Show the changes; ask the user before applying
uptimyctl apply -f uptimy.yaml --yes -o json       # --yes: there's no terminal to ask in
```

```yaml
version: 2
monitors:
  - name: Website
    target: https://acme.com                       # http by default; also ssl, tcp, ping, dns, mcp
    tags: [prod]
  - name: acme.com SSL
    type: ssl
    target: acme.com
heartbeats:
  - name: Nightly backup
    cron: "0 2 * * *"
    timezone: Europe/Berlin
statusPages:
  - name: Acme Status
    public: true
    groups:
      - name: Services
        monitors: [Website, Nightly backup]
alerts:
  - name: Prod to #ops
    to: { integration: slack }                     # a connected integration; or emails: [...], webhook: https://...
    tags: [prod]
reports:
  - name: All monitors                             # the default report: every monitor, can't be removed
    schedule: weekly
    emails: [ops@acme.com]
  - name: Globex                                   # one per client (Growth and above)
    tags: [globex]                                 # or monitors: [...]; neither = every monitor
    sla: 99.5
    emails: [cto@globex.com]                       # emailed monthly on the 1st at 09:00
    brand: { name: Globex, color: "#0055ff" }
fixes:
  - name: Coding agent fixes prod                  # incidents go to the coding agent, which opens a PR
    agent: { github: github }                      # a connected GitHub integration; or webhook: https://...
    page: { onCall: Primary }                      # an on-call schedule; or emails: [...]
    tags: [prod]                                   # pages after 30 min open or 3 fix attempts
```

Defaults are left out: every region (on Free the default one; `regions: [Singapore]`
picks another), every 60s (ssl hourly),
30s timeout, opened and resolved incidents; reports at 99.9%, monthly on the
1st at 09:00 in the default report's timezone when they have emails, read on
demand when not. Things not in the file are kept unless `--prune` is given;
agent-managed monitors and workflows made in the workflow editor are never
touched, and the default report is never removed. A file with no `reports:`
section (exported before reports were in it) leaves reports alone, and one with no
`fixes:` section leaves fix workflows alone. Integrations (Slack, GitHub and
the like), on-call schedules, report share links and logos are set up in the app.

## Configuring Monitoring Command by Command

A typical agent flow to set up and verify monitoring:

```bash
# 1. Create applications and healthchecks (one call, all-or-nothing)
uptimyctl healthchecks bulk -f monitors.json -o json

# 2. Tune when a check is down or degraded (fields of its spec: confirmRegions,
#    slowThresholdMs, slowWindowMinutes, alertOnDegraded; see healthchecks upsert --help)
uptimyctl healthchecks upsert --application <app-uuid> -f check.json -o json

# 3. Publish a status page and group checks on it
uptimyctl status-pages create -f page.json -o json
uptimyctl status-pages groups create <status-page-uuid> -f group.json -o json

# 4. Verify: trigger a check and read its results
uptimyctl healthchecks trigger <hc-uuid> -o json
uptimyctl analytics results <hc-uuid> --from 10m -o json   # the newest runs, the triggered one first
```

## Guarding Scheduled Jobs with Heartbeats

```bash
# 1. Create a heartbeat per job; --client-ref makes reruns idempotent
uptimyctl heartbeats create --name "Nightly backup" --interval 24h --grace 30m \
  --client-ref backup-prod -o json          # .credential.publicId -> ping URL (also: heartbeats get -> pingUrl)

# 2. The job calls its ping URL at the end of every successful run (no API key)
curl -fsS https://ping.upti.my/<publicId>

#    Or wrap the job: it checks in with ?exit_code=N and exits with the job's
#    code. Create the heartbeat with --check-exit-code so non-zero fails the run.
uptimyctl heartbeats run https://ping.upti.my/<publicId> -- ./backup.sh

# 3. Verify, and pause during planned downtime
uptimyctl heartbeats ping <uuid> -o json
uptimyctl heartbeats pause <uuid> -o json && uptimyctl heartbeats resume <uuid> -o json
```

Notes:

- `heartbeats update` is partial: it keeps steps and every field you don't pass.
- To watch an agent pipeline, create one heartbeat with `--no-schedule --max-run 1h --check-exit-code` and a step per stage (`-f` spec; the flag adds the exit-code rule to every step), then run each stage as `uptimyctl heartbeats run <ping URL> --step <key> -- <command>`. A failed stage marks the run failed; a pipeline that stops there fails it at `--max-run`.
- Uptimy Agent keys (scope `agent`) only see heartbeats they created; use a regular key for the CLI.

## Recording Deploys

When you ship a change, record it so an incident that follows names the change that likely caused it:

```bash
uptimyctl deploy start --service <service> --author <your agent name> --url <PR url> \
  --monitors tag:<tag> --status succeeded -o json
```

- Name yourself in `--author` (claude-code, codex, ...); people and agents see it on the incident.
- Pass `--monitors` (a tag is easiest); without it every monitor's next incident is linked to this deploy.
- For long deploys, `deploy start` before and `deploy finish <uuid> [--status failed --reason "<error>"]` after.
- A failed deploy opens an incident for the service (source `deploy.failed`) with the reason; the next successful deploy resolves it. When you're handed one, read the reason and the linked deploy, fix it, and ship again.
- `incidents get <uuid> -o json` returns the linked deploy as `deploy`.

Then verify the deploy before you report it done:

```bash
uptimyctl verify --monitors tag:<tag> -o json
```

- It runs the monitors' checks now from every region and waits (up to `--within`, default 5m). Exit 0 = every region passed; exit 1 = a region failed or didn't report.
- On failure read each region's `error` and `statusCode`, fix or roll back, deploy again and verify again.
- Cron monitors and Agent-run monitors are listed under `skipped`; they aren't checked.

## Letting a Coding Agent Fix Incidents

A fix workflow hands each new incident to a coding agent with a prompt:
investigate read-only, open a pull request with the fix, never merge or
deploy. A person is paged when the incident is still open after
`notFixedMinutes` (30) or after `maxFixAttempts` (3) fix attempts, which are
deploys recorded with `uptimyctl deploy` while it was open. Add it with
`fixes:` in `uptimy.yaml` (above) or the MCP tool `add_fix_workflow`.

Some steps only the person can take. Ask them, don't work around them:

- **Connect GitHub** under Settings → Integrations (https://app.upti.my/workspaces/settings/?tab=integrations), for the repository the agent works in. Fix workflows open issues there, labelled `uptimy` and `ai-fix`; they assign them to their agent or set it to watch the label.
- **Create an on-call schedule** at https://app.upti.my/on-call, or page emails instead.
- **Create an API key for CI** under Settings → API Keys (https://app.upti.my/workspaces/settings/?tab=api_keys) and store it as a CI secret (`UPTIMYCTL_API_KEY`) for `deploy` and `verify`. Never put the key from `uptimyctl auth login` in CI: it's the person's own key and expires after 90 days.

## Communicating Incidents

A typical agent flow when something breaks:

```bash
# 1. Open an incident and publish it on the status page immediately
uptimyctl incidents create --title "Elevated API errors" --severity high \
  --description "5xx rate above 10% on api.example.com" \
  --status-page <status-page-uuid> -o json

# 2. Post public updates as the investigation progresses.
#    --status transitions the incident in the same call.
#    Statuses: Created, Acknowledged, Investigating, Identified, Monitoring, Resolved
uptimyctl incidents add-update <uuid> --message "Investigating elevated error rates." --status Investigating -o json
uptimyctl incidents add-update <uuid> --message "Bad deploy identified, rolling back." --status Identified -o json

# 3. Resolve with a closing note for status page followers
uptimyctl incidents resolve <uuid> --message "Rollback complete, error rates back to normal." -o json

# 4. Attach a post-mortem afterwards (appends to the description and
#    posts it as a public update; use --no-public-update to skip the update)
uptimyctl incidents post-mortem <uuid> -f post-mortem.md -o json
```

Notes:

- `incidents update` and `maintenances update` are partial: only the flags you pass change.
- `incidents publish|unpublish` add/remove status pages without touching other fields; `--status-page` on `update` replaces the whole set.
- Public visibility is per status page (publish) and per update (`--public`, default true). Private updates (`--public=false`) are for internal notes.
- Only incidents created by hand or opened by Sentry can be resolved via the CLI; automatic (monitoring-created) incidents resolve themselves.
- Who to ping: `uptimyctl on-call -o json` lists who is on call now in each schedule and who's next. `incidents get <uuid> -o json` lists who the escalation paged as `pages`.
- `incidents ack <uuid>` acknowledges as the person the key belongs to and stops the escalation; ask the user before you do it, since it says they're on it.
- Maintenance lifecycle: `maintenances create` (Scheduled) -> `start` (In Progress) -> `resolve` (Completed) or `cancel` (Cancelled).

Commands that take complex payloads (`healthchecks upsert|bulk`, `status-pages create|update`, `status-pages groups create|update`) read a JSON spec with `-f <file>` or `-f -` for stdin; run them with `--help` to see the spec format.

## Third-Party Dependencies

```bash
uptimyctl dependencies list -o json                 # followed services and their status: "is it us or GitHub?"
uptimyctl dependencies get github -o json           # probes with status and uptime
uptimyctl dependencies follow stripe -o json        # outages then open incidents in this workspace
```

- `follow --probe <key>` replaces the followed set for that service; without `--probe` every probe is followed.
- The plan's public service limit applies when following a new service.

## Notes

- Do not commit real API keys or workspace exports containing secrets.
- Release flow is tag-based via GitHub Actions and GoReleaser.
- Install script: `scripts/install.sh`
- Self-update: `uptimyctl update` (`--check` only reports; `sudo` when installed in `/usr/local/bin`). The "newer release" notice (`cmd/notice.go`) only shows on a terminal: never with `-o json`, in CI, or with `UPTIMYCTL_NO_UPDATE_CHECK=1`. The archive names it downloads follow `.goreleaser.yaml`: change both together.
- Uninstall script: `scripts/uninstall.sh`

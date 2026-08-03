# Terraform Provider for Kuvasz Uptime

Manage the monitors and status pages of a self-hosted [Kuvasz Uptime](https://kuvasz-uptime.dev)
instance with Terraform.

Kuvasz is an open-source uptime monitor you run yourself. It can check HTTP
endpoints on a schedule, watch for heartbeats from jobs that are supposed to run
periodically, and publish a status page. This provider drives all three through
Kuvasz's v2 HTTP API, so your monitoring can live in the same repository as the
infrastructure it watches.

Built on the modern [terraform-plugin-framework](https://developer.hashicorp.com/terraform/plugin/framework).

## Requirements

- Terraform 1.0+ (or OpenTofu)
- A Kuvasz instance, version 4.x, reachable from wherever you run Terraform
- An API key for that instance

## Quick start

```hcl
terraform {
  required_providers {
    kuvasz = {
      source  = "socialtechnologylab/kuvasz"
      version = "~> 0.1"
    }
  }
}

provider "kuvasz" {
  # Or set KUVASZ_ENDPOINT / KUVASZ_API_KEY in the environment.
  endpoint = "https://uptime.example.com"
  api_key  = var.kuvasz_api_key
}

resource "kuvasz_http_monitor" "website" {
  name                  = "Website"
  url                   = "https://example.com"
  uptime_check_interval = 60
  ssl_check_enabled     = true
}

resource "kuvasz_push_monitor" "nightly_backup" {
  name               = "Nightly backup"
  heartbeat_interval = 86400
  grace_period       = 3600
  client_secret      = var.backup_heartbeat_secret
}

resource "kuvasz_status_page" "public" {
  title  = "Example Status"
  slug   = "example"
  public = true

  monitors = [
    "http:${kuvasz_http_monitor.website.name}",
    "push:${kuvasz_push_monitor.nightly_backup.name}",
  ]
}
```

Full reference documentation for the provider and each resource is in
[`docs/`](docs/), and on the Terraform Registry.

## Configuration

| Argument   | Environment variable | Description                                                                             |
| ---------- | -------------------- | --------------------------------------------------------------------------------------- |
| `endpoint` | `KUVASZ_ENDPOINT`    | Base URL of the instance, e.g. `https://uptime.example.com`. Do not include `/api/v2`.   |
| `api_key`  | `KUVASZ_API_KEY`     | API key, sent as the `X-API-KEY` header. Sensitive.                                       |

Both are required. Supplying them through the environment keeps the key out of
your configuration and out of `terraform plan` output.

## Resources

| Resource               | What it manages                                                        |
| ---------------------- | ---------------------------------------------------------------------- |
| `kuvasz_http_monitor`  | A scheduled HTTP(S) check, with optional keyword, header, status-code and latency expectations |
| `kuvasz_push_monitor`  | A heartbeat monitor (dead man's switch) for jobs that run periodically   |
| `kuvasz_status_page`   | A status page listing a chosen set of monitors                           |

All three support `terraform import` using the numeric ID Kuvasz assigns:

```bash
terraform import kuvasz_http_monitor.website 42
```

You can read the ID from the object's URL in the Kuvasz UI, or from the API.

## Things worth knowing

**Status pages reference monitors by name, and unknown names are dropped.**
A status page's `monitors` list holds strings like `http:Website` or
`push:Nightly backup`. If a reference does not resolve to an existing monitor,
Kuvasz accepts the request anyway and silently stores the page without it —
there is no warning and no error. This provider compares what it sent against
what came back and fails the apply, naming the references that were discarded,
so you never end up with a status page that is quietly missing a component.

Reference monitors through their resource attributes
(`"http:${kuvasz_http_monitor.website.name}"`) rather than typing the names as
literals. That gives Terraform a dependency to order operations by, so monitors
are created — and renamed — before the page that points at them.

**Duplicate entries in `monitors` are rejected at plan time.** Kuvasz stores the
list as a set and would silently deduplicate, which would show up as a diff that
never goes away.

**Order is preserved.** `monitors` is an ordered list and Kuvasz keeps the order
you give it, so it controls the order components appear on the page.

**Nothing forces a resource to be recreated.** Kuvasz can change every attribute
in place, including a monitor's `name`, a status page's `slug` and a push
monitor's `client_secret`. Renaming a monitor keeps its ID and its history, and
status pages follow the rename automatically. The provider therefore has no
`ForceNew`/`RequiresReplace` attributes at all.

**`ping_url` is derived, not read back.** Kuvasz does not return the heartbeat
URL for a push monitor, so the provider builds it from the provider `endpoint`
and the monitor's `client_secret`. It is marked sensitive because it embeds that
secret — anyone holding the URL can report the job as healthy. Read it with
`terraform output -raw`.

**Monitor names are unique per type.** An HTTP monitor and a push monitor may
share a name; two HTTP monitors may not. This is also why status page references
carry the `http:` / `push:` prefix.

**Objects deleted outside Terraform are removed from state**, not treated as an
error, so the next apply recreates them.

**If a resource type is managed by `kuvasz.yml`, it is read-only over the API.**
Kuvasz answers HTTP 405 in that case, and the provider reports which type is
affected and what to do about it. To manage a type with Terraform, remove its
section from the instance's `kuvasz.yml`.

## Known limitations

- ICMP monitors, maintenance windows and notification integrations are not
  managed by this provider. Integrations are referenced by name
  (`email:ops-oncall`) but must be configured on the Kuvasz instance itself.
- There are no data sources yet; everything is a managed resource.
- `request_body` is only accepted by Kuvasz as valid JSON.
- `uptime_status` is live data. It is exposed for convenience and changes
  outside of Terraform; do not build logic on it.

## Development

```bash
make build      # compile the provider
make test       # unit tests, no network needed
make install    # copy into ~/.terraform.d/plugins for local testing
make docs       # regenerate docs/ from the schema and examples/
```

After `make install`, a configuration requiring `socialtechnologylab/kuvasz`
version `0.1.0` resolves to your local build. Re-run `terraform init -upgrade`
(or delete `.terraform.lock.hcl`) after each rebuild, since the recorded
checksum changes.

### Acceptance tests

The acceptance tests run against a real Kuvasz instance. They create and destroy
resources, so point them at a disposable one.

```bash
export KUVASZ_ENDPOINT=https://uptime.example.com
export KUVASZ_API_KEY=...
make testacc
```

Everything they create is named with a `tfacc-` prefix and destroyed again at
the end of each test; they never touch objects they did not create. They cover
create, read, update-in-place, import and destroy for each resource, plus drift
detection, the silently-dropped-reference error, duplicate name and slug errors,
and recovery from an object deleted behind Terraform's back.

## License

[Mozilla Public License 2.0](LICENSE).

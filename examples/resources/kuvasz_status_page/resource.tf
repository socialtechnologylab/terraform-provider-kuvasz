resource "kuvasz_status_page" "public" {
  title  = "Example Status"
  slug   = "example"
  public = true

  custom_logo_url    = "https://example.com/logo.svg"
  custom_favicon_url = "https://example.com/favicon.png"

  # Monitors are referenced by name, in the order they should appear on the
  # page. Reference the resource attributes rather than writing the names as
  # literals: that makes Terraform create and rename the monitors before the
  # page that points at them, and it keeps the two in step.
  monitors = [
    "http:${kuvasz_http_monitor.website.name}",
    "http:${kuvasz_http_monitor.api.name}",
    "push:${kuvasz_push_monitor.nightly_backup.name}",
  ]
}

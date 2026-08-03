# A dead man's switch for a nightly backup job: Kuvasz raises an incident when
# no heartbeat arrives within 24 hours plus one hour of slack.
resource "kuvasz_push_monitor" "nightly_backup" {
  name               = "Nightly backup"
  heartbeat_interval = 86400
  grace_period       = 3600

  # At least 36 characters. Generate it once and keep it out of version
  # control -- anyone who has it can report the job as healthy.
  client_secret = var.backup_heartbeat_secret
}

variable "backup_heartbeat_secret" {
  type      = string
  sensitive = true
}

# Hand this to the job. It embeds the client secret, so treat it as a secret:
#
#   terraform output -raw backup_heartbeat_url
#
# The job then reports success with `curl -fsS "$URL"` and, optionally,
# failure with `curl -fsS "$URL/failure"`.
output "backup_heartbeat_url" {
  value     = kuvasz_push_monitor.nightly_backup.ping_url
  sensitive = true
}

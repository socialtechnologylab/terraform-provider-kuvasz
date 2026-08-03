# A plain availability check.
resource "kuvasz_http_monitor" "website" {
  name                  = "Website"
  url                   = "https://example.com"
  uptime_check_interval = 60

  ssl_check_enabled    = true
  ssl_expiry_threshold = 14
}

# A stricter API check: POST a body, require a keyword in the response, and
# only alert after two consecutive failures.
resource "kuvasz_http_monitor" "api" {
  name                  = "API"
  url                   = "https://api.example.com/health"
  uptime_check_interval = 30

  request_method  = "POST"
  request_body    = jsonencode({ probe = "terraform" })
  request_headers = { "Content-Type" = "application/json" }

  expected_status_codes          = [200]
  expected_keyword               = "\"status\":\"ok\""
  response_time_threshold_millis = 2000
  failure_count_threshold        = 2

  # Integrations are configured on the Kuvasz instance itself; reference them
  # here as "<type>:<name>".
  integrations = ["email:ops-oncall"]
}

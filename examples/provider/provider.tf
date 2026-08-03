terraform {
  required_providers {
    kuvasz = {
      source  = "socialtechnologylab/kuvasz"
      version = "~> 0.1"
    }
  }
}

# Both arguments fall back to environment variables, which is the recommended
# way to supply them:
#
#   export KUVASZ_ENDPOINT=https://uptime.example.com
#   export KUVASZ_API_KEY=...
provider "kuvasz" {
  endpoint = "https://uptime.example.com"
  api_key  = var.kuvasz_api_key
}

variable "kuvasz_api_key" {
  type      = string
  sensitive = true
}

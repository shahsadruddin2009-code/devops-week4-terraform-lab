terraform {
  required_providers {
    random = {
      source = "hashicorp/random"
    }
    local = {
      source = "hashicorp/local"
    }
  }

  backend "http" {
    address        = "http://localhost:9090/state/dev"
    lock_address   = "http://localhost:9090/state/dev"
    unlock_address = "http://localhost:9090/state/dev"
  }
}

module "server" {
  source = "../../modules/server"
  length = 4
}

output "server_name" {
  value = module.server.server_name
}

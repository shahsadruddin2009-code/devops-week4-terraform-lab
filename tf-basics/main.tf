terraform {
  required_providers {
    random = {
      source = "hashicorp/random"
    }
    local = {
      source = "hashicorp/local"
    }
  }
}

resource "random_pet" "server_name" {
  length = 3
}

resource "local_file" "hello" {
  filename = "${path.module}/hello.txt"
  content  = "Hello from server ${random_pet.server_name.id}\n"
}

output "server_name" {
  value = random_pet.server_name.id
}

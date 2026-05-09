job "cloud-manager" {
  datacenters = ["dc1"]
  type        = "service"

  priority    = 80

  constraint {
    attribute = "${attr.kernel.name}"
    value     = "linux"
  }

  group "api" {
    count = 1

    network {
      port "api" {
        to = 8080
      }
    }

    service {
      name = "cloud-manager-api"
      port = "8080"

      check {
        type     = "http"
        path     = "/health"
        interval = "10s"
        timeout  = "2s"
      }

      tags = [
        "traefik.enable=true",
        "traefik.http.routers.cloud-manager.rule=PathPrefix(`/api`)",
        "traefik.http.routers.cloud-manager.entrypoints=web",
      ]
    }

    task "server" {
      driver = "exec"

      config {
        command = "/usr/local/bin/cloud-manager"
      }

      artifact {
        source      = "https://artifacts.example.com/cloud-manager/cloud-manager-linux-arm64.tar.gz"
        destination = "local/cloud-manager.tar.gz"

        options {
          checksum = "sha256:FIXME"
        }
      }

      template {
        data        = <<EOF
# CloudManager Configuration
server:
  port: 8080
  mode: release

database:
  driver: mysql
  host: 223.83.120.14
  port: 13306
  username: root
  password: "{{ key "cloud-manager/db/password" }}"
  database: cloud_manager
  charset: utf8mb4
  max_idle_conns: 10
  max_open_conns: 100

redis:
  host: 223.83.120.14
  port: 16379
  password: "{{ key "cloud-manager/redis/password" }}"
  db: 0

nomad:
  addr: http://127.0.0.1:4646
  region: global
  namespace: default

consul:
  addr: 127.0.0.1:8500
  scheme: http

prometheus:
  addr: http://127.0.0.1:9090

libvirt:
  connection: qemu:///system
  virsh_path: /usr/bin/virsh

vm:
  default_bridge: virbr0
  default_network_type: bridge
  ip_range_start: 192.168.122.100
  ip_range_end: 192.168.122.200
  external_port_range: "10000-19999"
  冷静期_hours: 3

cron:
  vm_cleanup: "*/1 * * * *"
  alert_check: "*/1 * * * *"

jwt:
  secret: "{{ key "cloud-manager/jwt/secret" }}"
  expire_hours: 24

websocket:
  read_timeout: 1800
  write_timeout: 1800
  ping_period: 30
  pong_timeout: 60

notification:
  silence_minutes: 30
  enable_recovery: true
EOF
        destination = "local/config/settings.yml"
      }

      resources {
        cpu        = 500
        memory     = 512
        memory_max = 1024
      }

      logs {
        max_files     = 5
        max_file_size = 10
      }
    }
  }
}

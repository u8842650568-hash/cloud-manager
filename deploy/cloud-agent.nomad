job "cloud-agent" {
  datacenters = ["dc1"]
  type        = "system"

  constraint {
    attribute = "${attr.kernel.name}"
    value     = "linux"
  }

  group "agent" {
    network {
      port "agent" {
        static = 9190
      }
    }

    service {
      name = "cloud-agent"
      port = "9190"

      check {
        type     = "http"
        path     = "/health"
        interval = "10s"
        timeout  = "3s"
        protocol = "https"
        tls_skip_verify = true
      }
    }

    task "agent" {
      driver = "raw_exec"

      config {
        command = "/opt/cloud-agent/cloud-agent"
      }

      template {
        data        = <<EOF
node_name: "{{ env "attr.unique.consul.name" }}"
port: 9190
libvirt_uri: "qemu:///system"

tls:
  ca_cert: "/opt/certs/ca.crt"
  cert_file: "/opt/certs/agent.crt"
  key_file: "/opt/certs/agent.key"

backend:
  url: "http://10.200.88.203:57001"
  sync_token: "cm-agent-sync-2026-secret"

sync:
  interval: 5

election:
  enabled: true
  consul_addr: "127.0.0.1:8500"
  lock_key: "cloud-agent/leader"
EOF
        destination = "local/config.yml"
      }

      env {
        CONFIG_PATH = "${NOMAD_TASK_DIR}/config.yml"
      }

      resources {
        cpu    = 200
        memory = 128
      }

      logs {
        max_files     = 5
        max_file_size = 5
      }
    }
  }
}

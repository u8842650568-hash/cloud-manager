# Cloud Agent - Nomad Job
# Deploys cloud-agent on every Nomad node using raw_exec driver
# The agent binary is pre-staged at /opt/cloud-agent/cloud-agent on each node
#
# Usage:
#   nomad job run cloud-agent.nomad          # deploy/update
#   nomad job stop cloud-agent               # stop
#   nomad job status cloud-agent             # check status
#   nomad job history cloud-agent            # view versions
#   nomad job revert cloud-agent <version>   # rollback
#
# Agent update workflow:
#   1. docker build -t cloud-agent:latest .
#   2. Extract binary: docker cp $(docker create cloud-agent:latest):/app/cloud-agent /tmp/cloud-agent
#   3. Distribute: for node in 203 204 205; do scp /tmp/cloud-agent root@node:/opt/cloud-agent/cloud-agent; done
#   4. Rolling restart: nomad job run cloud-agent.nomad
#      (Nomad restarts allocs one by one with stagger)

variable "backend_url" {
  type    = string
  default = "http://10.200.88.203:57001"
}

variable "sync_token" {
  type    = string
  default = "cm-agent-sync-2026-secret"
}

variable "consul_addr" {
  type    = string
  default = "127.0.0.1:8500"
}

job "cloud-agent" {
  type = "system"

  constraint {
    attribute = "${attr.kernel.name}"
    value     = "linux"
  }

  update {
    stagger      = "30s"
    max_parallel = 1
  }

  group "agent" {
    task "agent" {
      driver = "raw_exec"

      config {
        command = "/opt/cloud-agent/cloud-agent"
      }

      # Render per-node config.yml
      # NOMAD_ALLOC_NAME looks like "cloud-agent-agent-xxx_uuid"
      # We use attr.unique.hostname from HCL interpolation (e.g., "nomad-204")
      template {
        destination = "local/config.yml"
        change_mode = "restart"
        data        = <<-EOC
node_name: "{{ env "AGENT_NODE_NAME" }}"
port: 9190
libvirt_uri: "qemu:///system"

tls:
  ca_cert: "/opt/certs/ca.crt"
  cert_file: "/opt/certs/agent.crt"
  key_file: "/opt/certs/agent.key"

backend:
  url: "${var.backend_url}"
  sync_token: "${var.sync_token}"

sync:
  interval: 5

election:
  enabled: true
  consul_addr: "${var.consul_addr}"
  lock_key: "cloud-agent/leader"
EOC
      }

      env {
        CONFIG_PATH     = "${NOMAD_TASK_DIR}/config.yml"
        AGENT_NODE_NAME = "${node.unique.name}"
      }

      resources {
        cpu    = 200
        memory = 256
      }
    }
  }
}

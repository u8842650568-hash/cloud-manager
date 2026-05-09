# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

CloudManager is a unified cloud VM management platform for the BDC cluster. It manages VMs via libvirt on a 3-node Nomad cluster (x86_64 openEuler 24.03).

**Status**: Production — actively deployed on a 3-node cluster (see config for node IPs).

## Architecture

- **Backend** (`backend/`): Go + Gin + GORM, JWT auth, REST API on :57001
- **Frontend** (`frontend/`): Vue 3 + Element Plus, served by Nginx on :57000
- **Agent** (`agent/`): Go, runs on each host node via Nomad raw_exec, mTLS on :9190
- **Agent** handles all libvirt/virsh/rbd operations on host nodes

## Key Files

| File | Purpose |
|------|---------|
| `backend/app/cloud/apis/vm.go` | VM API handlers |
| `backend/app/cloud/service/vm.go` | VM business logic (~2000 lines) |
| `backend/app/cloud/service/vm_nomad.go` | Nomad job building for VMs |
| `backend/app/cloud/service/vm_image.go` | Make-image from VM (backend orchestrates, agent executes) |
| `backend/app/cloud/service/agent_client.go` | mTLS client to agent |
| `backend/app/cloud/service/network.go` | Network/DHCP management |
| `backend/app/cloud/service/port.go` | Port forwarding (iptables DNAT) |
| `backend/app/cloud/apis/agent_sync.go` | Agent sync endpoint |
| `agent/handlers.go` | All agent HTTP handlers |
| `agent/image.go` | Image flatten/export/import/clean operations |
| `agent/libvirt.go` | virsh command wrapper |
| `agent/sync.go` | VM state sync to backend |

## Build & Deploy

```bash
# Backend
docker compose -f docker-compose.prod.yml build backend --no-cache
docker compose -f docker-compose.prod.yml up -d backend

# Frontend
docker compose -f docker-compose.prod.yml build frontend --no-cache
docker compose -f docker-compose.prod.yml up -d frontend

# Agent (build + distribute to 3 nodes)
cd agent && docker run --rm -v $(pwd):/src -w /src -e GOPROXY=https://goproxy.cn,direct golang:1.23 go build -o cloud-agent .
for node in 10.0.0.1 10.0.0.2 10.0.0.3; do
  sshpass -p '<your-ssh-password>' scp -o StrictHostKeyChecking=no cloud-agent root@$node:/tmp/cloud-agent-new
  sshpass -p '<your-ssh-password>' ssh -o StrictHostKeyChecking=no root@$node 'pkill cloud-agent 2>/dev/null; sleep 1; cp /tmp/cloud-agent-new /opt/cloud-agent/cloud-agent; chmod +x /opt/cloud-agent/cloud-agent; rm /tmp/cloud-agent-new'
done
```

## Key Gotchas

- Agent binary must be killed before replacing ("text file busy"), use `/tmp` staging
- Port forwarding uses iptables PREROUTING — test from another node, not localhost
- TLS cert SANs must include all agent node IPs
- Backend config loads `settings.yml` by default (not `.local.yml`)
- VM XML template must include `<acpi/>` and `<apic/>` for soft shutdown
- VNC WebSocket proxy: do NOT use `SetReadDeadline` (causes state corruption)
- `virsh net-update` for DHCP host bindings (add/delete, --live --config)

## Service Access

| Service | Address |
|---------|---------|
| Frontend | http://10.0.0.1:57000 |
| Backend API | http://10.0.0.1:57001 |
| Nomad | https://10.0.0.1:4646 |
| Consul | http://10.0.0.1:8500 |

## Database

MySQL in Docker container. Credentials in `backend/config/settings.yml`.
VM lifecycle: created → running ↔ stopped → pending_delete (3h cooldown) → deleted

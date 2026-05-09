#!/bin/bash
# Generate mTLS certificates for CloudManager Agent communication
# Usage: ./scripts/gen-certs.sh [output_dir]

set -e

CERTS_DIR="${1:-./certs}"
mkdir -p "$CERTS_DIR"

echo "Generating mTLS certificates in $CERTS_DIR ..."

# --- CA ---
if [ ! -f "$CERTS_DIR/ca.key" ]; then
    openssl genrsa -out "$CERTS_DIR/ca.key" 4096
    openssl req -new -x509 -days 3650 -key "$CERTS_DIR/ca.key" \
        -out "$CERTS_DIR/ca.crt" \
        -subj "/CN=CloudManager-CA/O=BDC"
    echo "  CA certificate generated"
else
    echo "  CA certificate already exists, skipping"
fi

# --- Backend client certificate ---
if [ ! -f "$CERTS_DIR/backend.key" ]; then
    openssl genrsa -out "$CERTS_DIR/backend.key" 2048
    openssl req -new -key "$CERTS_DIR/backend.key" \
        -out "$CERTS_DIR/backend.csr" \
        -subj "/CN=cloud-manager-backend/O=BDC"

    cat > "$CERTS_DIR/backend-ext.cnf" <<EOF
extendedKeyUsage = clientAuth
basicConstraints = CA:FALSE
keyUsage = digitalSignature, keyEncipherment
EOF

    openssl x509 -req -days 3650 \
        -in "$CERTS_DIR/backend.csr" \
        -CA "$CERTS_DIR/ca.crt" -CAkey "$CERTS_DIR/ca.key" \
        -CAcreateserial \
        -extfile "$CERTS_DIR/backend-ext.cnf" \
        -out "$CERTS_DIR/backend.crt"
    rm -f "$CERTS_DIR/backend.csr" "$CERTS_DIR/backend-ext.cnf"
    echo "  Backend client certificate generated"
else
    echo "  Backend client certificate already exists, skipping"
fi

# --- Agent server+client certificate ---
if [ ! -f "$CERTS_DIR/agent.key" ]; then
    openssl genrsa -out "$CERTS_DIR/agent.key" 2048
    openssl req -new -key "$CERTS_DIR/agent.key" \
        -out "$CERTS_DIR/agent.csr" \
        -subj "/CN=cloud-agent/O=BDC"

    cat > "$CERTS_DIR/agent-ext.cnf" <<EOF
extendedKeyUsage = serverAuth, clientAuth
basicConstraints = CA:FALSE
keyUsage = digitalSignature, keyEncipherment
subjectAltName = @alt_names

[alt_names]
DNS.1 = cloud-agent
DNS.2 = localhost
DNS.3 = nomad-server-node1
DNS.4 = nomad-server-node2
DNS.5 = nomad-server-node3
IP.1 = 127.0.0.1
IP.2 = <node1-ip>
IP.3 = <node2-ip>
IP.4 = <node3-ip>
IP.5 = 172.17.0.1
EOF

    openssl x509 -req -days 3650 \
        -in "$CERTS_DIR/agent.csr" \
        -CA "$CERTS_DIR/ca.crt" -CAkey "$CERTS_DIR/ca.key" \
        -CAcreateserial \
        -extfile "$CERTS_DIR/agent-ext.cnf" \
        -out "$CERTS_DIR/agent.crt"
    rm -f "$CERTS_DIR/agent.csr" "$CERTS_DIR/agent-ext.cnf"
    echo "  Agent certificate generated (serverAuth + clientAuth)"
else
    echo "  Agent certificate already exists, skipping"
fi

# Summary
echo ""
echo "Certificate files:"
echo "  CA:       $CERTS_DIR/ca.crt"
echo "  Backend:  $CERTS_DIR/backend.crt + backend.key"
echo "  Agent:    $CERTS_DIR/agent.crt + agent.key"
echo ""
echo "Deploy:"
echo "  Agent nodes:    $CERTS_DIR/ca.crt + agent.crt + agent.key"
echo "  Backend service: $CERTS_DIR/ca.crt + backend.crt + backend.key"

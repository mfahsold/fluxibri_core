#!/bin/bash
# Simplified SSH CA setup for passwordless cluster authentication
# Assumes passwordless sudo is already configured on all nodes

set -euo pipefail

echo "==> Passwordless SSH CA Configuration"
echo ""

CA_HOST="raspillm8850"
CA_HOST_IP="192.168.1.12"

# Get SSH CA public keys
SSH_HOST_CA_KEY=$(ssh $CA_HOST 'cat ~/.step/certs/ssh_host_ca_key.pub')
SSH_USER_CA_KEY=$(ssh $CA_HOST 'cat ~/.step/certs/ssh_user_ca_key.pub')

echo "CA Keys retrieved from $CA_HOST"
echo ""

# Cluster nodes
NODES=(
  "192.168.1.12:raspillm8850:codeai"
  "192.168.1.15:codeaijetson-desktop:codeaijetson"
  "192.168.1.16:codeai-fluxibriserver:codeai"
  "192.168.1.17:pi-worker-1:codeai"
  "192.168.1.37:codeai-worker-amd64:codeai"
  "192.168.1.157:codeai-esprimo-q958:codeai"
  "192.168.1.237:codeai-thinkpad-t14s-gen-6:codeai"
)

echo "==> Configuring SSH CA on all nodes..."
echo ""

for node in "${NODES[@]}"; do
  IFS=':' read -r ip hostname username <<< "$node"
  echo "--- $hostname ($ip) ---"
  
  # Skip if unreachable
  if ! ping -c 1 -W 2 $ip &>/dev/null; then
    echo "⚠️  Host unreachable, skipping"
    continue
  fi
  
  # Create directory and copy CA keys
  ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
    ${username}@${ip} \
    "mkdir -p ~/.step/certs && \
     echo '${SSH_HOST_CA_KEY}' > ~/.step/certs/ssh_host_ca_key.pub && \
     echo '${SSH_USER_CA_KEY}' > ~/.step/certs/ssh_user_ca_key.pub && \
     sudo mkdir -p /etc/ssh/ca && \
     echo '${SSH_USER_CA_KEY}' | sudo tee /etc/ssh/ca/user_ca.pub >/dev/null" 2>/dev/null
  
  # Configure sshd_config
  ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
    ${username}@${ip} \
    "sudo bash -c 'grep -q \"^TrustedUserCAKeys\" /etc/ssh/sshd_config || echo \"TrustedUserCAKeys /etc/ssh/ca/user_ca.pub\" >> /etc/ssh/sshd_config'" 2>/dev/null
  
  # Verify and reload sshd
  ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null \
    ${username}@${ip} \
    "sudo sshd -t && sudo systemctl reload ssh" 2>/dev/null
  
  echo "✓ Configured"
done

echo ""
echo "==> Setup complete!"
echo ""
echo "Next: Generate user certificates:"
echo "  ssh $CA_HOST"
echo "  cd ~/.step && step ssh certificate codeai ~/.ssh/id_rsa ~/.ssh/id_rsa-cert.pub --not-after 8h --provisioner codeai"
echo ""
echo "Then test passwordless SSH:"
echo "  ssh -o CertificateFile=~/.ssh/id_rsa-cert.pub -o IdentityFile=~/.ssh/id_rsa codeai@<hostname>"

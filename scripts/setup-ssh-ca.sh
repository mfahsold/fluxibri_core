#!/bin/bash
# Setup SSH CA infrastructure across all cluster nodes
# This configures certificate-based SSH authentication using step-ca

set -euo pipefail

CA_HOST="raspillm8850"
CA_HOST_IP="192.168.1.12"

# Get SSH CA public keys from control plane
echo "==> Retrieving CA public keys from $CA_HOST..."
SSH_HOST_CA_KEY=$(ssh $CA_HOST 'cat /home/codeai/.step/certs/ssh_host_ca_key.pub')
SSH_USER_CA_KEY=$(ssh $CA_HOST 'cat /home/codeai/.step/certs/ssh_user_ca_key.pub')

echo "SSH Host CA Key: ${SSH_HOST_CA_KEY:0:50}..."
echo "SSH User CA Key: ${SSH_USER_CA_KEY:0:50}..."

# Cluster nodes
NODES=(
  "192.168.1.157:codeai-esprimo-q958"
  "192.168.1.16:codeai-fluxibriserver"
  "192.168.1.37:codeai-worker-amd64"
  "192.168.1.15:codeaijetson-desktop"
  "192.168.1.17:pi-worker-1"
  "192.168.1.12:raspillm8850"
)

echo ""
echo "==> Distributing SSH CA public keys to all nodes..."

for node in "${NODES[@]}"; do
  IFS=':' read -r ip hostname <<< "$node"
  echo ""
  echo "--- Configuring $hostname ($ip) ---"
  
  # Test connectivity first
  if ! ssh -o ConnectTimeout=5 $ip 'echo "Connected"' &>/dev/null; then
    echo "⚠️  Cannot connect to $ip, skipping..."
    continue
  fi
  
  # Create step directory on node
  ssh $ip 'mkdir -p ~/.step/certs'
  
  # Copy CA public keys to user directory
  echo "$SSH_HOST_CA_KEY" | ssh $ip 'cat > ~/.step/certs/ssh_host_ca_key.pub'
  echo "$SSH_USER_CA_KEY" | ssh $ip 'cat > ~/.step/certs/ssh_user_ca_key.pub'
  echo "  ✓ CA keys copied to ~/.step/certs/"
  
  # Check if passwordless sudo is available
  if ssh $ip 'sudo -n true' 2>/dev/null; then
    # Configure sshd to trust CA for user authentication
    ssh $ip "sudo mkdir -p /etc/ssh/ca && echo '$SSH_USER_CA_KEY' | sudo tee /etc/ssh/ca/user_ca.pub > /dev/null"
    echo "  ✓ User CA key installed in /etc/ssh/ca/"
    
    # Add TrustedUserCAKeys to sshd_config if not present
    if ! ssh $ip 'sudo grep -q "^TrustedUserCAKeys" /etc/ssh/sshd_config'; then
      ssh $ip 'echo "TrustedUserCAKeys /etc/ssh/ca/user_ca.pub" | sudo tee -a /etc/ssh/sshd_config > /dev/null'
      echo "  ✓ TrustedUserCAKeys configured in sshd_config"
    else
      echo "  ℹ TrustedUserCAKeys already configured"
    fi
    
    # Generate and install host certificate
    echo "  → Requesting host certificate from CA..."
    
    # Get existing host public key
    HOST_PUBKEY=$(ssh $ip 'sudo cat /etc/ssh/ssh_host_ecdsa_key.pub')
    
    # Save to temp file and sign on CA
    echo "$HOST_PUBKEY" | ssh $CA_HOST "cat > /tmp/${hostname}_host_key.pub && \
      step ssh certificate --host --sign \
        --provisioner codeai \
        --principal $hostname \
        --principal $ip \
        --not-after 720h \
        /tmp/${hostname}_host_key.pub /tmp/${hostname}_host_key-cert.pub && \
      cat /tmp/${hostname}_host_key-cert.pub"  > /tmp/local_${hostname}_cert.pub
    
    # Install certificate on node
    cat /tmp/local_${hostname}_cert.pub | ssh $ip "sudo tee /etc/ssh/ssh_host_ecdsa_key-cert.pub > /dev/null"
    echo "  ✓ Host certificate installed"
    
    # Configure sshd to use host certificate
    if ! ssh $ip 'sudo grep -q "^HostCertificate.*ecdsa_key-cert.pub" /etc/ssh/sshd_config'; then
      ssh $ip 'echo "HostCertificate /etc/ssh/ssh_host_ecdsa_key-cert.pub" | sudo tee -a /etc/ssh/sshd_config > /dev/null'
      echo "  ✓ HostCertificate configured in sshd_config"
    else
      echo "  ℹ HostCertificate already configured"
    fi
    
    # Test sshd config and reload
    if ssh $ip 'sudo sshd -t 2>&1'; then
      ssh $ip 'sudo systemctl reload sshd'
      echo "  ✓ sshd reloaded successfully"
    else
      echo "  ⚠️  sshd config test failed, not reloading"
    fi
    
    echo "✓ $hostname fully configured"
  else
    echo "  ⚠️  Passwordless sudo not available, manual configuration required"
    echo "     CA keys saved to ~/.step/certs/ for reference"
  fi
done

echo ""
echo "==> Setup complete!"
echo ""
echo "Next steps:"
echo "1. Generate a user certificate:"
echo "   ssh $CA_HOST 'step ssh certificate codeai ~/.ssh/id_rsa ~/.ssh/id_rsa-cert.pub --not-after 8h --provisioner codeai'"
echo ""
echo "2. Configure SSH client to use certificates (~/.ssh/config):"
echo "   Host *.fluxibri.lan 192.168.1.*"
echo "       CertificateFile ~/.ssh/id_rsa-cert.pub"
echo "       IdentityFile ~/.ssh/id_rsa"
echo ""
echo "3. Test certificate authentication:"
echo "   ssh <hostname>"

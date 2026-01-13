#!/bin/bash
# Automated K3s Audit Logging Configuration
# Modifies K3s service file to enable audit logging

set -euo pipefail

CONTROL_PLANE="192.168.1.12"
USER="codeai"
SERVICE_FILE="/etc/systemd/system/k3s.service"
BACKUP_FILE="/etc/systemd/system/k3s.service.backup-$(date +%Y%m%d-%H%M%S)"

echo "=== Automated K3s Audit Logging Configuration ==="
echo "Control Plane: $CONTROL_PLANE"
echo ""

# Step 1: Backup existing service file
echo ">>> Step 1: Creating backup of K3s service file..."
ssh ${USER}@${CONTROL_PLANE} "sudo cp ${SERVICE_FILE} ${BACKUP_FILE} && echo '✅ Backup created: ${BACKUP_FILE}'"

# Step 2: Check if audit flags already exist
echo ">>> Step 2: Checking if audit logging already configured..."
if ssh ${USER}@${CONTROL_PLANE} "sudo grep -q 'audit-policy-file' ${SERVICE_FILE}"; then
    echo "⚠️  Audit logging already configured!"
    echo "   Service file already contains audit flags."
    read -p "   Overwrite? (y/N): " -n 1 -r
    echo
    if [[ ! $REPLY =~ ^[Yy]$ ]]; then
        echo "❌ Aborted by user"
        exit 1
    fi
fi

# Step 3: Add audit flags to service file
echo ">>> Step 3: Adding audit flags to K3s service file..."

# Use SSH with heredoc to modify file remotely
ssh ${USER}@${CONTROL_PLANE} << 'ENDSSH'
set -e

# Create temporary script to modify service file
cat > /tmp/add-audit-flags.sh << 'EOF'
#!/bin/bash
SERVICE_FILE="/etc/systemd/system/k3s.service"
TEMP_FILE="/tmp/k3s.service.tmp"

# Read service file and add audit flags after --write-kubeconfig-mode
awk '
/--write-kubeconfig-mode/ {
    print
    # Check if next lines already have audit flags
    getline
    if ($0 !~ /audit-policy-file/) {
        print "    '\''--kube-apiserver-arg'\'' '\''audit-policy-file=/etc/rancher/k3s/kubernetes-audit-policy.yaml'\'' \\"
        print "    '\''--kube-apiserver-arg'\'' '\''audit-log-path=/var/log/kubernetes/audit.log'\'' \\"
        print "    '\''--kube-apiserver-arg'\'' '\''audit-log-maxage=15'\'' \\"
        print "    '\''--kube-apiserver-arg'\'' '\''audit-log-maxbackup=10'\'' \\"
        print "    '\''--kube-apiserver-arg'\'' '\''audit-log-maxsize=100'\'' \\"
    }
    print
    next
}
{ print }
' "$SERVICE_FILE" > "$TEMP_FILE"

# Validate temp file is not empty
if [ ! -s "$TEMP_FILE" ]; then
    echo "Error: Temp file is empty!"
    exit 1
fi

# Move temp file to service file
sudo mv "$TEMP_FILE" "$SERVICE_FILE"
sudo chmod 644 "$SERVICE_FILE"

echo "✅ Service file updated"
EOF

chmod +x /tmp/add-audit-flags.sh
sudo /tmp/add-audit-flags.sh
rm /tmp/add-audit-flags.sh
ENDSSH

echo "✅ Audit flags added"

# Step 4: Reload systemd and restart K3s
echo ">>> Step 4: Reloading systemd and restarting K3s..."
ssh ${USER}@${CONTROL_PLANE} << 'ENDSSH'
set -e
sudo systemctl daemon-reload
echo "   systemd reloaded"
sudo systemctl restart k3s
echo "   K3s restarting..."
ENDSSH

echo "⏳ Waiting for K3s to be ready (30-60 seconds)..."
sleep 10

# Step 5: Wait for K3s to be ready
MAX_WAIT=60
ELAPSED=0
while [ $ELAPSED -lt $MAX_WAIT ]; do
    if ssh ${USER}@${CONTROL_PLANE} "sudo systemctl is-active k3s" | grep -q "active"; then
        echo "✅ K3s is active"
        break
    fi
    sleep 5
    ELAPSED=$((ELAPSED + 5))
    echo "   Waiting... ${ELAPSED}s"
done

if [ $ELAPSED -ge $MAX_WAIT ]; then
    echo "❌ K3s did not become active within ${MAX_WAIT}s"
    echo "   Check status: ssh ${USER}@${CONTROL_PLANE} 'sudo systemctl status k3s'"
    exit 1
fi

# Step 6: Verify audit log is being written
echo ">>> Step 5: Verifying audit logs..."
sleep 5  # Give it a moment to start writing logs

if ssh ${USER}@${CONTROL_PLANE} "sudo test -f /var/log/kubernetes/audit.log"; then
    echo "✅ Audit log file exists"
    
    # Check if file has content
    LOG_LINES=$(ssh ${USER}@${CONTROL_PLANE} "sudo wc -l < /var/log/kubernetes/audit.log")
    if [ "$LOG_LINES" -gt 0 ]; then
        echo "✅ Audit log has ${LOG_LINES} lines"
        
        # Show sample
        echo ""
        echo "=== Sample Audit Log Entries (last 3 lines) ==="
        ssh ${USER}@${CONTROL_PLANE} "sudo tail -3 /var/log/kubernetes/audit.log" | head -c 500
        echo ""
        echo "..."
    else
        echo "⚠️  Audit log exists but is empty (may take a few seconds to populate)"
    fi
else
    echo "❌ Audit log file not found at /var/log/kubernetes/audit.log"
    exit 1
fi

echo ""
echo "=== ✅ K3s Audit Logging Configuration Complete ==="
echo ""
echo "Next Steps:"
echo "1. Deploy Promtail: kubectl apply -f deploy/k3s/core/audit/promtail-daemonset.yaml"
echo "2. Run validation: bash scripts/ops/validate-audit-logging.sh"
echo ""
echo "Backup location: ${BACKUP_FILE}"
echo "To rollback: ssh ${USER}@${CONTROL_PLANE} 'sudo cp ${BACKUP_FILE} ${SERVICE_FILE} && sudo systemctl daemon-reload && sudo systemctl restart k3s'"

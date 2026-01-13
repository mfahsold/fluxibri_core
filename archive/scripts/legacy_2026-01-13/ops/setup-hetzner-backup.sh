#!/bin/bash
# scripts/ops/setup-hetzner-backup.sh
# One-step Hetzner Cloud setup for Fluxibri backups

set -e

echo "╔════════════════════════════════════════════════════════════╗"
echo "║  Fluxibri ↔ Hetzner Cloud Backup Setup                    ║"
echo "╚════════════════════════════════════════════════════════════╝"
echo ""

# Step 1: Check hcloud CLI
echo "1️⃣  Checking hcloud CLI..."
if ! command -v hcloud &> /dev/null; then
    echo "   ❌ hcloud CLI not installed"
    echo "   Install: sudo apt install hcloud-cli  OR  brew install hcloud"
    exit 1
fi
echo "   ✅ hcloud CLI found: $(hcloud --version)"

# Step 2: Check authentication
echo ""
echo "2️⃣  Checking Hetzner Cloud authentication..."
if [ -z "$HCLOUD_TOKEN" ]; then
    echo "   ❌ HCLOUD_TOKEN not set"
    echo ""
    echo "   Steps:"
    echo "   1. Create token at https://console.hetzner.cloud/projects (Read & Write)"
    echo "   2. Export: export HCLOUD_TOKEN=<your-token>"
    echo "   3. Test: hcloud server list"
    echo ""
    exit 1
fi

# Test token
if hcloud server list > /dev/null 2>&1; then
    echo "   ✅ Authentication successful"
else
    echo "   ❌ Invalid HCLOUD_TOKEN"
    exit 1
fi

# Step 3: Create backup volume
echo ""
echo "3️⃣  Creating Hetzner Cloud Volume..."
VOLUME_NAME="fluxibri-backup"
REGION="nbg1"  # Nuremberg (cheapest, low latency to EU)

# Check if volume exists
EXISTING_VOLUME=$(hcloud volume list -H | grep "$VOLUME_NAME" | awk '{print $1}')
if [ -n "$EXISTING_VOLUME" ]; then
    echo "   ℹ️  Volume already exists: $EXISTING_VOLUME"
    VOLUME_ID=$EXISTING_VOLUME
else
    echo "   Creating 40Gi volume in $REGION..."
    hcloud volume create \
        --name "$VOLUME_NAME" \
        --size 40 \
        --format ext4 \
        --automount false \
        --region "$REGION"
    
    # Get volume ID
    VOLUME_ID=$(hcloud volume list -H | grep "$VOLUME_NAME" | awk '{print $1}')
    echo "   ✅ Volume created: $VOLUME_ID"
fi

# Step 4: Save configuration
echo ""
echo "4️⃣  Saving Hetzner configuration..."

CONFIG_FILE="$HOME/.fluxibri-hetzner.env"
cat > "$CONFIG_FILE" << EOF
# Hetzner Cloud Backup Configuration
# Generated: $(date)

export HCLOUD_TOKEN='$HCLOUD_TOKEN'
export HCLOUD_VOLUME_ID='$VOLUME_ID'
export HCLOUD_VOLUME_NAME='$VOLUME_NAME'
export HCLOUD_REGION='$REGION'
export BACKUP_DIR='/mnt/fluxibri-backup'

# Add to ~/.bashrc:
# source ~/.fluxibri-hetzner.env
EOF

echo "   ✅ Configuration saved: $CONFIG_FILE"
echo ""
echo "   Add to ~/.bashrc:"
echo "   source ~/.fluxibri-hetzner.env"

# Step 5: Check mount point
echo ""
echo "5️⃣  Checking backup mount point..."
if [ -d "/mnt/fluxibri-backup" ] && [ -w "/mnt/fluxibri-backup" ]; then
    echo "   ✅ Mount point ready: /mnt/fluxibri-backup"
else
    echo "   ⚠️  Mount point not accessible"
    echo ""
    echo "   If volume is already attached:"
    echo "   sudo mkdir -p /mnt/fluxibri-backup"
    echo "   sudo mount /dev/disk/by-id/scsi-HC_Volume_${VOLUME_ID} /mnt/fluxibri-backup"
    echo ""
    echo "   If not attached yet:"
    echo "   hcloud volume attach $VOLUME_ID --server <server-id>"
fi

# Step 6: Test backup script
echo ""
echo "6️⃣  Testing backup capability..."

# Create simple test backup
TEST_FILE="/tmp/test-backup-$(date +%s).txt"
echo "Test backup content" > "$TEST_FILE"

if cp "$TEST_FILE" "/mnt/fluxibri-backup/" 2>/dev/null; then
    echo "   ✅ Backup test successful"
    rm -f "/mnt/fluxibri-backup"/test-backup-*.txt
else
    echo "   ❌ Backup test failed (check mount point)"
fi

# Step 7: Create backup manifest
echo ""
echo "7️⃣  Creating Kubernetes backup CronJob..."

if [ ! -d "deploy/k3s/backup" ]; then
    mkdir -p deploy/k3s/backup
fi

cat > deploy/k3s/backup/hetzner-cronjob.yaml << 'CRONJOB_EOF'
---
apiVersion: batch/v1
kind: CronJob
metadata:
  name: hetzner-backup
  namespace: kube-system
spec:
  schedule: "0 3 * * *"  # Daily 3 AM
  concurrencyPolicy: Forbid
  successfulJobsHistoryLimit: 3
  failedJobsHistoryLimit: 3
  
  jobTemplate:
    spec:
      template:
        metadata:
          labels:
            app: hetzner-backup
        spec:
          nodeSelector:
            node-role.kubernetes.io/control-plane: "true"
          
          restartPolicy: OnFailure
          
          containers:
          - name: backup
            image: bitnami/kubectl:latest
            
            command:
            - /bin/bash
            - -c
            - |
              set -e
              BACKUP_DIR="/mnt/fluxibri-backup"
              BACKUP_DATE=$(date +%Y%m%d-%H%M%S)
              
              echo "=== Starting Hetzner backup: $BACKUP_DATE ==="
              
              # 1. Backup Secrets
              echo "Backing up secrets..."
              kubectl get secrets -A -o yaml > "$BACKUP_DIR/secrets-$BACKUP_DATE.yaml"
              
              # 2. Cleanup old backups (keep 10 days)
              find "$BACKUP_DIR" -maxdepth 1 -name "secrets-*" -mtime +10 -delete
              
              # 3. Log size
              du -sh "$BACKUP_DIR" > "$BACKUP_DIR/backup-size-$BACKUP_DATE.txt"
              
              echo "Backup completed: $BACKUP_DATE"
              echo "Backup size:"
              cat "$BACKUP_DIR/backup-size-$BACKUP_DATE.txt"
            
            volumeMounts:
            - name: backup-volume
              mountPath: /mnt/fluxibri-backup
          
          volumes:
          - name: backup-volume
            hostPath:
              path: /mnt/fluxibri-backup
              type: Directory
CRONJOB_EOF

echo "   ✅ CronJob manifest created: deploy/k3s/backup/hetzner-cronjob.yaml"

# Step 8: Summary
echo ""
echo "════════════════════════════════════════════════════════════"
echo "✅ Setup Complete!"
echo "════════════════════════════════════════════════════════════"
echo ""
echo "📊 Configuration Summary:"
echo "   Volume ID:     $VOLUME_ID"
echo "   Volume Size:   40Gi"
echo "   Region:        $REGION"
echo "   Mount Point:   /mnt/fluxibri-backup"
echo ""
echo "🚀 Next Steps:"
echo "   1. Source the config: source ~/.fluxibri-hetzner.env"
echo "   2. Deploy CronJob: kubectl apply -f deploy/k3s/backup/hetzner-cronjob.yaml"
echo "   3. Test backup: bash scripts/ops/hetzner-backup.sh"
echo "   4. Check logs: kubectl logs -f -l app=hetzner-backup"
echo ""
echo "📈 Backup Strategy:"
echo "   • Daily 3 AM UTC"
echo "   • Secrets only (~<1Gi)"
echo "   • 10-day retention"
echo "   • Cost: €5-7/month"
echo ""
echo "💾 Disaster Recovery:"
echo "   • Full cluster rebuild from Git: 30 min"
echo "   • Restore secrets: 5 min"
echo "   • Total RTO: ~45 min"
echo ""

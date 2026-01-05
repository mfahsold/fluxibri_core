#!/bin/bash
set -e

# K3s Backup Verification & Management Script
# Validates backup integrity and provides restore capabilities

BACKUP_DIR="/var/lib/rancher/k3s/server/db/snapshots"
RESTORE_DIR="/var/lib/rancher/k3s/server/db"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo "========================================"
echo "K3s Backup Management Tool"
echo "========================================"
echo ""

# Function: List all backups
list_backups() {
    echo "📦 Available Backups:"
    echo ""
    
    if [ ! -d "$BACKUP_DIR" ]; then
        echo -e "${RED}❌ Backup directory does not exist: $BACKUP_DIR${NC}"
        exit 1
    fi
    
    local backups=$(ls -1t "$BACKUP_DIR"/*.zip 2>/dev/null)
    
    if [ -z "$backups" ]; then
        echo -e "${RED}❌ No backups found in $BACKUP_DIR${NC}"
        exit 1
    fi
    
    echo "Backup File                          Size      Age"
    echo "----------------------------------------------------------------"
    
    for backup in $backups; do
        local filename=$(basename "$backup")
        local size=$(du -h "$backup" | cut -f1)
        local age=$(stat -c '%y' "$backup" | cut -d' ' -f1)
        printf "%-40s %-8s %s\n" "$filename" "$size" "$age"
    done
    
    echo ""
}

# Function: Verify backup integrity
verify_backup() {
    local backup_file="$1"
    
    if [ -z "$backup_file" ]; then
        echo -e "${RED}❌ No backup file specified${NC}"
        echo "Usage: $0 verify <backup-file>"
        exit 1
    fi
    
    if [ ! -f "$BACKUP_DIR/$backup_file" ]; then
        echo -e "${RED}❌ Backup file not found: $BACKUP_DIR/$backup_file${NC}"
        exit 1
    fi
    
    echo "🔍 Verifying backup: $backup_file"
    echo ""
    
    # Check if file is a valid zip
    if unzip -t "$BACKUP_DIR/$backup_file" > /dev/null 2>&1; then
        echo -e "${GREEN}✅ Backup file is valid (ZIP integrity check passed)${NC}"
    else
        echo -e "${RED}❌ Backup file is corrupted (ZIP integrity check failed)${NC}"
        exit 1
    fi
    
    # Check metadata file
    local metadata_file="${backup_file%.zip}.json"
    if [ -f "$BACKUP_DIR/$metadata_file" ]; then
        echo -e "${GREEN}✅ Metadata file found: $metadata_file${NC}"
        
        echo ""
        echo "📊 Backup Metadata:"
        cat "$BACKUP_DIR/$metadata_file" | jq '.'
    else
        echo -e "${YELLOW}⚠️  Metadata file not found (non-critical)${NC}"
    fi
    
    echo ""
    echo -e "${GREEN}✅ Backup verification completed successfully${NC}"
}

# Function: Trigger manual backup
create_backup() {
    echo "📦 Creating manual backup..."
    echo ""
    
    local backup_name="manual-backup-$(date +%Y%m%d-%H%M%S)"
    
    sudo k3s etcd-snapshot save \
        --etcd-s3=false \
        --snapshot-dir="$BACKUP_DIR" \
        --name="$backup_name"
    
    if [ $? -eq 0 ]; then
        echo ""
        echo -e "${GREEN}✅ Backup created successfully: $backup_name.zip${NC}"
        ls -lh "$BACKUP_DIR/$backup_name.zip"
    else
        echo -e "${RED}❌ Backup creation failed${NC}"
        exit 1
    fi
}

# Function: Restore from backup
restore_backup() {
    local backup_file="$1"
    
    if [ -z "$backup_file" ]; then
        echo -e "${RED}❌ No backup file specified${NC}"
        echo "Usage: $0 restore <backup-file>"
        exit 1
    fi
    
    if [ ! -f "$BACKUP_DIR/$backup_file" ]; then
        echo -e "${RED}❌ Backup file not found: $BACKUP_DIR/$backup_file${NC}"
        exit 1
    fi
    
    echo -e "${YELLOW}⚠️  WARNING: This will restore the cluster to a previous state!${NC}"
    echo "Backup file: $backup_file"
    echo ""
    read -p "Are you sure you want to proceed? (yes/no): " confirm
    
    if [ "$confirm" != "yes" ]; then
        echo "Restore cancelled."
        exit 0
    fi
    
    echo ""
    echo "🔄 Restoring from backup: $backup_file"
    echo ""
    
    # Stop K3s
    echo "1. Stopping K3s service..."
    sudo systemctl stop k3s
    
    # Restore snapshot
    echo "2. Restoring snapshot..."
    sudo k3s server \
        --cluster-reset \
        --cluster-reset-restore-path="$BACKUP_DIR/$backup_file"
    
    # Start K3s
    echo "3. Starting K3s service..."
    sudo systemctl start k3s
    
    # Wait for cluster to be ready
    echo "4. Waiting for cluster to become ready..."
    sleep 10
    
    kubectl wait --for=condition=Ready nodes --all --timeout=300s
    
    echo ""
    echo -e "${GREEN}✅ Cluster restored successfully${NC}"
    echo ""
    echo "Verify cluster state:"
    echo "  kubectl get nodes"
    echo "  kubectl get pods -A"
}

# Function: Show backup statistics
show_stats() {
    echo "📊 Backup Statistics:"
    echo ""
    
    if [ ! -d "$BACKUP_DIR" ]; then
        echo -e "${RED}❌ Backup directory does not exist${NC}"
        exit 1
    fi
    
    local total_backups=$(ls -1 "$BACKUP_DIR"/*.zip 2>/dev/null | wc -l)
    local total_size=$(du -sh "$BACKUP_DIR" 2>/dev/null | cut -f1)
    local oldest_backup=$(ls -1t "$BACKUP_DIR"/*.zip 2>/dev/null | tail -1 | xargs basename)
    local newest_backup=$(ls -1t "$BACKUP_DIR"/*.zip 2>/dev/null | head -1 | xargs basename)
    
    echo "Total backups:     $total_backups"
    echo "Total size:        $total_size"
    echo "Oldest backup:     $oldest_backup"
    echo "Newest backup:     $newest_backup"
    echo ""
    
    # Check if automated backups are running
    echo "🤖 Automated Backup Status:"
    kubectl get cronjob k3s-backup -n kube-system -o wide 2>/dev/null || echo "  ❌ CronJob not deployed"
    
    echo ""
    echo "📅 Last 5 Backup Jobs:"
    kubectl get jobs -n kube-system -l app.kubernetes.io/name=k3s-backup --sort-by=.metadata.creationTimestamp 2>/dev/null | tail -6
}

# Main command handler
case "$1" in
    list|ls)
        list_backups
        ;;
    verify|check)
        verify_backup "$2"
        ;;
    create|backup)
        create_backup
        ;;
    restore)
        restore_backup "$2"
        ;;
    stats|status)
        show_stats
        ;;
    *)
        echo "Usage: $0 {list|verify|create|restore|stats}"
        echo ""
        echo "Commands:"
        echo "  list              List all available backups"
        echo "  verify <file>     Verify backup integrity"
        echo "  create            Create manual backup now"
        echo "  restore <file>    Restore from backup (DANGEROUS!)"
        echo "  stats             Show backup statistics"
        echo ""
        echo "Examples:"
        echo "  $0 list"
        echo "  $0 verify automated-backup-20260106-020000.zip"
        echo "  $0 create"
        echo "  $0 restore automated-backup-20260106-020000.zip"
        exit 1
        ;;
esac

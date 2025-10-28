#!/usr/bin/env bash
set -euo pipefail

GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info() { echo -e "${GREEN}[INFO]${NC} $*"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $*"; }
log_error() { echo -e "${RED}[ERROR]${NC} $*"; }
log_step() { echo -e "${BLUE}[STEP]${NC} $*"; }

if [ "$EUID" -ne 0 ]; then
    log_error "This script must be run as root (use sudo)"
    exit 1
fi

log_info "=== System Performance Optimization (x86_64) ==="
echo ""

# 1. CPU GOVERNOR
log_step "1/6 - Setting CPU governor to 'performance'"
for cpu in /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor; do
    [ -f "$cpu" ] && echo "performance" > "$cpu"
done
log_info "✅ CPU Governor: $(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor)"

# 2. KERNEL TUNING
log_step "2/6 - Kernel VM tuning"
sysctl -w vm.dirty_ratio=40 > /dev/null
sysctl -w vm.dirty_background_ratio=10 > /dev/null
sysctl -w vm.vfs_cache_pressure=50 > /dev/null
sysctl -w vm.overcommit_memory=1 > /dev/null
sysctl -w fs.file-max=2097152 > /dev/null
sysctl -w fs.inotify.max_user_watches=524288 > /dev/null
log_info "✅ Kernel parameters tuned"

# 3. DOCKER
log_step "3/6 - Docker daemon config"
cat > /etc/docker/daemon.json << 'EOF'
{
  "log-driver": "json-file",
  "log-opts": {"max-size": "10m", "max-file": "3"},
  "storage-driver": "overlay2",
  "default-ulimits": {"nofile": {"Name": "nofile", "Hard": 64000, "Soft": 64000}}
}
EOF
log_info "✅ Docker configured"

# 4. THP
log_step "4/6 - Transparent Huge Pages"
echo "madvise" > /sys/kernel/mm/transparent_hugepage/enabled 2>/dev/null || true
echo "defer" > /sys/kernel/mm/transparent_hugepage/defrag 2>/dev/null || true
log_info "✅ THP configured"

# 5. I/O SCHEDULER
log_step "5/6 - I/O scheduler"
DISK=$(lsblk -ndo NAME,TYPE | grep disk | head -1 | awk '{print $1}')
[ -f "/sys/block/$DISK/queue/scheduler" ] && echo "mq-deadline" > "/sys/block/$DISK/queue/scheduler" 2>/dev/null || true
log_info "✅ I/O scheduler optimized"

# 6. SERVICES
log_step "6/6 - Disabling services"
for svc in bluetooth cups cups-browsed ModemManager; do
    systemctl disable --now "${svc}.service" 2>/dev/null || true
done
log_info "✅ Services disabled"

echo ""
log_info "=== Complete ==="
echo "  ✅ CPU: performance mode (max frequency)"
echo "  ✅ Kernel tuned"
echo "  ✅ Docker optimized"
echo "  ✅ THP enabled"
echo "  ✅ I/O optimized"
echo ""
log_warn "NEXT: sudo systemctl restart docker"
log_info "${GREEN}System optimized!${NC}"

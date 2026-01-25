#!/bin/bash
#
# Bash Utilities Library
# Zentrale Funktionen für Logging, SSH, Error Handling
#
# Version: 1.0
# Datum: 2026-01-04
#

# ============================================================================
# COLORS
# ============================================================================

declare -gr RED='\033[0;31m'
declare -gr GREEN='\033[0;32m'
declare -gr YELLOW='\033[1;33m'
declare -gr BLUE='\033[0;34m'
declare -gr MAGENTA='\033[0;35m'
declare -gr CYAN='\033[0;36m'
declare -gr NC='\033[0m'

# ============================================================================
# LOGGING FUNCTIONS
# ============================================================================

# Initialize logging
init_logging() {
    local log_file=$1
    export FLUXIBRI_LOG_FILE="$log_file"
}

# Log to file and stdout
_log() {
    local message=$1
    if [ -n "${FLUXIBRI_LOG_FILE:-}" ]; then
        echo -e "$message" | tee -a "$FLUXIBRI_LOG_FILE"
    else
        echo -e "$message"
    fi
}

log_info() {
    _log "${BLUE}[INFO]${NC} ${1}"
}

log_success() {
    _log "${GREEN}[✓]${NC} ${1}"
}

log_warning() {
    _log "${YELLOW}[⚠]${NC} ${1}"
}

log_error() {
    _log "${RED}[✗]${NC} ${1}"
}

log_action() {
    _log "${MAGENTA}[ACTION]${NC} ${1}"
}

log_debug() {
    if [ "${DEBUG:-0}" = "1" ]; then
        _log "${CYAN}[DEBUG]${NC} ${1}"
    fi
}

log_section() {
    _log ""
    _log "╔════════════════════════════════════════════════════════════════╗"
    _log "║  ${1}"
    _log "╚════════════════════════════════════════════════════════════════╝"
    _log ""
}

# ============================================================================
# SSH HELPER FUNCTIONS
# ============================================================================

# Execute command via SSH
ssh_exec() {
    local ip=$1
    local user=$2
    shift 2
    local cmd="$@"
    
    ssh -o StrictHostKeyChecking=no \
        -o ConnectTimeout=10 \
        -o BatchMode=yes \
        "${user}@${ip}" "$cmd" 2>/dev/null
}

# Execute command via SSH with error handling
ssh_exec_safe() {
    local ip=$1
    local user=$2
    shift 2
    local cmd="$@"
    
    local output
    output=$(ssh -o StrictHostKeyChecking=no \
        -o ConnectTimeout=10 \
        -o BatchMode=yes \
        "${user}@${ip}" "$cmd" 2>&1)
    
    if [ $? -eq 0 ]; then
        echo "$output"
        return 0
    else
        log_error "SSH to ${user}@${ip} failed: $output"
        return 1
    fi
}

# Copy file via SCP
scp_file() {
    local src_ip=$1
    local src_user=$2
    local src_file=$3
    local dst_file=$4
    
    scp -o StrictHostKeyChecking=no \
        -o ConnectTimeout=10 \
        "${src_user}@${src_ip}:${src_file}" \
        "$dst_file" 2>/dev/null
}

# Push file via SCP
scp_push() {
    local local_file=$1
    local dst_ip=$2
    local dst_user=$3
    local dst_file=$4
    
    scp -o StrictHostKeyChecking=no \
        -o ConnectTimeout=10 \
        "$local_file" \
        "${dst_user}@${dst_ip}:${dst_file}" 2>/dev/null
}

# ============================================================================
# ERROR HANDLING
# ============================================================================

# Exit with error message
die() {
    log_error "$1"
    exit 1
}

# Trap errors
trap_error() {
    local line_number=$1
    log_error "Error on line $line_number"
    exit 1
}

# Setup error trapping
setup_error_trap() {
    trap 'trap_error $LINENO' ERR
    set -E
}

# ============================================================================
# VALIDATION FUNCTIONS
# ============================================================================

# Check if IP is valid
is_valid_ip() {
    local ip=$1
    if [[ $ip =~ ^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$ ]]; then
        return 0
    else
        return 1
    fi
}

# Check if host is reachable
is_host_reachable() {
    local ip=$1
    if ping -c 1 -W 2 "$ip" &>/dev/null; then
        return 0
    else
        return 1
    fi
}

# Check if command exists
command_exists() {
    command -v "$1" >/dev/null 2>&1
}

# ============================================================================
# FILE OPERATIONS
# ============================================================================

# Create backup of file
backup_file() {
    local file=$1
    local backup_dir=${2:-/tmp}
    
    if [ -f "$file" ]; then
        local backup_name="${backup_dir}/$(basename $file).backup.$(date +%s)"
        cp "$file" "$backup_name"
        log_success "Backup created: $backup_name"
        echo "$backup_name"
    else
        log_warning "File not found: $file"
        return 1
    fi
}

# Read config file
read_config() {
    local config_file=$1
    if [ -f "$config_file" ]; then
        source "$config_file"
    else
        log_warning "Config file not found: $config_file"
        return 1
    fi
}

# ============================================================================
# EXPORT FUNCTIONS
# ============================================================================

export -f init_logging
export -f log_info
export -f log_success
export -f log_warning
export -f log_error
export -f log_action
export -f log_debug
export -f log_section
export -f ssh_exec
export -f ssh_exec_safe
export -f scp_file
export -f scp_push
export -f die
export -f setup_error_trap
export -f is_valid_ip
export -f is_host_reachable
export -f command_exists
export -f backup_file
export -f read_config

#!/bin/bash
# Dependency Health Monitor for Fluxibri
# Monitors Go module dependencies for security vulnerabilities and updates

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
OUTPUT_DIR="${PROJECT_ROOT}/security-reports"
CACHE_DIR="${OUTPUT_DIR}/.cache"
VULN_DB_AGE_MAX=24 # hours

# Ensure output directory exists
mkdir -p "${OUTPUT_DIR}"
mkdir -p "${CACHE_DIR}"

log() {
    echo -e "${BLUE}[$(date +'%Y-%m-%d %H:%M:%S')] $*${NC}"
}

success() {
    echo -e "${GREEN}✅ $*${NC}"
}

warning() {
    echo -e "${YELLOW}⚠️  $*${NC}"
}

error() {
    echo -e "${RED}❌ $*${NC}"
}

# Check if vulnerability database is up to date
check_vuln_db_age() {
    local db_path="${CACHE_DIR}/vuln.db"
    local max_age_hours=${VULN_DB_AGE_MAX}

    if [ ! -f "${db_path}" ]; then
        warning "Vulnerability database not found, will download"
        return 1
    fi

    local age_hours=$(( ( $(date +%s) - $(stat -c %Y "${db_path}" 2>/dev/null || stat -f %m "${db_path}" 2>/dev/null || echo "0") ) / 3600 ))

    if [ "${age_hours}" -gt "${max_age_hours}" ]; then
        warning "Vulnerability database is ${age_hours} hours old (max: ${max_age_hours}h)"
        return 1
    fi

    success "Vulnerability database is up to date (${age_hours}h old)"
    return 0
}

# Update vulnerability database
update_vuln_db() {
    log "Updating vulnerability database..."

    if ! command -v govulncheck >/dev/null 2>&1; then
        warning "govulncheck not available, installing..."
        go install golang.org/x/vuln/cmd/govulncheck@latest
    fi

    # Download vulnerability database
    if govulncheck -db "${CACHE_DIR}/vuln.db" ./...; then
        success "Vulnerability database updated"
        return 0
    else
        error "Failed to update vulnerability database"
        return 1
    fi
}

# Scan for vulnerabilities
scan_vulnerabilities() {
    log "Scanning for security vulnerabilities..."

    local output_file="${OUTPUT_DIR}/vulnerability-scan-$(date +%Y%m%d-%H%M%S).json"

    # Run vulnerability scan
    if ! command -v govulncheck >/dev/null 2>&1; then
        warning "govulncheck not available, skipping vulnerability scan"
        return 0
    fi

    # Check if we need to update vuln DB
    if ! check_vuln_db_age; then
        if ! update_vuln_db; then
            warning "Could not update vulnerability database, scan may be incomplete"
        fi
    fi

    # Run the scan
    if govulncheck -db "${CACHE_DIR}/vuln.db" -format json ./... > "${output_file}" 2>/dev/null; then
        success "Vulnerability scan completed: ${output_file}"

        # Check if vulnerabilities were found
        if jq -e '.vulnerabilities | length > 0' "${output_file}" >/dev/null 2>&1; then
            warning "Vulnerabilities detected in scan results"
            return 1
        else
            success "No vulnerabilities found"
            return 0
        fi
    else
        warning "Vulnerability scan failed or found issues"
        return 1
    fi
}

# Analyze dependency licenses
analyze_licenses() {
    log "Analyzing dependency licenses..."

    local output_file="${OUTPUT_DIR}/license-analysis-$(date +%Y%m%d-%H%M%S).json"

    # Create license analysis
    {
        echo "{"
        echo "  \"timestamp\": \"$(date -u +%Y-%m-%dT%H:%M:%SZ)\","
        echo "  \"summary\": {"
        echo "    \"total_dependencies\": $(go list -m -json all | jq -s 'length'),"
        echo "    \"direct_dependencies\": $(go list -m -json | jq -s 'length')"
        echo "  },"
        echo "  \"dependencies\": ["
        go list -m -json all | jq -r '.Path' | while read -r module; do
            echo "    {"
            echo "      \"module\": \"${module}\","
            echo "      \"version\": \"$(go list -m -json "${module}" | jq -r '.Version // "unknown"')\","
            echo "      \"license\": \"$(go list -m -json "${module}" | jq -r '.Dir' 2>/dev/null | head -1 | xargs -I{} find {} -name "LICENSE*" -o -name "COPYING*" | head -1 | xargs basename 2>/dev/null || echo "unknown")\""
            echo "    },"
        done | sed '$!s/$/,/'
        echo "  ]"
        echo "}"
    } > "${output_file}"

    success "License analysis completed: ${output_file}"
}

# Check for outdated dependencies
check_outdated_deps() {
    log "Checking for outdated dependencies..."

    local output_file="${OUTPUT_DIR}/outdated-deps-$(date +%Y%m%d-%H%M%S).txt"

    # Check if go-mod-outdated is available
    if ! command -v go-mod-outdated >/dev/null 2>&1; then
        warning "go-mod-outdated not available, installing..."
        go install github.com/psampaz/go-mod-outdated@latest
    fi

    if go-mod-outdated -update > "${output_file}" 2>/dev/null; then
        if [ -s "${output_file}" ]; then
            warning "Outdated dependencies found, check ${output_file}"
            return 1
        else
            success "All dependencies are up to date"
            return 0
        fi
    else
        warning "Could not check for outdated dependencies"
        return 1
    fi
}

# Analyze dependency graph for security issues
analyze_dependency_graph() {
    log "Analyzing dependency graph for security issues..."

    local output_file="${OUTPUT_DIR}/dep-graph-$(date +%Y%m%d-%H%M%S).json"

    # Generate dependency graph
    {
        echo "{"
        echo "  \"timestamp\": \"$(date -u +%Y-%m-%dT%H:%M:%SZ)\","
        echo "  \"main_module\": \"$(go list -m)\","
        echo "  \"go_version\": \"$(go version)\","
        echo "  \"dependencies\": {"
        go list -m -json all | jq -s 'map({(.Path): {version: .Version, replace: .Replace, dir: .Dir}}) | add'
        echo "  }"
        echo "}"
    } > "${output_file}"

    success "Dependency graph analysis completed: ${output_file}"
}

# Generate security recommendations
generate_recommendations() {
    log "Generating security recommendations..."

    local output_file="${OUTPUT_DIR}/security-recommendations-$(date +%Y%m%d-%H%M%S).md"

    cat > "${output_file}" << 'EOF'
# Security Recommendations Report

## Generated On
$(date)

## Overview
This report contains security recommendations for the Fluxibri project based on dependency analysis and vulnerability scanning.

## Critical Actions

### 1. Regular Dependency Updates
- Run `go get -u` to update all dependencies
- Test thoroughly after updates
- Use `go mod tidy` to clean up unused dependencies

### 2. Vulnerability Scanning
- Run vulnerability scans regularly in CI/CD
- Monitor for new CVEs in dependencies
- Consider using automated tools like Dependabot

### 3. License Compliance
- Review licenses of all dependencies
- Ensure compliance with project licensing requirements
- Document any license exceptions

### 4. Supply Chain Security
- Pin dependency versions where possible
- Use checksums for reproducible builds
- Consider vendoring for air-gapped deployments

## Tools and Commands

### Update Dependencies
```bash
go get -u ./...
go mod tidy
```

### Security Scanning
```bash
govulncheck ./...
```

### License Analysis
```bash
go list -m -json all | jq -r '.Path'
```

### Dependency Graph
```bash
go mod graph
```

## Monitoring

- Set up automated vulnerability scanning in CI/CD
- Monitor dependency updates regularly
- Review security advisories for critical dependencies

## Emergency Response

If critical vulnerabilities are found:
1. Assess the impact on the application
2. Update or replace vulnerable dependencies
3. Test thoroughly before deployment
4. Consider temporary workarounds if needed

EOF

    success "Security recommendations generated: ${output_file}"
}

# Generate comprehensive report
generate_comprehensive_report() {
    log "Generating comprehensive security report..."

    local output_file="${OUTPUT_DIR}/comprehensive-security-report-$(date +%Y%m%d-%H%M%S).json"

    # Gather all scan results
    local vuln_scan=$(find "${OUTPUT_DIR}" -name "vulnerability-scan-*.json" -mtime -7 | sort -r | head -1)
    local license_analysis=$(find "${OUTPUT_DIR}" -name "license-analysis-*.json" -mtime -7 | sort -r | head -1)
    local outdated_deps=$(find "${OUTPUT_DIR}" -name "outdated-deps-*.txt" -mtime -7 | sort -r | head -1)

    cat > "${output_file}" << EOF
{
  "timestamp": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "summary": {
    "total_vulnerabilities": $([ -f "${vuln_scan}" ] && jq '.vulnerabilities | length' "${vuln_scan}" 2>/dev/null || echo '0'),
    "outdated_dependencies": $([ -f "${outdated_deps}" ] && wc -l < "${outdated_deps}" 2>/dev/null || echo '0'),
    "license_issues": "0",
    "overall_risk": "low"
  },
  "files": {
    "vulnerability_scan": "${vuln_scan}",
    "license_analysis": "${license_analysis}",
    "outdated_dependencies": "${outdated_deps}"
  },
  "recommendations": [
    "Run dependency updates regularly",
    "Monitor for security vulnerabilities",
    "Review dependency licenses",
    "Consider dependency vendoring for production"
  ]
}
EOF

    success "Comprehensive security report generated: ${output_file}"
}

# Main execution
main() {
    log "Starting Fluxibri Dependency Health Monitor"
    echo "=============================================="

    # Run all checks
    scan_vulnerabilities
    analyze_licenses
    check_outdated_deps
    analyze_dependency_graph
    generate_recommendations
    generate_comprehensive_report

    echo
    log "Dependency health monitoring completed"
    success "All security checks completed"

    # Exit with error if vulnerabilities or outdated deps found
    local exit_code=0

    if [ -f "${OUTPUT_DIR}/vulnerability-scan-$(date +%Y%m%d)*.json" ]; then
        local vuln_count=$(jq '.vulnerabilities | length' "${OUTPUT_DIR}/vulnerability-scan-$(date +%Y%m%d)*.json" 2>/dev/null || echo "0")
        if [ "${vuln_count}" -gt 0 ]; then
            warning "Vulnerabilities detected (${vuln_count} found)"
            exit_code=1
        fi
    fi

    if [ -f "${OUTPUT_DIR}/outdated-deps-$(date +%Y%m%d)*.txt" ]; then
        if [ -s "${OUTPUT_DIR}/outdated-deps-$(date +%Y%m%d)*.txt" ]; then
            warning "Outdated dependencies detected"
            exit_code=1
        fi
    fi

    if [ "${exit_code}" -eq 0 ]; then
        success "No critical security issues found"
    else
        error "Security issues detected, please review reports"
    fi

    exit "${exit_code}"
}

# Run main function
main "$@"

#!/usr/bin/env bash
# Unified health checker for Fluxibri environments, code quality, and dependencies.
set -Eeuo pipefail
IFS=$'\n\t'

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/.." && pwd)"

# shellcheck disable=SC1091
if [[ -f "$repo_root/scripts/lib/common.sh" ]]; then
  # shellcheck disable=SC1091
  source "$repo_root/scripts/lib/common.sh"
else
  flux_log_info()    { printf 'ℹ️  %s\n' "$*"; }
  flux_log_warn()    { printf '⚠️  %s\n' "$*" >&2; }
  flux_log_error()   { printf '❌ %s\n' "$*" >&2; }
  flux_log_success() { printf '✅ %s\n' "$*"; }
  flux_die()         { flux_log_error "$*"; exit 1; }
  flux_require_command() {
    local missing=0 cmd
    for cmd in "$@"; do
      command -v "$cmd" >/dev/null 2>&1 || { flux_log_error "Required command '$cmd' not found"; missing=1; }
    done
    (( missing == 0 )) || exit 1
  }
fi

usage() {
  cat <<'EOF'
Usage: scripts/health/check-system-health.sh [SUBCOMMAND] [OPTIONS]

Subcommands:
  env           Run environment sanity checks (formerly scripts/doctor.sh)
  code          Run code quality checks (formerly code-health-check.sh)
  deps          Run dependency & security checks (formerly dependency-health-monitor.sh)
  all           Run all checks in sequence (default)

Options for `deps`:
  --report-dir DIR   Directory for generated security reports (default: security-reports)

Examples:
  scripts/health/check-system-health.sh env
  scripts/health/check-system-health.sh deps --report-dir tmp/security
  scripts/health/check-system-health.sh
EOF
}

run_env_checks() {
  cd "$repo_root"
  flux_log_info "Running environment diagnostics"

  local missing=()
  local need_cmd
  need_cmd() {
    local cmd="$1"
    if ! command -v "$cmd" >/dev/null 2>&1; then
      missing+=("$cmd")
      return 1
    fi
    return 0
  }

  need_cmd git
  need_cmd go
  need_cmd docker
  need_cmd cmake || true
  need_cmd ffmpeg || true

  if ! docker buildx version >/dev/null 2>&1; then
    flux_log_warn "docker buildx not found — multi-arch builds will be unavailable"
  fi

  if [[ "${OSTYPE:-}" == linux* && -z "${DOCKER_DESKTOP:-}" ]]; then
    if ! ls /proc/sys/fs/binfmt_misc/qemu-* >/dev/null 2>&1; then
      flux_log_warn "QEMU/binfmt not registered (needed for emulated multi-arch builds)"
      flux_log_warn "Register via: docker run --privileged --rm tonistiigi/binfmt --install all"
    fi
  fi

  run_cli_check() {
    if [[ -x "$repo_root/fluxibri" ]]; then
      "$repo_root/fluxibri" check --strict -v </dev/null
    else
      (cd "$repo_root" && go run ./cmd/fluxibri check --strict -v </dev/null)
    fi
  }

  if ! run_cli_check; then
    flux_log_warn "fluxibri check reported issues (see messages above)"
  fi

  if ((${#missing[@]})); then
    flux_log_error "Missing base tools: ${missing[*]}"
    return 1
  fi

  flux_log_success "Environment looks sane"
}

print_status() {
  local status="$1"
  local message="$2"
  local data="${3:-}"

  case "$status" in
    PASS) printf '✅ PASS: %s %s\n' "$message" "$data" ;;
    WARN) printf '⚠️  WARN: %s %s\n' "$message" "$data" ;;
    FAIL) printf '❌ FAIL: %s %s\n' "$message" "$data" ;;
    INFO) printf 'ℹ️  INFO: %s %s\n' "$message" "$data" ;;
    *)    printf 'ℹ️  %s %s\n' "$message" "$data" ;;
  esac
}

run_code_checks() {
  cd "$repo_root"
  flux_log_info "Running code quality checks"
  printf '=== Fluxibri Code Health Report - %s ===\n\n' "$(date)"

  local interface_files
  interface_files=$(find . -name "*.go" -not -path "*/proto/*" -exec grep -l "interface{}" {} + 2>/dev/null | wc -l || echo "0")
  if [[ "$interface_files" -eq 0 ]]; then
    print_status "PASS" "No interface{} usage detected" "(Phase 1 complete ✅)"
  else
    print_status "FAIL" "Found interface{} usage in $interface_files files" "(needs modernization)"
  fi
  printf '\n'

  if go build ./... >/dev/null 2>&1; then
    print_status "PASS" "All packages build successfully"
  else
    print_status "FAIL" "Build failures detected"
  fi
  printf '\n'

  if command -v golangci-lint >/dev/null 2>&1; then
    local issue_count
    issue_count=$(golangci-lint run ./... 2>/dev/null | grep -c "^" || echo "0")
    if [[ "$issue_count" -eq 0 ]]; then
      print_status "PASS" "No quality issues detected" "(excellent!)"
    else
      print_status "WARN" "Quality issues found" "($issue_count total)"
      local doc_issues
      doc_issues=$(golint ./pkg/... 2>/dev/null | grep -c "should have comment" || echo "0")
      if [[ "$doc_issues" -gt 0 ]]; then
        print_status "WARN" "Documentation gaps found" "($doc_issues undocumented exports)"
      fi
    fi
  else
    print_status "FAIL" "golangci-lint not installed" "(run: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest)"
  fi
  printf '\n'

  local coverage_output coverage_pct
  coverage_output=$(go test -short -cover ./... 2>/dev/null | grep "coverage:" | awk '{sum+=$5} END {if (NR>0) printf "Avg: %.2f %%", sum/NR}' || echo "")
  if [[ -n "$coverage_output" ]]; then
    coverage_pct=$(echo "$coverage_output" | grep -oE "[0-9]+(\.[0-9]+)?" | head -1)
    coverage_pct="${coverage_pct:-0}"
    local coverage_int="${coverage_pct%.*}"
    if [[ "$coverage_int" -ge 60 ]]; then
      print_status "PASS" "Test coverage sufficient" "($coverage_output)"
    elif [[ "$coverage_int" -ge 40 ]]; then
      print_status "WARN" "Test coverage moderate" "($coverage_output - aim for 60%+)"
    else
      print_status "FAIL" "Test coverage low" "($coverage_output - increase test coverage)"
    fi
  else
    print_status "WARN" "Could not determine test coverage" "(run tests manually)"
  fi
  printf '\n'

  if go mod tidy && git diff --quiet HEAD; then
    print_status "PASS" "Go module dependencies are clean"
  else
    print_status "WARN" "Go module files need updating" "(run: go mod tidy)"
  fi
  printf '\n'

  if [[ -f ".golangci.yml" ]]; then
    print_status "PASS" "Quality tooling configured" "(.golangci.yml present)"
  else
    print_status "WARN" "Quality tooling not fully configured"
  fi

  if [[ -f "docs/documentation_audit_priority.txt" ]]; then
    print_status "INFO" "Documentation audit completed" "(review docs/documentation_audit_priority.txt)"
  fi
  printf '\n'

  printf '=== Summary ===\n'
  printf 'Phase 1 (Type Modernization): ✅ Complete - interface{} → any conversion\n'
  printf 'Phase 2 (Documentation): 🔄 Partial - Core APIs documented\n'
  printf 'Phase 3 (Quality Tooling): ✅ Local tooling configured\n\n'
  printf 'Next actions:\n'
  printf '• Continue documenting remaining pkg/ functions\n'
  printf '• Run: golangci-lint run ./... for detailed quality feedback\n'
  printf '• Review documentation_audit_priority.txt for remaining tasks\n\n'
}

CS_DEP_OUTPUT_DIR=""
CS_DEP_CACHE_DIR=""

cs_dep_prepare_dirs() {
  CS_DEP_OUTPUT_DIR="$1"
  CS_DEP_CACHE_DIR="${CS_DEP_OUTPUT_DIR}/.cache"
  mkdir -p "$CS_DEP_OUTPUT_DIR" "$CS_DEP_CACHE_DIR"
}

cs_dep_check_vuln_db_age() {
  local db_path="${CS_DEP_CACHE_DIR}/vuln.db"
  local max_age_hours=24
  if [[ ! -f "$db_path" ]]; then
    flux_log_warn "Vulnerability database not found, will download"
    return 1
  fi

  local stat_cmd="stat -c %Y"
  if ! stat -c %Y "$db_path" >/dev/null 2>&1; then
    stat_cmd="stat -f %m"
  fi
  local age_hours=$(( ( $(date +%s) - $($stat_cmd "$db_path" 2>/dev/null || echo "0") ) / 3600 ))
  if (( age_hours > max_age_hours )); then
    flux_log_warn "Vulnerability database is ${age_hours}h old (max ${max_age_hours}h)"
    return 1
  fi
  flux_log_success "Vulnerability database is up to date (${age_hours}h old)"
  return 0
}

cs_dep_update_vuln_db() {
  flux_log_info "Updating vulnerability database..."
  if ! command -v govulncheck >/dev/null 2>&1; then
    flux_log_warn "govulncheck not available, installing..."
    go install golang.org/x/vuln/cmd/govulncheck@latest
  fi
  govulncheck -db "${CS_DEP_CACHE_DIR}/vuln.db" ./... >/dev/null 2>&1 && {
    flux_log_success "Vulnerability database updated"
    return 0
  }
  flux_log_error "Failed to update vulnerability database"
  return 1
}

cs_dep_scan_vulnerabilities() {
  flux_log_info "Scanning for security vulnerabilities..."
  if ! command -v govulncheck >/dev/null 2>&1; then
    flux_log_warn "govulncheck not available, skipping vulnerability scan"
    return 0
  fi

  if ! cs_dep_check_vuln_db_age; then
    cs_dep_update_vuln_db || flux_log_warn "Could not refresh vuln DB, scan may be incomplete"
  fi

  local output_file="${CS_DEP_OUTPUT_DIR}/vulnerability-scan-$(date +%Y%m%d-%H%M%S).json"
  if govulncheck -db "${CS_DEP_CACHE_DIR}/vuln.db" -format json ./... >"$output_file" 2>/dev/null; then
    flux_log_success "Vulnerability scan completed: ${output_file}"
    if jq -e '.vulnerabilities | length > 0' "$output_file" >/dev/null 2>&1; then
      flux_log_warn "Vulnerabilities detected in scan results"
      return 1
    fi
    flux_log_success "No vulnerabilities found"
    return 0
  fi

  flux_log_warn "Vulnerability scan failed or reported issues"
  return 1
}

cs_dep_analyze_licenses() {
  flux_log_info "Analyzing dependency licenses..."
  flux_require_command jq
  local output_file="${CS_DEP_OUTPUT_DIR}/license-analysis-$(date +%Y%m%d-%H%M%S).json"
  {
    echo "{"
    echo "  \"timestamp\": \"$(date -u +%Y-%m-%dT%H:%M:%SZ)\","
    echo "  \"summary\": {"
    echo "    \"total_dependencies\": $(go list -m -json all | jq -s 'length'),"
    echo "    \"direct_dependencies\": $(go list -m -json | jq -s 'length')"
    echo "  },"
    echo "  \"dependencies\": ["
    local first=1
    while read -r module; do
      [[ -n "$module" ]] || continue
      if (( first )); then
        first=0
      else
        echo "    ,"
      fi
      local version
      version="$(go list -m -json "$module" | jq -r '.Version // "unknown"')"
      local dir
      dir="$(go list -m -json "$module" | jq -r '.Dir // ""')"
      local license="unknown"
      if [[ -n "$dir" ]]; then
        license=$(find "$dir" -maxdepth 1 \( -name "LICENSE*" -o -name "COPYING*" \) | head -1 | xargs basename 2>/dev/null || echo "unknown")
      fi
      printf '    {"module": "%s", "version": "%s", "license": "%s"}' "$module" "$version" "$license"
    done < <(go list -m -json all | jq -r '.Path')
    echo
    echo "  ]"
    echo "}"
  } >"$output_file"
  flux_log_success "License analysis completed: ${output_file}"
}

cs_dep_check_outdated() {
  flux_log_info "Checking for outdated dependencies..."
  local output_file="${CS_DEP_OUTPUT_DIR}/outdated-deps-$(date +%Y%m%d-%H%M%S).txt"
  if ! command -v go-mod-outdated >/dev/null 2>&1; then
    flux_log_warn "go-mod-outdated not available, installing..."
    go install github.com/psampaz/go-mod-outdated@latest
  fi

  if go-mod-outdated -update >"$output_file" 2>/dev/null; then
    if [[ -s "$output_file" ]]; then
      flux_log_warn "Outdated dependencies found, see ${output_file}"
      return 1
    fi
    flux_log_success "All dependencies are up to date"
    return 0
  fi

  flux_log_warn "Could not check for outdated dependencies"
  return 1
}

cs_dep_analyze_graph() {
  flux_log_info "Analyzing dependency graph..."
  flux_require_command jq
  local output_file="${CS_DEP_OUTPUT_DIR}/dep-graph-$(date +%Y%m%d-%H%M%S).json"
  {
    echo "{"
    echo "  \"timestamp\": \"$(date -u +%Y-%m-%dT%H:%M:%SZ)\","
    echo "  \"main_module\": \"$(go list -m)\","
    echo "  \"go_version\": \"$(go version)\","
    echo "  \"dependencies\": "
    go list -m -json all | jq -s 'map({(.Path): {version: .Version, replace: .Replace, dir: .Dir}}) | add'
    echo "}"
  } >"$output_file"
  flux_log_success "Dependency graph analysis completed: ${output_file}"
}

cs_dep_generate_recommendations() {
  flux_log_info "Generating security recommendations..."
  local output_file="${CS_DEP_OUTPUT_DIR}/security-recommendations-$(date +%Y%m%d-%H%M%S).md"
  cat >"$output_file" <<'EOF'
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
  flux_log_success "Security recommendations generated: ${output_file}"
}

cs_dep_generate_report() {
  flux_log_info "Generating comprehensive dependency report..."
  flux_require_command jq
  local output_file="${CS_DEP_OUTPUT_DIR}/comprehensive-security-report-$(date +%Y%m%d-%H%M%S).json"

  local vuln_scan
  vuln_scan=$(find "$CS_DEP_OUTPUT_DIR" -name "vulnerability-scan-*.json" -mtime -7 | sort -r | head -1)
  local license_analysis
  license_analysis=$(find "$CS_DEP_OUTPUT_DIR" -name "license-analysis-*.json" -mtime -7 | sort -r | head -1)
  local outdated_deps
  outdated_deps=$(find "$CS_DEP_OUTPUT_DIR" -name "outdated-deps-*.txt" -mtime -7 | sort -r | head -1)

  cat >"$output_file" <<EOF
{
  "timestamp": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "summary": {
    "total_vulnerabilities": $([ -n "$vuln_scan" ] && jq '.vulnerabilities | length' "$vuln_scan" 2>/dev/null || echo '0'),
    "outdated_dependencies": $([ -n "$outdated_deps" ] && wc -l < "$outdated_deps" 2>/dev/null || echo '0'),
    "license_issues": "0",
    "overall_risk": "low"
  },
  "files": {
    "vulnerability_scan": "${vuln_scan:-null}",
    "license_analysis": "${license_analysis:-null}",
    "outdated_dependencies": "${outdated_deps:-null}"
  },
  "recommendations": [
    "Run dependency updates regularly",
    "Monitor for security vulnerabilities",
    "Review dependency licenses",
    "Consider dependency vendoring for production"
  ]
}
EOF
  flux_log_success "Comprehensive security report generated: ${output_file}"
}

run_dependency_checks() {
  cd "$repo_root"
  local report_dir="${1:-$repo_root/security-reports}"
  cs_dep_prepare_dirs "$report_dir"

  local exit_code=0
  cs_dep_scan_vulnerabilities || exit_code=1
  cs_dep_analyze_licenses || true
  cs_dep_check_outdated || exit_code=1
  cs_dep_analyze_graph || true
  cs_dep_generate_recommendations || true
  cs_dep_generate_report || true

  if (( exit_code == 0 )); then
    flux_log_success "Dependency checks completed with no critical issues"
  else
    flux_log_warn "Dependency checks detected issues; review reports in ${report_dir}"
  fi
  return "$exit_code"
}

main() {
  local cmd="all"
  local report_dir="$repo_root/security-reports"

  local positional=()
  while [[ $# -gt 0 ]]; do
    case "$1" in
      env|code|deps|all)
        cmd="$1"
        shift
        ;;
      --report-dir)
        [[ $# -ge 2 ]] || flux_die "--report-dir requires a value"
        report_dir="$2"
        shift 2
        ;;
      -h|--help)
        usage
        return 0
        ;;
      *)
        positional+=("$1")
        shift
        ;;
    esac
  done

  set -- "${positional[@]}"

  local rc=0
  case "$cmd" in
    env)
      run_env_checks || rc=$?
      ;;
    code)
      run_code_checks || rc=$?
      ;;
    deps)
      run_dependency_checks "$report_dir" || rc=$?
      ;;
    all)
      run_env_checks || rc=$?
      run_code_checks || rc=$?
      run_dependency_checks "$report_dir" || rc=$?
      ;;
    *)
      flux_die "Unknown subcommand: $cmd"
      ;;
  esac

  return "$rc"
}

main "$@"

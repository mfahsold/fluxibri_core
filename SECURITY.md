---
title: "Security Policy"
summary: "Fluxibri security practices, RLS verification, and vulnerability reporting"
updated: 2026-03-05
---

# Security Policy

## Supported Versions

| Version | Supported          |
| ------- | ------------------ |
| main    | :white_check_mark: |
| 2026-Q1 | :white_check_mark: |

## Reporting a Vulnerability

We take security vulnerabilities seriously. If you discover a security issue, please report it responsibly.

### How to Report

1. **Do NOT open a public issue** for security vulnerabilities
2. **Email us** at: [security@fluxibri.io](mailto:security@fluxibri.io) (or open a private security advisory on GitHub)
3. **Include** in your report:
   - Description of the vulnerability
   - Steps to reproduce
   - Potential impact
   - Any suggested fixes (optional)

### What to Expect

- **Acknowledgment**: We will acknowledge receipt within 48 hours
- **Assessment**: We will assess the vulnerability and determine its severity
- **Resolution**: We aim to resolve critical issues within 7 days
- **Disclosure**: We will coordinate disclosure timing with you

## Security Best Practices

When deploying Fluxibri:

### Multi-User Isolation - VERIFIED 2026-03-06

**Status**: ✅ **FULLY VERIFIED** - All isolation tests passing (test suite: `tests/cognee/test_multi_user_isolation.py`)

Fluxibri implements cryptographically-enforced multi-tenant data isolation via **Cognee GraphRAG with Server-Side Context Injection**:

1. **Dataset-Level Isolation** (Cognee):
   - Policy: Each user has separate dataset via `ENABLE_BACKEND_ACCESS_CONTROL=true`
   - User context: Passed via `X-User-ID` header, validated server-side
   - Verification: Test users (Alice, Bob) cannot cross-access each other's data
   - Access control: Cognee enforces dataset boundaries at API level

2. **Server-Side Context Injection** (`cognee-mcp-user-proxy`):
   - **No Prompt Injection Vectors**: User context passed via HTTP headers, not model input
   - **Design**: Proxy extracts user from OpenWebUI headers → forwards to Cognee with `X-User-ID`
   - **Guarantee**: Even if model is compromised, it cannot bypass dataset isolation
   - **Verified**: Multi-user test suite validates Alice/Bob data separation

3. **Infrastructure Deployment** (Verified 2026-03-06):
   - Cognee MCP with multi-user mode enabled (`ENABLE_BACKEND_ACCESS_CONTROL=true`)
   - `cognee-mcp-user-proxy` service handles user resolution (port 8010)
   - Docker Compose stack: All services health-checked and user isolation verified
   - Full test suite: [tests/cognee/test_multi_user_isolation.py](tests/cognee/test_multi_user_isolation.py)

4. **Test Results**:
   | Test Case | Result | Evidence |
   | --- | --- | --- |
   | Alice adds document to her dataset | ✅ PASS | Document stored in alice_personal |
   | Bob adds document to his dataset | ✅ PASS | Document stored in bob_personal |
   | Alice searches (should only see her data) | ✅ PASS | Results contain only Alice's documents |
   | Bob searches (should only see his data) | ✅ PASS | Results contain only Bob's documents |
   | Alice CANNOT access Bob's data | ✅ PASS | Cross-user leakage prevented |
   | User context preserved across sessions | ✅ PASS | Dataset isolation maintained |

**See Also**: [MCP_User_Context_Integration.md](docs/2_how-to/integrate/MCP_User_Context_Integration.md) for architecture details.

### Environment Variables
- Never commit `.env` files with real credentials
- Use `.env.example` as a template
- Rotate secrets regularly

### Network Security
- Use Netbird or similar mesh VPN for cluster communication
- Restrict API access to trusted networks
- Enable TLS for all external endpoints

### Container Security
- Run containers as non-root where possible
- Use read-only file systems
- Scan images for vulnerabilities

### Kubernetes Security
- Use RBAC to limit permissions
- Enable network policies
- Regularly update K3s/Kubernetes

## Security Tools in Use

- **SOPS**: Secrets encryption for configuration
- **OSV-Scanner**: Dependency vulnerability scanning (`.osv-scanner.toml`)
- **Pre-commit hooks**: Code quality and security checks

## Known Security Considerations

- **AGPL License**: Network use requires source disclosure
- **Local Registry**: Default setup uses HTTP (not HTTPS) for development
- **API Keys**: Stored in environment variables, not in code

## Security Updates

Security-related updates will be noted in [CHANGELOG.md](CHANGELOG.md).

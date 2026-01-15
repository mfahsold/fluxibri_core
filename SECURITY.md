# Security Policy

## Supported Versions

| Version | Supported          |
| ------- | ------------------ |
| main    | :white_check_mark: |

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

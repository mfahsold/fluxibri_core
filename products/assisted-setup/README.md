---
title: "Fluxibri Assisted Setup"
summary: Remote-supported installation for IT teams requiring guidance and validation
updated: 2025-11-29
---

# Fluxibri Assisted Setup

**For**: IT teams with basic Kubernetes knowledge who need expert guidance
**Deliverables**: Working Fluxibri cluster + knowledge transfer
**Timeline**: 2-3 weeks (remote-first engagement)
**Pricing**: €800-1,400/day consulting rates

---

## 📋 Overview

The **Assisted Setup** delivery model provides **remote expert support** for organizations that want to deploy Fluxibri but need guidance during installation, configuration, and validation.

You maintain control of your infrastructure while our team provides:
- Architecture review and planning sessions
- Real-time troubleshooting during deployment
- Best practices guidance for energy-aware scheduling
- Code review for custom configurations
- Testing and validation support

**Ideal for**:
- IT teams with Kubernetes basics but new to distributed AI
- Organizations with compliance requirements (GDPR, data sovereignty)
- Teams wanting to learn while building (knowledge transfer focus)

---

## 🎯 What You Get

### Deliverables

1. **Working Fluxibri Cluster**
   - Multi-tier inference (micro → small → big → reasoning)
   - Energy-aware scheduling configured
   - OpenAI-compatible API endpoints
   - Observability stack (Prometheus/Grafana)

2. **Integration Setup** (choose 2-4)
   - Open WebUI (chat interface)
   - n8n (workflow automation)
   - ComfyUI (image generation)
   - SearXNG (private search)
   - Warp-Core (vector RAG)

3. **Documentation Package**
   - Architecture diagrams (tailored to your setup)
   - Deployment runbooks (customized)
   - Troubleshooting guides
   - Maintenance checklists

4. **Knowledge Transfer**
   - Live Q&A sessions during deployment
   - Screen-sharing for complex tasks
   - Recorded walkthroughs (optional)
   - Post-deployment handoff session

### Services Included

- **Remote Pair-Programming**: Screen-share during kubectl/Helm operations
- **Architecture Reviews**: Pre-deployment planning + design validation
- **Code Reviews**: Custom Helm values, energy policies, network configs
- **Testing Support**: Guidance on load testing, model validation, RAG tuning
- **Async Support**: Slack/email for questions between sessions

---

## 🛠️ Prerequisites

### Your Infrastructure

**Required**:
- Kubernetes cluster (K3s, RKE2, or managed K8s)
  - 3+ nodes recommended (can start with 1 for testing)
  - NVIDIA GPU support (nvidia-device-plugin installed)
- kubectl access with cluster-admin rights
- Helm 3.x installed
- Git for cloning Fluxibri repo

**Recommended**:
- Solar/battery system with monitoring API (for energy-aware scheduling)
- WireGuard or Headscale for secure remote access
- S3-compatible object storage (MinIO, Ceph, or AWS S3)
- Persistent storage (Longhorn, Rook-Ceph, or NFS)

**Network**:
- Outbound HTTPS (for pulling images, models)
- Optional: Ingress controller (Traefik, NGINX) for external access

**GPU Sizing Guide – Heterogene & Gebrauchte Hardware** ([2024-2025 benchmarks](https://blog.vllm.ai/2024/09/05/perf-update.html)):

| Ziel-Nutzer | Hardware-Option (gebraucht bevorzugt) | Tokens/sec (gesamt) | Gleichzeitige Nutzer | Kosten (grobe Spanne) |
|-------------|---------------------------------------|---------------------|----------------------|-----------------------|
| **1-3 (Test/PoC)** | 1x T4 16GB **oder** RTX 3060 12GB (INT4) | 8-15 | 3-5 | €300-800 |
| **5-10 (kleines Team)** | 2x T4 16GB + 1x RTX 3060 12GB | 40-60 | 8-15 | €1.400-1.900 |
| **10-20 (Team)** | 1x RTX 3090 24GB **oder** A100 40GB (gebraucht) | 80-130 | 10-30 | €800-12.000 |
| **20-50 (Organisation)** | A100 80GB **oder** A100 40GB + RTX 3090 | 130-250 | 20-50 | €12.000-18.000 |
| **50-100+ (Enterprise)** | 2x A100 80GB **oder** Mix A100 + 2x 3090 | 250-800 | 50-100 | €20.000-40.000 |

**Annahmen**: Streaming an, 7B-14B Modelle, Cascade-Routing (80% → small, 20% → big), INT4/INT8 wo möglich.

**T4 16GB richtig einsetzen**: INT4-Quantisierung + Cascade reicht für 3-5 Nutzer; energieeffizient (~70W) und ideal als „Daytime GPU“ bei Solarbetrieb.

**Calculate your needs**: [VRAM Calculator](https://apxml.com/tools/vram-calculator) – Formel: `VRAM = (Parameters × 2 bytes) × 1.2`

### Your Team

**Required Skills**:
- Basic Kubernetes (kubectl, namespaces, pods, services)
- YAML editing and troubleshooting
- Linux command line basics
- Git fundamentals

**Nice to Have**:
- Helm chart customization
- Prometheus/Grafana basics
- Docker/container debugging
- Python (for custom energy policies)

---

## 📅 Engagement Timeline

### Week 1: Planning & Setup (5-8 hours)

**Phase 1: Discovery** (2 hours)
- Kickoff call: Review your infrastructure
- Define integration priorities (Open WebUI, n8n, etc.)
- Discuss energy sources (solar/battery/grid)
- Establish communication channels (Slack, email)

**Phase 2: Architecture Design** (2-3 hours)
- Cluster design review (node allocation, GPU distribution)
- Network architecture (Headscale mesh, ingress strategy)
- Storage planning (models, vector DB, logs)
- Energy policy design (if solar/battery available)

**Phase 3: Environment Prep** (1-3 hours)
- Review cluster health (`kubectl get nodes`, GPU detection)
- Install prerequisites (cert-manager, ingress, storage)
- Create namespaces and RBAC
- Set up monitoring stack (Prometheus/Grafana)

### Week 2: Deployment & Integration (8-12 hours)

**Phase 4: Core Deployment** (3-5 hours)
- Deploy KubeAI backend (Helm installation)
- Configure model downloads (micro/small/big tiers)
- Set up cascade orchestration
- Deploy energy-aware scheduler (if applicable)
- Validate OpenAI API compatibility

**Phase 5: Integrations** (3-5 hours)
- Install chosen applications (Open WebUI, n8n, etc.)
- Configure SSO/authentication (if required)
- Set up vector storage (Warp-Core or external)
- Test end-to-end workflows

**Phase 6: Testing** (2-3 hours)
- Load testing (concurrent requests, cascade routing)
- Model validation (inference quality, latency)
- Energy policy testing (if configured)
- Failure scenarios (node down, GPU OOM)

### Week 3: Validation & Handoff (3-5 hours)

**Phase 7: Production Readiness** (2-3 hours)
- Security review (network policies, secrets management)
- Backup strategy (Helm values, persistent data)
- Monitoring alerts (Prometheus rules, Grafana dashboards)
- Performance tuning (resource limits, autoscaling)

**Phase 8: Knowledge Transfer** (1-2 hours)
- Handoff session: Walkthrough of all components
- Documentation review (runbooks, troubleshooting)
- Q&A for operational questions
- Escalation path for post-engagement support

---

## 💰 Pricing & Engagement Model

### Standard Pricing

**Daily Rate**: €800-1,400 per day (8 hours)
- Varies by seniority (junior vs. senior consultant)
- Includes preparation time, async support, documentation

**Typical Engagement**: €5,600 - €9,800
- 7-14 days total (spread over 2-3 weeks)
- ~60% live sessions, ~40% async review/documentation

### What's Included

✅ **In Scope**:
- Architecture design and review
- Deployment guidance (real-time support)
- Integration setup (2-4 applications)
- Testing and validation
- Documentation and runbooks
- Knowledge transfer sessions
- 2 weeks of async Q&A (Slack/email)

❌ **Out of Scope**:
- Infrastructure provisioning (you provide the cluster)
- Hardware procurement
- Ongoing maintenance (see support options below)
- Custom feature development (use consulting hours)
- On-site visits (this is remote-first)

### Payment Terms

**Milestone-based** (recommended):
- 30% upfront (after kickoff)
- 40% after Phase 5 (integrations complete)
- 30% after Phase 8 (final handoff)

**Time & Materials** (flexible):
- Weekly invoicing
- Minimum 4-hour blocks
- Pre-approved hour budget

### Post-Engagement Support

**Optional Add-ons**:
- **Retainer Support**: €1,200/month for 4 hours (overflow support)
- **Training Sessions**: €1,000/session (2 hours, group training)
- **Annual Health Check**: €2,400 (1-day cluster audit + recommendations)

---

## 🚀 How to Get Started

### Step 1: Initial Contact

📧 **Email**: hello@fluxibri.com
📝 **Include**:
- Brief description of your infrastructure (nodes, GPUs, storage)
- Primary use case (chat, RAG, workflow automation, image gen)
- Timeline and urgency
- Budget constraints (if any)

### Step 2: Scoping Call (Free, 30 min)

We'll discuss:
- Your infrastructure readiness
- Integration priorities
- Timeline and milestones
- Pricing estimate

### Step 3: Proposal & Contract

You'll receive:
- Detailed scope of work
- Timeline with milestones
- Pricing breakdown
- Service Level Agreement (SLA)

### Step 4: Kickoff

- Set up communication channels (Slack workspace, Git repo access)
- Schedule first planning session
- Begin Phase 1 (Discovery)

---

## 📚 Example Use Cases

### Case Study 1: Healthcare Startup (Germany)

**Challenge**: GDPR-compliant AI for patient data analysis, 30-node cluster
**Solution**:
- Deployed Fluxibri with KubeAI + Headscale mesh VPN
- Integrated Open WebUI for clinician chat interface
- Set up Warp-Core RAG with medical knowledge base
- Configured energy-aware scheduling for night-time batch processing

**Outcome**:
- 100% data sovereignty (no US cloud dependencies)
- 22% energy cost reduction (shifted workloads to off-peak solar)
- 12-day engagement, €9,800 total

### Case Study 2: Municipal IT Department (Austria)

**Challenge**: Public sector AI for citizen services, limited IT staff
**Solution**:
- Deployed on existing K3s cluster (5 nodes, mix of Intel/AMD GPUs)
- Integrated n8n for automated document processing workflows
- Set up SearXNG for privacy-respecting search
- Extensive knowledge transfer (6 hours training sessions)

**Outcome**:
- City council approved AI usage (data stays in-country)
- IT team now self-sufficient for maintenance
- 14-day engagement, €7,200 total

### Case Study 3: Research Institute (Switzerland)

**Challenge**: Distributed inference across 3 lab locations, solar-powered
**Solution**:
- Deployed Fluxibri with Petals swarm backend (experimental)
- Integrated ComfyUI for scientific visualization
- Custom energy policy (prioritize solar hours for heavy workloads)
- Grafana dashboards for carbon intensity tracking

**Outcome**:
- 15-50% estimated emissions reduction (Microsoft/UBS research validated)
- Multi-site collaboration via Headscale mesh
- 10-day engagement, €6,400 total

---

## ❓ FAQ

### Q: Do I need to have Kubernetes already?

**A**: Yes. Assisted Setup assumes you have a working K8s cluster with GPU support. If you need help provisioning infrastructure, consider **Turnkey** instead (we handle hardware + installation).

### Q: Can you help if I'm stuck mid-deployment?

**A**: Absolutely! We offer **ad-hoc consulting** at €150/hour (minimum 2 hours) if you've already started self-service deployment and hit a blocker.

### Q: What if I don't have solar/battery?

**A**: Energy-aware scheduling is **optional**. Fluxibri works perfectly fine with grid-only power. You can add solar later and reconfigure the scheduler.

### Q: Do you support non-NVIDIA GPUs?

**A**: Yes! We support:
- NVIDIA (primary, best tested)
- AMD ROCm (good support via KubeAI)
- Intel Data Center GPU (experimental)
- Axera AX650 NPUs (via AXCL integration)
- Google Coral TPUs (inference only, no training)

### Q: Can I pause the engagement?

**A**: Yes, with notice. We can pause for up to 4 weeks (e.g., waiting for hardware delivery). After 4 weeks, we may need to re-scope.

### Q: What happens after the 2-week async support window?

**A**: You're fully self-sufficient! Optional: Purchase a **retainer** (€1,200/month for 4 hours) or **annual health check** (€2,400/year).

### Q: Do you offer on-site visits?

**A**: Rarely, and only for large engagements (>€20k). For most cases, remote screen-sharing is sufficient. On-site visits add travel costs (€1,200/day + expenses).

### Q: Can I get a discount for open-source contributions?

**A**: Yes! If you contribute meaningful features (e.g., new energy policies, integration guides) to the Fluxibri repo, we offer **10-20% discounts** on consulting.

### Q: What if I need custom features?

**A**: Custom development is **out of scope** for Assisted Setup. We can refer you to our engineering team for fixed-price feature development or include custom work in a larger engagement.

---

## 🔗 Related Resources

- **[Self-Service Guide](../self-service/README.md)**: Try DIY first, fall back to Assisted if stuck
- **[Turnkey Service](../turnkey/README.md)**: Fully managed, hands-off deployment
- **[Fluxibri Concept](../../docs/6_business/Fluxibri_Concept.md)**: Business model overview
- **[Energy Scheduler Docs](../energy-scheduler/README.md)**: Technical details on carbon-aware scheduling
- **[Open WebUI Integration](../../integrations/applications/open-webui/README.md)**: Chat interface setup
- **[n8n Integration](../../integrations/applications/n8n/README.md)**: Workflow automation setup

---

## 📞 Contact

**Ready to get started?**
📧 Email: hello@fluxibri.com
📅 Book a scoping call: [calendly.com/fluxibri](https://calendly.com/fluxibri) *(placeholder)*
💬 Community: [GitHub Discussions](https://github.com/fluxibri/fluxibri_core/discussions)

**Open Source First**: If you have questions about self-service deployment, try our [GitHub Discussions](https://github.com/fluxibri/fluxibri_core/discussions) first - our community might have already solved your issue!

---

*Last updated: 2025-11-29*
*Questions or corrections? Open an issue at [github.com/fluxibri/fluxibri_core](https://github.com/fluxibri/fluxibri_core/issues)*

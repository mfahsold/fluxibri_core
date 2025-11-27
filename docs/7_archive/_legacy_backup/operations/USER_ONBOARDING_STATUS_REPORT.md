# User Onboarding Status Report

**Generated**: 2025-11-16 17:52
**Cluster**: fluxibri_core K3s (4 nodes)
**Assessment**: Pre-Production Readiness Check

---

## Executive Summary

**CURRENT STATUS**: 🟡 **PRE-PRODUCTION** (Blockers vorhanden)

**Estimated Time to User Onboarding**: **2-8 Stunden** (abhängig von kubectl API Fix)

**Critical Blockers**: 1
**High Priority Issues**: 3
**Medium Priority Issues**: 5

---

## ✅ READY FOR USERS (Funktioniert)

### 1. Frontend Services

| Service | URL | Status | User-Ready |
|---------|-----|--------|------------|
| **Open WebUI** | https://openwebui.fluxibri.lan | ✅ Running | **YES** |
| **n8n** | https://n8n.fluxibri.lan | ✅ Running | **YES** |
| **SearXNG** | http://searxng.fluxibri.lan | ✅ Running | **YES** |
| **Grafana** | https://grafana.fluxibri.lan | ✅ Running | **YES** |

**User Experience**:
- Chat Interface (Open WebUI): ✅ Funktional
- Workflow Automation (n8n): ✅ Funktional
- Web Search (SearXNG): ✅ Funktional
- Monitoring (Grafana): ✅ Funktional

### 2. AI Models (LLM)

| Model | Hardware | Status | Performance | User-Ready |
|-------|----------|--------|-------------|------------|
| **qwen2-5-3b-instruct** | AMD GPU/Pi5 CPU | ✅ Running | ~10 tok/s | **YES** |
| **qwen2-5-1.5b-instruct** | Jetson Orin Nano | ✅ Running | ~9 tok/s | **YES** |
| **qwen2-5-7b** | AMD GPU | ⚠️ Scale-to-zero | ~80 tok/s | **YES*** |
| **raptor-mini** | CPU (flex) | ⚠️ Scale-to-zero | ~8 tok/s | **YES*** |

*Scale-to-zero Models: 5-10 sec cold-start (erste Anfrage langsam)

**User Experience**:
- Fast Models (qwen-3b, qwen-1.5b): ✅ <1s latency
- GPU Models (qwen-7b): ✅ Exzellente Performance (wenn warm)
- Multi-User (5-10 concurrent): ⚠️ Untested

### 3. Image Generation

| Service | Status | Performance | User-Ready |
|---------|--------|-------------|------------|
| **ComfyUI** | ✅ KEDA Autoscaling | 50-60s cold-start | **YES*** |
| **SDXL Lightning** | ✅ Deployed | 3-5 sec/image | **YES*** |

*Einschränkung: Nur 1 GPU (AMD RX 7900 XT) = nur 1 User gleichzeitig

**User Experience**:
- Single Image: ✅ 3-12 sec (abhängig von Resolution)
- Batch Images (4): ✅ 20-30 sec
- First Request: ⚠️ 50-60 sec (Pod startup)

---

## 🔴 BLOCKER (Must-Fix vor User Onboarding)

### 1. kubectl API TLS Timeout (CRITICAL)

**Problem**:
```
Error: net/http: TLS handshake timeout
```

**Impact**:
- ❌ Cluster Management nicht möglich
- ❌ Keine kubectl Commands
- ❌ Deployments/Updates blockiert

**Root Cause (vermutet)**:
- raspillm8850 Node @ 93% CPU (überlastet)
- API Server request queue voll
- ODER: Network connectivity issue

**Fix Time**: **30 Min - 2 Stunden**

**Workaround**: SSH direkt auf Node, lokal troubleshooten

**Action Items**:
1. SSH into 192.168.1.13
2. Run diagnostics (siehe SSH_DIAGNOSTICS_RUNBOOK.md)
3. Restart k3s ODER fix network
4. Verify kubectl access restored

**User Impact**: ⚠️ **Kein direkter User-Impact** (Services laufen)
**Admin Impact**: 🔴 **CRITICAL** (Cluster nicht verwaltbar)

---

## 🟠 HIGH PRIORITY (Sollte behoben werden)

### 1. raspillm8850 CPU Überlastung (93%)

**Impact**:
- API Server Timeouts (siehe Blocker #1)
- Langsame Pod-Starts
- Instabilität

**Fix**: Control-Plane Taint + Workload Migration (2-4h)

**User Impact**: ⚠️ Sporadische Timeouts, langsame Responses

---

### 2. GPU Resource Leak

**Problem**: AMD GPU wird nicht freigegeben nach Pod-Termination

**Impact**:
- ❌ Nur 1 Model gleichzeitig auf GPU
- ❌ ComfyUI blockiert LLM Models (oder umgekehrt)

**Fix**: ROCm Device Plugin Update (2h)

**User Impact**: ⚠️ "Model unavailable" Fehler wenn GPU busy

---

### 3. TLS Certificates "Ready: False"

**Problem**: Alle Ingress Certs zeigen "Ready: False"

**Impact**:
- ⚠️ Browser-Warnungen (Self-Signed Certs)
- ⚠️ HTTPS nicht vertrauenswürdig

**Fix**: cert-manager troubleshooting (1-2h)

**User Impact**: 🟡 Funktional, aber Browser-Warnung

---

## 🟡 MEDIUM PRIORITY (Nice-to-Have)

### 1. Monitoring Gaps

**Missing**:
- ❌ GPU Utilization Dashboards
- ❌ Model Performance Metrics (TTFT, tok/s)
- ❌ User Request Tracking

**Fix**: Grafana Dashboards (4-6h)

**User Impact**: Keine (nur für Admins)

---

### 2. No Automated Backups

**Missing**:
- ❌ n8n workflow backups
- ❌ Open WebUI user data backups
- ❌ Model configs backups

**Fix**: Velero Setup (6-8h)

**User Impact**: 🟡 Risiko bei Datenverlust

---

### 3. No Rate Limiting

**Missing**:
- ❌ Ingress rate limits
- ❌ API request throttling
- ❌ DDoS protection

**Fix**: NGINX Ingress annotations (1-2h)

**User Impact**: 🟡 Cluster könnte überlastet werden

---

### 4. Documentation Gaps

**Missing User Guides**:
- ❌ "How to use Open WebUI"
- ❌ "How to create n8n workflows with LLMs"
- ❌ "How to generate images with ComfyUI"

**Fix**: User Documentation (8-12h)

**User Impact**: 🟡 Steile Lernkurve

---

### 5. No Load Testing

**Missing**:
- ❌ Multi-User Load Tests (5-10 concurrent)
- ❌ Peak Performance Benchmarks
- ❌ Failure Mode Testing

**Fix**: Load Test Suite (6-8h)

**User Impact**: ⚠️ Unbekannte Grenzen

---

## 📋 USER ONBOARDING TIMELINE

### Scenario A: **Quick Fix** (kubectl API + minimal fixes)

**Timeline**: **2-4 Stunden**

**Steps**:
1. ✅ Fix kubectl API (SSH troubleshooting) - 30min - 2h
2. ✅ Verify all services running - 15min
3. ✅ Create User Documentation (minimal) - 1h
4. ✅ Test User Flows (Chat, Image Gen) - 30min

**Ready für**: **5-10 Test Users** (intern, tolerant für kleine Issues)

**Limitations**:
- Browser Cert-Warnings (TLS staging certs)
- GPU kann nur 1 User gleichzeitig bedienen
- Keine Garantien für Multi-User Load
- Kein Backup-System

---

### Scenario B: **Production-Ready** (alle High-Priority Fixes)

**Timeline**: **8-16 Stunden**

**Steps**:
1. ✅ Fix kubectl API - 2h
2. ✅ Fix raspillm8850 CPU (Taint + Migration) - 4h
3. ✅ Fix GPU Resource Leak - 2h
4. ✅ Fix TLS Certificates (LetsEncrypt Prod) - 2h
5. ✅ Create User Documentation - 4h
6. ✅ Load Testing (5-10 users) - 4h

**Ready für**: **20-50 Users** (Beta, stable)

**Features**:
- ✅ Stable API Server
- ✅ Trusted HTTPS Certificates
- ✅ Multi-Model GPU Sharing
- ✅ Load-tested für 10 concurrent users
- ✅ Comprehensive User Guides

---

### Scenario C: **Enterprise-Ready** (alle Fixes + Nice-to-Haves)

**Timeline**: **40-60 Stunden** (1-2 Wochen)

**Additional Steps**:
7. ✅ GPU Monitoring Dashboards - 4h
8. ✅ Automated Backups (Velero) - 8h
9. ✅ Rate Limiting & DDoS Protection - 2h
10. ✅ Video Generation (AnimateDiff) - 8h
11. ✅ Advanced Load Testing - 8h
12. ✅ Capacity Planning & Scaling Strategy - 8h

**Ready für**: **100+ Users** (Production)

---

## 🎯 RECOMMENDED PATH: **Scenario A → Scenario B**

**Phase 1: Quick Fix (TODAY)** - 2-4h
- Fix kubectl API (BLOCKER)
- Verify services
- Minimal user docs
- Onboard **5 Test Users**

**Phase 2: Stabilization (NEXT WEEK)** - 8-12h
- Fix CPU overload
- Fix GPU leak
- Fix TLS certs
- Load testing
- Onboard **20-50 Beta Users**

**Phase 3: Scale (NEXT MONTH)** - 40-60h
- Monitoring & Alerting
- Backups & DR
- Rate Limiting
- Advanced Features (Video Gen, etc.)
- Onboard **100+ Production Users**

---

## 📊 SERVICE LEVEL EXPECTATIONS

### Test Users (5-10) - Scenario A

**Uptime**: 🟡 95% (Best Effort)
**Performance**:
- Chat Response: <2 sec (90th percentile)
- Image Generation: <15 sec (single image)

**Support**: 🟡 Best Effort (Discord/Slack)

**Known Issues**:
- Cert Warnings (browser)
- Occasional API timeouts
- Single-user GPU contention

---

### Beta Users (20-50) - Scenario B

**Uptime**: ✅ 98% (Monitored)
**Performance**:
- Chat Response: <1 sec (95th percentile)
- Image Generation: <10 sec (single image)
- Multi-User: 10 concurrent supported

**Support**: ✅ Dedicated Channel (Response <24h)

**SLA**: 🟢 99% for core services (Open WebUI, KubeAI)

---

### Production Users (100+) - Scenario C

**Uptime**: ✅ 99.5% (SLA-backed)
**Performance**:
- Chat Response: <500ms (99th percentile)
- Image Generation: <8 sec (SDXL Lightning)
- Video Generation: <3 min (16 frames)

**Support**: ✅ Priority Support (<4h response)

**SLA**: 🟢 99.9% for core services
**Backups**: ✅ Daily automated
**Monitoring**: ✅ 24/7 alerting

---

## 🚦 GO/NO-GO DECISION

### ✅ GO for Test Users (5-10) - **AFTER kubectl API Fix**

**Criteria**:
- ✅ Open WebUI accessible
- ✅ At least 1 LLM model responding
- ✅ ComfyUI can generate images
- ✅ Basic user guide available

**Estimated**: **2-4 hours** from now (after API fix)

---

### ⏸️ WAIT for Beta Users (20-50)

**Criteria**:
- ✅ All High-Priority issues fixed
- ✅ Load tested (10 concurrent)
- ✅ Monitoring dashboards live
- ✅ Trusted HTTPS certificates

**Estimated**: **3-5 Tage** from now

---

### ⏸️ WAIT for Production (100+)

**Criteria**:
- ✅ All Medium-Priority issues addressed
- ✅ Automated backups
- ✅ Rate limiting
- ✅ Comprehensive documentation

**Estimated**: **2-4 Wochen** from now

---

## 📞 IMMEDIATE ACTION REQUIRED

**YOU (Admin)**:
1. SSH into 192.168.1.13
2. Run SSH diagnostics (see SSH_DIAGNOSTICS_RUNBOOK.md)
3. Paste output here for analysis

**ME (Assistant)**:
1. Analyze diagnostics
2. Provide concrete fix commands
3. Monitor API recovery

**Goal**: Restore kubectl access within **30min - 2h**

**Then**: Proceed with User Onboarding (Scenario A)

---

## ✅ FINAL VERDICT

**Question**: "When can we onboard first users?"

**Answer**:
- **Test Users (5-10)**: ✅ **2-4 Stunden** (after kubectl API fix)
- **Beta Users (20-50)**: ⏸️ **3-5 Tage** (after stabilization)
- **Production (100+)**: ⏸️ **2-4 Wochen** (after full hardening)

**Recommended**: Start with **Scenario A** (Test Users) TODAY after fixing kubectl API.

---

**Status**: 🟡 AWAITING kubectl API FIX
**Next Step**: SSH Diagnostics auf 192.168.1.13

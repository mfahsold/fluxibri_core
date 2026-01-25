---
title: "SearXNG Integration"
summary: Privacy-respecting metasearch engine for Fluxibri-powered search applications
updated: 2025-11-28
---

# SearXNG Integration

**Purpose**: Self-hosted, privacy-focused metasearch engine aggregating results from 70+ search providers
**Use Cases**: Private web search, research, data gathering, RAG data sourcing
**Complexity**: Low (simple deployment, works out-of-box)

---

## 🔍 Overview

**SearXNG** is a free, privacy-respecting **metasearch engine** that aggregates results from multiple search engines (Google, Bing, DuckDuckGo, Wikipedia, etc.) without tracking users.

**Why SearXNG + Fluxibri?**
- **Privacy**: No user tracking, no search history stored, no cookies
- **Data sovereignty**: Search data never leaves your infrastructure
- **RAG integration**: Feed search results to Fluxibri AI for augmented generation
- **Customizable**: Enable/disable engines, filter results, custom themes
- **Open source**: AGPLv3 licensed, no vendor lock-in

**Perfect for**:
- Organizations with strict privacy requirements (GDPR, HIPAA)
- Research teams needing unbiased search results
- RAG pipelines requiring real-time web data
- Educational institutions prioritizing student privacy

---

## ⚡ Quick Start

### Prerequisites

**Infrastructure**:
- Kubernetes cluster (no GPU required)
- Fluxibri core services (optional, for AI-augmented search)
- Ingress controller (Traefik or NGINX)
- Redis (for caching, optional but recommended)

**Resources**:
- CPU: 0.5-1 core (minimal load)
- RAM: 512 MB - 1 GB
- Storage: 1 GB (config + cache)

### Installation (Helm - Recommended)

```bash
# Add Fluxibri Helm repo
helm repo add fluxibri https://charts.fluxibri.org
helm repo update

# Create namespace
kubectl create namespace searxng

# Deploy SearXNG
helm install searxng fluxibri/searxng \
  --namespace searxng \
  --set ingress.enabled=true \
  --set ingress.hosts[0].host=search.yourdomain.com \
  --set redis.enabled=true

# Wait for deployment
kubectl wait --for=condition=ready pod -l app=searxng -n searxng --timeout=120s
```

**Access**: Open `https://search.yourdomain.com`

### Installation (Docker Compose)

For single-node deployments:

```yaml
# docker-compose.yml
version: '3.8'
services:
  searxng:
    image: searxng/searxng:latest
    container_name: searxng
    ports:
      - "8080:8080"
    volumes:
      - ./searxng:/etc/searxng:rw
    environment:
      - SEARXNG_BASE_URL=https://search.yourdomain.com
    restart: unless-stopped

  redis:
    image: redis:7-alpine
    container_name: searxng-redis
    command: redis-server --save 30 1 --loglevel warning
    volumes:
      - redis-data:/data
    restart: unless-stopped

volumes:
  redis-data:
```

Run: `docker-compose up -d`

---

## 🔧 Configuration

### Basic Setup

**1. Enable/Disable Search Engines**

Edit `settings.yml`:

```yaml
engines:
  - name: google
    engine: google
    shortcut: go
    disabled: false  # Set to true to disable

  - name: duckduckgo
    engine: duckduckgo
    shortcut: ddg
    disabled: false

  - name: wikipedia
    engine: wikipedia
    shortcut: wp
    disabled: false

  - name: arxiv
    engine: arxiv
    shortcut: arx
    categories: science
    disabled: false  # Great for academic research
```

**ConfigMap example** (Kubernetes):

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: searxng-config
  namespace: searxng
data:
  settings.yml: |
    use_default_settings: true
    server:
      secret_key: "CHANGE_THIS_TO_RANDOM_STRING"
      limiter: false
      image_proxy: true
    search:
      safe_search: 0  # 0=off, 1=moderate, 2=strict
      autocomplete: "duckduckgo"
    engines:
      - name: google
        disabled: false
      - name: bing
        disabled: false
      - name: duckduckgo
        disabled: false
```

Mount via:
```yaml
volumeMounts:
- name: config
  mountPath: /etc/searxng
volumes:
- name: config
  configMap:
    name: searxng-config
```

**2. Enable Redis Caching**

Reduces API calls to upstream engines:

```yaml
# settings.yml
redis:
  url: redis://searxng-redis:6379/0
```

**3. Configure Privacy Settings**

```yaml
# settings.yml
server:
  secret_key: "GENERATE_RANDOM_STRING"
  limiter: true  # Rate limit to prevent abuse
  image_proxy: true  # Proxy images (don't leak IP to hosts)

outgoing:
  request_timeout: 10.0
  useragent_suffix: ""  # Don't append SearXNG version
  pool_connections: 100
  enable_http2: true
```

---

## 🚀 Integration with Fluxibri

### 1. AI-Augmented Search (RAG)

Use SearXNG to **gather web context**, then send to **Fluxibri AI** for summarization:

**Workflow**:
1. User searches "GDPR compliance 2025"
2. SearXNG aggregates results from 10+ engines
3. Extract top 5 result snippets
4. Send to Fluxibri: `"Summarize these search results: {snippets}"`
5. Display AI summary + original results

**Example (using Fluxibri API)**:

```python
import requests

# 1. Search via SearXNG
searxng_url = "https://search.yourdomain.com/search"
search_results = requests.get(searxng_url, params={
    "q": "GDPR compliance 2025",
    "format": "json"
}).json()

# 2. Extract snippets
snippets = [r['content'] for r in search_results['results'][:5]]
context = "\n\n".join(snippets)

# 3. Send to Fluxibri AI
fluxibri_url = "http://fluxibri-api:8000/v1/chat/completions"
ai_response = requests.post(fluxibri_url, json={
    "model": "[Performance Model]",
    "messages": [
        {"role": "system", "content": "Summarize search results concisely."},
        {"role": "user", "content": f"Search results for 'GDPR compliance 2025':\n{context}\n\nSummary:"}
    ],
    "max_tokens": 300
}).json()

summary = ai_response['choices'][0]['message']['content']
print(summary)
```

**Result**: Users get AI-powered summaries of web search (like Perplexity.ai, but self-hosted).

### 2. n8n Integration (Automated Research)

**Use case**: Daily news digest from SearXNG → summarized by Fluxibri → emailed

**n8n workflow**:
1. **Schedule**: Daily at 8 AM
2. **HTTP Request**: Search SearXNG for `"AI news {today's date}"`
   - **URL**: `https://search.yourdomain.com/search?q=AI+news&format=json`
3. **Extract Data**: Get top 10 results (title, URL, snippet)
4. **HTTP Request**: Send to Fluxibri API for summarization
5. **Send Email**: Email summary to team

**n8n Node Config (SearXNG)**:
```json
{
  "method": "GET",
  "url": "https://search.yourdomain.com/search",
  "qs": {
    "q": "={{$json.query}}",
    "format": "json",
    "engines": "google,duckduckgo,bing"
  }
}
```

### 3. Open WebUI Integration

Users can **search the web from chat** using SearXNG:

**Setup** (Open WebUI → Functions → Add):

```python
# web_search_function.py
def web_search(query: str) -> str:
    """Search the web using SearXNG"""
    import requests

    response = requests.get("https://search.yourdomain.com/search", params={
        "q": query,
        "format": "json",
        "engines": "google,duckduckgo"
    })

    results = response.json()['results'][:5]
    formatted = "\n".join([f"- {r['title']}: {r['url']}" for r in results])
    return formatted
```

**Usage** (in chat):
```
User: Search the web for "sustainable AI infrastructure"
Assistant: [Calls web_search function via Open WebUI]
```

### 4. Warp-Core RAG Data Sourcing

Use SearXNG to **populate vector database** with up-to-date web knowledge:

**Workflow**:
1. Define knowledge domains (e.g., "Kubernetes best practices")
2. Daily CronJob: Search SearXNG for domain keywords
3. Extract result content (scrape URLs)
4. Chunk and embed content
5. Upsert to Warp-Core vector DB
6. Now Fluxibri AI can answer with current web knowledge

**CronJob example**:
```yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: searxng-rag-updater
  namespace: searxng
spec:
  schedule: "0 3 * * *"  # Daily at 3 AM
  jobTemplate:
    spec:
      template:
        spec:
          containers:
          - name: updater
            image: python:3.11
            command:
            - python
            - /scripts/update_rag.py
            env:
            - name: SEARXNG_URL
              value: "http://searxng.searxng.svc:8080"
            - name: WARP_CORE_URL
              value: "http://warp-core.fluxibri.svc:8001"
```

---

## 🎯 Example Use Cases

### Use Case 1: Privacy-First Employee Search

**Scenario**: Company provides internal search portal for employees

**Setup**:
- Deploy SearXNG with SSO authentication
- Enable only trusted engines (DuckDuckGo, Wikipedia, academic sources)
- Disable Google/Bing (no tracking)
- Log searches locally (GDPR-compliant audit trail)

**Result**: Employees search without data leaking to BigTech.

### Use Case 2: Research Data Pipeline

**Scenario**: Academic team researching climate change

**Setup**:
- SearXNG with arxiv, Google Scholar, PubMed engines enabled
- n8n workflow:
  1. Search SearXNG for "climate change 2025 papers"
  2. Extract PDF URLs
  3. Download PDFs
  4. OCR + chunk text
  5. Embed into Warp-Core
  6. Query via Fluxibri chat: "What are latest findings on Arctic ice melt?"

**Result**: AI answers with cited academic sources.

### Use Case 3: News Monitoring

**Scenario**: NGO monitors news for human rights violations

**Setup**:
- SearXNG searches Google News, DuckDuckGo News daily
- n8n workflow extracts articles matching keywords ("protest", "detention")
- Fluxibri summarizes articles
- Alerts sent to Slack if critical

**Result**: Automated news monitoring with AI triage.

---

## 🔐 Security & Privacy

### Privacy Features

**Enabled by default**:
- ✅ No cookies (stateless)
- ✅ No user tracking
- ✅ No search history stored
- ✅ Image proxy (images fetched via SearXNG, not user's IP)
- ✅ No JavaScript required (works with Tor Browser)

**Recommended hardening**:

```yaml
# settings.yml
server:
  secret_key: "LONG_RANDOM_STRING"  # Change from default!
  limiter: true  # Rate limit (prevent abuse)
  public_instance: false  # Disable if internal-only

outgoing:
  useragent_suffix: ""  # Don't leak SearXNG version
  enable_http2: true
  request_timeout: 10.0
```

### Authentication

SearXNG has **no built-in auth**. Secure with:

**Option 1: Ingress Basic Auth** (simple)
```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: searxng
  annotations:
    nginx.ingress.kubernetes.io/auth-type: basic
    nginx.ingress.kubernetes.io/auth-secret: searxng-basic-auth
spec:
  rules:
  - host: search.yourdomain.com
    http:
      paths:
      - path: /
        backend:
          service:
            name: searxng
            port:
              number: 8080
```

**Option 2: OAuth2 Proxy** (SSO)
- Use OAuth2 Proxy sidecar (Google, Keycloak, Authelia)
- See [Fluxibri SSO docs](../../docs/5_development/sso-integration.md)

**Option 3: VPN-Only Access**
- Only expose SearXNG via Headscale mesh VPN
- No public internet access

### Network Policies

Restrict SearXNG to only necessary traffic:

```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: searxng-netpol
  namespace: searxng
spec:
  podSelector:
    matchLabels:
      app: searxng
  policyTypes:
  - Ingress
  - Egress
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          name: ingress-nginx
    ports:
    - protocol: TCP
      port: 8080
  egress:
  - to:  # Allow queries to search engines
    - namespaceSelector: {}
    ports:
    - protocol: TCP
      port: 443  # HTTPS
  - to:  # Allow Redis
    - podSelector:
        matchLabels:
          app: redis
    ports:
    - protocol: TCP
      port: 6379
```

---

## 🛠️ Troubleshooting

### Issue 1: No search results

**Symptoms**: Search returns empty results

**Checklist**:
1. **Check engine status**: Visit `/stats` (shows which engines are working)
2. **Test individual engines**: Search with `!go query` (Google), `!ddg query` (DuckDuckGo)
3. **Check logs**:
   ```bash
   kubectl logs -n searxng deploy/searxng
   ```
4. **Network egress**: Ensure pods can reach internet (HTTPS 443)
5. **Rate limiting**: Some engines block IPs with high request rates (use Redis caching)

**Common fix**: Enable more engines (if Google is blocked, enable Bing + DDG).

### Issue 2: Slow search performance

**Symptoms**: Searches take >5 seconds

**Optimizations**:
1. **Enable Redis caching**:
   ```yaml
   redis:
     url: redis://searxng-redis:6379/0
   ```
2. **Reduce timeout**:
   ```yaml
   outgoing:
     request_timeout: 3.0  # Default is 10s
   ```
3. **Disable slow engines**: Check `/stats` for engine latencies, disable slowest
4. **Reduce result count**:
   ```yaml
   search:
     default_lang: "en"
     max_results: 20  # Default is 30
   ```

### Issue 3: Engines blocked/banned

**Symptoms**: Specific engine returns errors (e.g., Google CAPTCHA)

**Solutions**:
1. **Rotate IP addresses**: Use proxy or VPN
2. **Reduce request rate**:
   ```yaml
   engines:
     - name: google
       disabled: false
       request_timeout: 5.0
       max_requests_per_second: 0.5  # Slow down requests
   ```
3. **Use alternative engines**: Disable blocked engine, enable alternatives
4. **Redis caching**: Reduces upstream requests (less likely to be rate-limited)

### Issue 4: HTTPS redirect loop

**Symptoms**: Browser shows "too many redirects"

**Cause**: Ingress is HTTP, but SearXNG forces HTTPS

**Fix**: Set `SEARXNG_BASE_URL` correctly:
```yaml
env:
- name: SEARXNG_BASE_URL
  value: "https://search.yourdomain.com"  # Must match ingress
```

And ensure ingress uses HTTPS:
```yaml
spec:
  tls:
  - hosts:
    - search.yourdomain.com
    secretName: searxng-tls
```

### Issue 5: JSON API returns HTML

**Symptoms**: `format=json` returns HTML error page

**Cause**: Public instance mode disabled or path issue

**Fix**: Enable public instance (if using API):
```yaml
server:
  public_instance: true
```

Or access API correctly:
```bash
# Correct:
curl "https://search.yourdomain.com/search?q=test&format=json"

# Wrong (missing /search):
curl "https://search.yourdomain.com/?q=test&format=json"
```

---

## 📊 Performance Tuning

### Resource Sizing

| Deployment Size | Searches/Day | CPU | RAM | Redis Cache |
|-----------------|--------------|-----|-----|-------------|
| Personal (1-10 users) | <1,000 | 0.5 core | 512 MB | 256 MB |
| Team (10-50 users) | 1,000-10,000 | 1 core | 1 GB | 512 MB |
| Organization (50-500) | 10,000-100,000 | 2 cores | 2 GB | 2 GB |

### Caching Strategy

**Redis cache settings**:
```yaml
# settings.yml
redis:
  url: redis://searxng-redis:6379/0

server:
  limiter: true

outgoing:
  pool_connections: 100  # Reuse connections
  pool_maxsize: 20
```

**Cache TTL** (in Redis):
- Search results: 1 hour (balance freshness vs. load)
- Autocomplete: 24 hours
- Engine status: 5 minutes

---

## 🔗 Related Resources

- **[Open WebUI Integration](../open-webui/README.md)**: Chat with web search
- **[n8n Integration](../n8n/README.md)**: Automate research workflows
- **[Warp-Core](../../../infrastructure/kubernetes/warp-core/README.md)**: RAG with web data
- **[SearXNG Official Docs](https://docs.searxng.org/)**: Upstream documentation
- **[SearXNG Instances](https://searx.space/)**: Public instances (for comparison)

---

## 📞 Support

**Community**:
- [GitHub Discussions](https://github.com/<user>/fluxibri_core/discussions)
- [SearXNG Chat](https://matrix.to/#/#searxng:matrix.org) (Matrix)

**Commercial Support**:
- Email: support@fluxibri.com
- Consulting: €150/hour (custom engine development, integration)

---

## 🎁 Bonus: Custom Search Engines

You can add **custom engines** for internal data sources:

**Example: Internal Confluence/Wiki Search**

```yaml
# settings.yml
engines:
  - name: confluence
    engine: xpath
    search_url: https://wiki.yourcompany.com/dosearchsite.action?queryString={query}
    results_xpath: //div[@class="search-result"]
    url_xpath: .//a[@class="search-result-link"]/@href
    title_xpath: .//a[@class="search-result-link"]/text()
    content_xpath: .//div[@class="highlights"]//text()
    shortcut: conf
    categories: general
    disabled: false
```

Now users can search internal wiki alongside public web!

---

*Last updated: 2025-11-28*
*Questions or corrections? Open an issue at [github.com/<user>/fluxibri_core](https://github.com/<user>/fluxibri_core/issues)*

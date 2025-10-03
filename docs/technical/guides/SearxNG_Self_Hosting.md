---
title: "SearxNG Self-Hosting Guide"
summary: Complete guide to deploy your own SearxNG instance for Fluxibri
updated: 2025-10-04
---

# SearxNG Self-Hosting for Fluxibri

## Quick Start (Docker Compose)

### Prerequisites
- Docker & Docker Compose installed
- At least 512MB RAM available
- Port 8888 free (or change in config)

### 1. Create Directory Structure

```bash
mkdir -p ~/fluxibri-searxng
cd ~/fluxibri-searxng
```

### 2. Create Docker Compose File

Save as `docker-compose.yml`:

```yaml
version: '3.8'

services:
  searxng:
    image: searxng/searxng:latest
    container_name: fluxibri-searxng
    restart: unless-stopped
    ports:
      - "8888:8080"  # Change 8888 to your preferred port
    volumes:
      - ./searxng:/etc/searxng:rw
    environment:
      - SEARXNG_BASE_URL=http://localhost:8888/
      - SEARXNG_SECRET_KEY=${SEARXNG_SECRET:-changeme}
    networks:
      - searxng-net
    cap_drop:
      - ALL
    cap_add:
      - CHOWN
      - SETGID
      - SETUID
      - DAC_OVERRIDE
    logging:
      driver: "json-file"
      options:
        max-size: "10m"
        max-file: "3"

  redis:
    image: redis:7-alpine
    container_name: fluxibri-searxng-redis
    restart: unless-stopped
    volumes:
      - redis-data:/data
    networks:
      - searxng-net
    command: redis-server --save 30 1 --loglevel warning
    cap_drop:
      - ALL
    cap_add:
      - SETGID
      - SETUID
      - DAC_OVERRIDE

networks:
  searxng-net:
    driver: bridge

volumes:
  redis-data:
    driver: local
```

### 3. Generate Secret Key

```bash
# Generate random secret for session security
SEARXNG_SECRET=$(openssl rand -hex 32)
echo "SEARXNG_SECRET=$SEARXNG_SECRET" > .env
echo "Generated secret key in .env file"
```

### 4. Create Settings File

Create `searxng/settings.yml`:

```yaml
# SearxNG settings for Fluxibri
use_default_settings: true

general:
  debug: false
  instance_name: "Fluxibri Search"
  privacypolicy_url: false
  donation_url: false
  contact_url: false
  enable_metrics: false

brand:
  new_issue_url: ""
  docs_url: ""
  public_instances: ""
  wiki_url: ""

search:
  safe_search: 0  # 0=off, 1=moderate, 2=strict
  autocomplete: "google"
  default_lang: "en"
  formats:
    - html
    - json

server:
  secret_key: "${SEARXNG_SECRET_KEY}"
  limiter: false  # Disable rate limiting for local use
  image_proxy: true
  method: "POST"
  
ui:
  static_use_hash: true
  default_locale: "en"
  query_in_title: false
  infinite_scroll: false
  default_theme: simple
  theme_args:
    simple_style: dark

# Enable only fast, reliable engines
engines:
  - name: duckduckgo
    engine: duckduckgo
    shortcut: ddg
    
  - name: google
    engine: google
    shortcut: go
    use_mobile_ui: false
    
  - name: brave
    engine: brave
    shortcut: br
    time_range_support: true
    
  - name: qwant
    engine: qwant
    shortcut: qw
    categories: [general, news]
    
  - name: wikipedia
    engine: wikipedia
    shortcut: wp
    base_url: 'https://en.wikipedia.org/'
    
  - name: wikidata
    engine: wikidata
    shortcut: wd
    
  - name: stackoverflow
    engine: stackoverflow
    shortcut: st
    
  - name: github
    engine: github
    shortcut: gh

# Disable slow or unreliable engines
disabled_engines:
  - bing
  - yahoo
  - yandex
  - genius
  - 9gag
  - 1x
  - 500px

redis:
  url: redis://redis:6379/0
```

### 5. Launch SearxNG

```bash
# Start services
docker compose up -d

# Check logs
docker compose logs -f searxng

# Wait for "Application startup complete"
```

### 6. Test Instance

```bash
# Test in browser
xdg-open http://localhost:8888

# Test API
curl "http://localhost:8888/search?q=test&format=json" | jq .
```

### 6a. Automated Health Check (Optional but Recommended)

```bash
# Confirm both containers are healthy
docker compose ps --format "table {{.Name}}\t{{.Status}}" | grep -E "searxng|redis"

# Hit the JSON endpoint and fail fast on HTTP errors
curl -fsS "http://localhost:8888/search?q=ping&format=json" >/dev/null

# Validate Redis connectivity from inside the SearxNG container
docker exec fluxibri-searxng redis-cli -h redis PING
```

Add this block to your post-up script or CI probe so regressions surface before Fluxibri starts sending live traffic.

### 7. Configure Fluxibri

Add to `fluxibri_core/.env.local`:

```bash
# Self-hosted SearxNG (no rate limits!)
WEB_RESEARCH_ENABLED=1
WEB_RESEARCH_PROVIDER_PRIORITY=searxng
SEARXNG_ENDPOINT=http://localhost:8888/search
SEARXNG_DISCOVER=0  # Don't discover public instances
```

### 8. Restart Fluxibri

```bash
cd ~/fluxibri_core
./fluxibri down
./fluxibri up
```

## Advanced Configuration

### HTTPS with Traefik

Add to `docker-compose.yml`:

```yaml
services:
  traefik:
    image: traefik:v2.10
    command:
      - --api.insecure=true
      - --providers.docker=true
      - --entrypoints.web.address=:80
      - --entrypoints.websecure.address=:443
      - --certificatesresolvers.myresolver.acme.email=your@email.com
      - --certificatesresolvers.myresolver.acme.storage=/letsencrypt/acme.json
      - --certificatesresolvers.myresolver.acme.httpchallenge.entrypoint=web
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - ./letsencrypt:/letsencrypt
    networks:
      - searxng-net

  searxng:
    # ... existing config ...
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.searxng.rule=Host(`search.yourdomain.com`)"
      - "traefik.http.routers.searxng.entrypoints=websecure"
      - "traefik.http.routers.searxng.tls.certresolver=myresolver"
    ports: []  # Remove port mapping, use Traefik
```

Update Fluxibri config:
```bash
SEARXNG_ENDPOINT=https://search.yourdomain.com/search
```

### Performance Tuning

Edit `searxng/settings.yml`:

```yaml
# More aggressive caching
outgoing:
  request_timeout: 5.0  # Faster timeouts
  max_request_timeout: 10.0
  pool_connections: 100  # More connections
  pool_maxsize: 20
  enable_http2: true

# Better Redis caching
redis:
  url: redis://redis:6379/0
  cache_expire: 3600  # 1 hour cache
```

### Monitoring

```bash
# View metrics
docker stats fluxibri-searxng fluxibri-searxng-redis

# Check search performance
docker compose logs searxng | grep "search time"

# Redis stats
docker exec fluxibri-searxng-redis redis-cli INFO
```

## Troubleshooting

### SearxNG won't start

```bash
# Check logs
docker compose logs searxng

# Common issues:
# 1. Port already in use: Change 8888 to another port
# 2. Permission denied: chmod -R 755 searxng/
# 3. Secret key not set: Check .env file exists
```

### Slow search results

```yaml
# In searxng/settings.yml, disable slow engines:
disabled_engines:
  - bing
  - yahoo
  - startpage  # Often slow
```

### Connection refused from Fluxibri

```bash
# If Fluxibri is in Docker, use host.docker.internal:
SEARXNG_ENDPOINT=http://host.docker.internal:8888/search

# Or join the same network:
docker network connect searxng-net <fluxibri-container>
```

## Security Considerations

### Production Checklist

- ✅ Generate strong secret key (32+ random bytes)
- ✅ Enable HTTPS (Traefik/Nginx)
- ✅ Firewall: Only expose to Fluxibri
- ✅ Regular updates: `docker compose pull && docker compose up -d`
- ✅ Monitor logs for abuse
- ⚠️ Don't expose publicly without authentication

### Firewall Rules (UFW)

```bash
# Only allow from Fluxibri host
sudo ufw allow from 192.168.1.10 to any port 8888
```

### Authentication (Nginx)

```nginx
location / {
    auth_basic "Restricted";
    auth_basic_user_file /etc/nginx/.htpasswd;
    proxy_pass http://localhost:8888;
}
```

## Resource Usage

**Expected Usage**:
- CPU: ~5-10% idle, 20-50% during search
- RAM: ~100-200MB for SearxNG, ~50MB for Redis
- Disk: ~100MB for images, ~50MB for Redis cache
- Network: ~10KB per search query

**Scaling**:
- Small (1-10 users): 1 CPU core, 512MB RAM
- Medium (10-50 users): 2 CPU cores, 1GB RAM
- Large (50+ users): 4 CPU cores, 2GB RAM, multiple instances

## Alternative: Podman

```bash
# Convert to Podman
podman-compose up -d

# Rootless mode
podman play kube docker-compose.yml
```

## Backup & Restore

```bash
# Backup Redis cache
docker exec fluxibri-searxng-redis redis-cli SAVE
docker cp fluxibri-searxng-redis:/data/dump.rdb ./backup/

# Backup config
tar -czf searxng-backup.tar.gz searxng/ .env

# Restore
docker compose down
tar -xzf searxng-backup.tar.gz
docker compose up -d
```

## Updating

```bash
# Pull latest images
docker compose pull

# Restart with new images
docker compose up -d

# Check version
docker exec fluxibri-searxng searxng --version
```

## Next Steps

1. Test search: `curl "http://localhost:8888/search?q=test&format=json"`
2. Configure Fluxibri with your endpoint
3. Monitor performance for first week
4. Consider HTTPS if exposing beyond localhost
5. Set up automated backups

## Resources

- SearxNG Docs: https://docs.searxng.org/
- Docker Hub: https://hub.docker.com/r/searxng/searxng
- GitHub: https://github.com/searxng/searxng

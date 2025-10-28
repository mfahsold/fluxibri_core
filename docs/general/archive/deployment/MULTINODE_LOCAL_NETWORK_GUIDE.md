# Multi-Node Quick Reference Card

**For**: Deploying Fluxibri on 1 coordinator + N remote workers
**Time**: 2-3 hours for 3-node setup **Prerequisites**: Docker, SSH
access, 192.168.2.0/24 network

------------------------------------------------------------------------

# # 🚀 Fast Track Deployment (3 Steps)

# ## **Step 1: Coordinator** (15-30 min)

``` bash
# On coordinator (192.168.2.113):
cd ~/fluxibri_core
bash scripts/setup_coordinator_multinode.sh
# Answer prompts (mostly 'y' for defaults)
```

**Verify**:

``` bash
./fluxibri status  # All services running
redis-cli -h 192.168.2.113 -a "$(grep REDIS_PASSWORD .env.multinode | cut -d'=' -f2)" PING  # PONG
curl http://192.168.2.113:5000/v2/_catalog  # Registry responding
```

------------------------------------------------------------------------

# ## **Step 2: Workers** (30-45 min per node)

``` bash
# Copy script from coordinator:
scp scripts/setup_worker_node.sh user@worker1:~/

# SSH to worker and run:
ssh worker1
export COORDINATOR_IP=192.168.2.113
export COORDINATOR_USER=matthias  # Your coordinator username
bash ~/setup_worker_node.sh
# Answer prompts:
# - Redis password: (fetch from coordinator .env.multinode)
# - Model download: [1] HuggingFace (if good internet) or [2] Sync from coordinator
```

**Verify**:

``` bash
docker ps  # fluxibri-worker_small running
curl http://localhost:8080/health  # {"status":"ok"}
```

**Repeat for Worker 2, 3, ... N**

------------------------------------------------------------------------

# ## **Step 3: Integration Test** (15-30 min)

``` bash
# On coordinator:
# Check workers registered (should see 2+ keys)
docker exec compose-redis-1 redis-cli -a "$(grep REDIS_PASSWORD .env.multinode | cut -d'=' -f2)" KEYS 'services:worker_small:*'

# Test inference
for i in {1..10}; do ./fluxibri ask "What is $i squared?" --tier small; done

# Monitor load distribution
docker logs compose-orchestrator-1 | grep -i "selected worker"
```

**Expected**: Queries distributed across workers, \<15s P95 latency

------------------------------------------------------------------------

# # 📋 Pre-Flight Checklist

# ## **Coordinator**

-   [ ] Fluxibri stack running (`./fluxibri status`)
-   [ ] `.env.multinode` exists with correct COORDINATOR_IP
-   [ ] Docker registry running (`docker ps | grep flux-registry`)
-   [ ] Firewall allows 6379, 9000, 9001, 5000 from 192.168.2.0/24
-   [ ] Redis binds to 0.0.0.0 (`REDIS_BIND_HOST=0.0.0.0` in .env.local)

# ## **Each Worker**

-   [ ] Docker installed (`docker --version`)
-   [ ] SSH access from coordinator (`ssh-copy-id user@worker`)
-   [ ] 5-10 GB disk space for models
-   [ ] Network reachable from coordinator (`ping 192.168.2.XXX`)

------------------------------------------------------------------------

# # 🛠️ Manual Deployment (If Scripts Fail)

# ## **Coordinator Setup**

``` bash
# 1. Merge multinode config
cat .env.multinode >> .env.local

# 2. Regenerate TLS certs with network IPs
export TLS_SAN_IP=192.168.2.113
bash scripts/setup_tls.sh

# 3. Configure firewall
sudo ufw allow from 192.168.2.0/24 to any port 6379,9000,9001,5000

# 4. Ensure Redis binds to network
echo "REDIS_BIND_HOST=0.0.0.0" >> .env.local

# 5. Start stack
./fluxibri up --quick
```

# ## **Worker Setup**

``` bash
# 1. Create directories
mkdir -p ~/fluxibri_worker/{certs,models,logs}

# 2. Sync files from coordinator
rsync -az coordinator:~/fluxibri_core/certs/ ~/fluxibri_worker/certs/
scp coordinator:~/fluxibri_core/deploy/compose/docker-compose.worker.yml ~/fluxibri_worker/docker-compose.yml
scp coordinator:~/fluxibri_core/.env.worker.example ~/fluxibri_worker/.env.worker

# 3. Edit .env.worker
nano ~/fluxibri_worker/.env.worker
# Set WORKER_NODE_IP=192.168.2.XXX
# Set COORDINATOR_IP=192.168.2.113
# Set REDIS_PASSWORD=<from coordinator>

# 4. Download model (HuggingFace)
cd ~/fluxibri_worker/models
huggingface-cli download TinyLlama/TinyLlama-1.1B-Chat-v1.0 --include "*.gguf"

# 5. Pull image
docker pull 192.168.2.113:5000/fluxibri-worker_small:latest

# 6. Configure firewall
sudo ufw allow from 192.168.2.113 to any port 8080

# 7. Start worker
cd ~/fluxibri_worker
docker compose up -d
```

------------------------------------------------------------------------

# # 🚨 Troubleshooting Quick Fixes

# ## **Redis Connection Refused**

``` bash
# On coordinator:
grep REDIS_BIND_HOST .env.local  # Must be 0.0.0.0
sudo ufw status | grep 6379  # Must allow from worker subnet
docker logs compose-redis-1 | grep -i error

# Test from worker:
redis-cli -h 192.168.2.113 -a "$REDIS_PASSWORD" PING
```

# ## **Registry Pull Failed**

``` bash
# On coordinator:
docker logs flux-registry
curl http://localhost:5000/v2/_catalog

# On worker:
curl http://192.168.2.113:5000/v2/_catalog
docker pull 192.168.2.113:5000/fluxibri-worker_small:latest
```

# ## **Worker Not Registering**

``` bash
# Check worker logs:
docker logs fluxibri-worker_small | grep -i "registry\|redis"

# Verify env vars:
docker exec fluxibri-worker_small env | grep SERVICE_REGISTRY_ENABLED

# Check Redis from coordinator:
docker exec compose-redis-1 redis-cli -a "$REDIS_PASSWORD" KEYS 'services:*'
```

# ## **Health Check 404**

``` bash
# Verify health endpoint enabled:
docker exec fluxibri-worker_small env | grep WORKER_HEALTH_PORT

# Check port binding:
docker ps | grep fluxibri-worker_small  # Should show 0.0.0.0:8080

# Test from worker:
curl http://localhost:8080/health

# Test from coordinator:
curl http://192.168.2.114:8080/health
```

------------------------------------------------------------------------

# # 📊 Verification Commands

# ## **Coordinator**

``` bash
# Services running
./fluxibri status

# Redis accessible
redis-cli -h 192.168.2.113 -a "$(grep REDIS_PASSWORD .env.multinode | cut -d'=' -f2)" PING

# Registry catalog
curl http://192.168.2.113:5000/v2/_catalog | jq '.repositories[]'

# Workers registered
docker exec compose-redis-1 redis-cli -a "$(grep REDIS_PASSWORD .env.multinode | cut -d'=' -f2)" KEYS 'services:worker_small:*'
```

# ## **Worker**

``` bash
# Container running
docker ps | grep fluxibri-worker_small

# Health check
curl http://localhost:8080/health

# Logs (no errors)
docker logs fluxibri-worker_small --tail=50

# Redis connection
docker logs fluxibri-worker_small | grep -i "connected to redis"
```

# ## **Integration**

``` bash
# Test query
./fluxibri ask "What is 2+2?" --tier small

# Check routing
docker logs compose-orchestrator-1 | grep "selected worker"

# Worker activity
docker exec compose-redis-1 redis-cli -a "$(grep REDIS_PASSWORD .env.multinode | cut -d'=' -f2)" \
  --scan --pattern 'services:worker_small:*' | \
  xargs -I {} sh -c 'echo "Worker: {}" && redis-cli -a "$(grep REDIS_PASSWORD .env.multinode | cut -d='"'"'='"'"' -f2)" HGET {} last_seen'
```

------------------------------------------------------------------------

# # 🔥 Firewall Rules Reference

# ## **Coordinator** (Allow Inbound from Workers)

``` bash
sudo ufw allow from 192.168.2.0/24 to any port 6379 comment 'Redis'
sudo ufw allow from 192.168.2.0/24 to any port 9000 comment 'Orchestrator gRPC'
sudo ufw allow from 192.168.2.0/24 to any port 9001 comment 'Retriever gRPC'
sudo ufw allow from 192.168.2.0/24 to any port 5000 comment 'Docker Registry'
```

# ## **Workers** (Allow Inbound from Coordinator)

``` bash
sudo ufw allow from 192.168.2.113 to any port 8080 comment 'Worker Health'
```

------------------------------------------------------------------------

# # 📁 Key Files Reference

  -----------------------------------------------------------------------------------------------
  File                               Purpose                   Location
  ---------------------------------- ------------------------- ----------------------------------
  `.env.multinode`                   Coordinator network       `/fluxibri_core/`
                                     config                    

  `docker-compose.worker.yml`        Worker compose            `/fluxibri_core/deploy/compose/`

  `.env.worker.example`              Worker env template       `/fluxibri_core/`

  `setup_coordinator_multinode.sh`   Coordinator automation    `/fluxibri_core/scripts/`

  `setup_worker_node.sh`             Worker automation         `/fluxibri_core/scripts/`

  `MULTINODE_SETUP_PLAN.md`          Detailed deployment guide `/fluxibri_core/`

  `MULTINODE_COMPLETION_STATUS.md`   Session summary           `/fluxibri_core/`
  -----------------------------------------------------------------------------------------------

------------------------------------------------------------------------

# # 🎯 Success Criteria

✅ **Coordinator**: All services healthy, Redis/registry accessible from
network ✅ **Workers**: Containers running, health endpoints responding
✅ **Registry**: Workers show up in `KEYS 'services:worker_small:*'` (2+
keys) ✅ **Inference**: Queries complete in \<15s, distributed across
workers

------------------------------------------------------------------------

# # 📞 Help

-   **Comprehensive Guide**: `MULTINODE_SETUP_PLAN.md`
-   **Session Summary**: `MULTINODE_COMPLETION_STATUS.md`
-   **Agent Rules**: `AGENTS.md` (Multi-Node Integration section)
-   **Existing Tests**: `tests/multinode_integration_test.go`

------------------------------------------------------------------------

**Deployment Time**: 2-3 hours (3 nodes) \| **Scripts**: Automated \|
**Status**: Production-Ready ✅

# scripts/redis_watch.sh
redis-cli monitor | ts '[%F %T]' | sed 's/^/REDIS ⇢ /'

	// Optional Redis client for chat memory and service discovery
	var rdb *redisclient.Client
	if opts, err := config.RedisOptions(); err != nil {
		logging.Logger.Sugar().Warnw("redis options unavailable", "error", err)
	} else if opts != nil {
		if client, connErr := redisutil.ConnectWithRetry(opts, 3); connErr != nil {
			logging.Logger.Sugar().Warnw("redis connection failed", "error", connErr)
		} else {
			rdb = client
			defer func() {
				_ = rdb.Close()
			}()
		}
	}

	orch := ""
	resolvedViaRegistry := false
	var serviceRegistry *discovery.RedisRegistry
	var serviceInstanceID string
	if config.ServiceRegistryEnabled() && rdb != nil {
		serviceRegistry = discovery.NewRedisRegistry(rdb, config.ServiceRegistryTTL())
		lookupCtx, cancel := context.WithTimeout(context.Background(), config.ServiceRegistryDiscoverTimeout())
		addr, err := serviceRegistry.ResolveAddr(lookupCtx, discovery.ServiceOrchestrator)
		cancel()
		if err == nil {
			orch = addr
			resolvedViaRegistry = true
		} else if !errors.Is(err, redisclient.Nil) {
			logging.Logger.Sugar().Warnw("service discovery orchestrator lookup failed", "error", err)
		}
	}
	if orch == "" {
		orch = config.GetStringWithFallback("ORCHESTRATOR_ADDR", "localhost:9000")
	}
	if resolvedViaRegistry {
		logging.Logger.Sugar().Infow("orchestrator endpoint resolved via service registry", "addr", orch)
	} else {
		logging.Logger.Sugar().Infow("orchestrator endpoint resolved via configuration", "addr", orch)
	}

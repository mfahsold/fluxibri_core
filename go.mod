module github.com/mfahsold/go-llama.cpp

go 1.24.0

require (
	github.com/RediSearch/redisearch-go v1.1.1
	github.com/go-skynet/go-llama.cpp v0.0.0-20240314183750-6a8041ef6b46
	github.com/gomodule/redigo v1.9.2
	github.com/google/uuid v1.6.0
	github.com/mfahsold/llm_local v0.1.0
	github.com/redis/go-redis/v9 v9.10.0
	github.com/spf13/cobra v1.9.1
	google.golang.org/grpc v1.73.0
	google.golang.org/protobuf v1.36.6
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/dgryski/go-rendezvous v0.0.0-20200823014737-9f7001d12a5f // indirect
	golang.org/x/net v0.38.0 // indirect
	golang.org/x/sys v0.31.0 // indirect
	golang.org/x/text v0.23.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20250324211829-b45e905df463 // indirect
)

require (
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/spf13/pflag v1.0.6 // indirect
)

replace github.com/go-skynet/go-llama.cpp => github.com/mfahsold/go-llama.cpp v0.1.3-cuda

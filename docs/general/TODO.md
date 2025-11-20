# Axera Worker NPU Integration and Logging Refactor

This document outlines the steps to integrate real NPU inference into the `axera-worker` and improve the logging infrastructure.

## Phase 1: Stabilize Protobufs and Logging

- [ ] **Task 1: Correct Protobuf Definitions**
  - [ ] Simplify `proto/npu_bridge/npu_bridge.proto` to have a clear `Request` and `Response` message.
  - [ ] Ensure `proto/fluxibri/orchestrator/grpc_api.proto` `Worker` service definition is correctly implemented.
  - [ ] Create a `proto-clean` target in the `Makefile` to remove all generated proto files.
  - [ ] Fix `proto-go` and `proto-py` targets to generate files into correct, importable paths.

- [ ] **Task 2: Implement Structured Logging**
  - [ ] Create `cmd/axera-worker/logging.go` to configure `slog` as the global logger.
  - [ ] Replace all `log` and `fmt` print statements in the `axera-worker` Go source code with structured `slog` calls.

## Phase 2: Implement Real NPU Inference

- [ ] **Task 3: Refactor Go Code**
  - [ ] Fix `cmd/axera-worker/main.go` to correctly implement the `WorkerServer` interface.
  - [ ] Fix `cmd/axera-worker/process_manager.go` to correctly handle the lifecycle of the Python process and gRPC connection.

- [ ] **Task 4: Implement NPU Logic in Python**
  - [ ] Modify `unified_axera_inference.py` to replace the `_generate_npu_mock` with a real implementation.
  - [ ] The `_initialize_npu` method must load the `.axmodel`.
  - [ ] The `_generate_npu` method must use `ctypes` to call the `libaxcl_npu.so` library functions to perform inference.

## Phase 3: Verification

- [ ] **Task 5: End-to-End Testing**
  - [ ] Update `tests/live_inference_harness.py` to send a request that specifically targets the NPU model.
  - [ ] Execute `run_test.sh` and verify that the NPU is used for inference.
  - [ ] Check the logs to confirm the entire pipeline is working as expected and that the output is a valid inference result, not a mock string.
  - [ ] Document the final working state and any errors encountered.

  matthias@matthias-ThinkPad-T14s-Gen-6:~/fluxibri_core$ # 1. Copy the config file to /etc/wireguard/wg0.conf
sudo cp /home/matthias/Downloads/WireGuard-Fluxibri-mfh-2.conf /etc/wireguard/wg0.conf

# 2. Set secure permissions (only root can read keys)
sudo chmod 600 /etc/wireguard/wg0.conf

# 3. Start the WireGuard interface
sudo wg-quick up wg0
[sudo: authenticate] Password: 
stat: cannot read table of mounted file systems: Permission denied
stat: cannot read table of mounted file systems: Permission denied
/usr/bin/wg-quick: line 47: ((: ( &  & 0007) == 0: syntax error: operand expected (error token is "&  & 0007) == 0")
Warning: `/etc/wireguard/wg0.conf' is world accessible
[#] ip link add wg0 type wireguard
[#] wg setconf wg0 /dev/fd/63
[#] ip -4 address add 192.168.3.3/32 dev wg0
[#] ip link set mtu 1420 up dev wg0
[#] resolvconf -a wg0 -m 0 -x
[#] wg set wg0 fwmark 51820
[#] ip -4 rule add not fwmark 51820 table 51820
[#] ip -4 rule add table main suppress_prefixlength 0
[#] ip -4 route add 0.0.0.0/0 dev wg0 table 51820
[#] sysctl -q net.ipv4.conf.all.src_valid_mark=1
[#] nft -f /dev/fd/63
matthias@matthias-ThinkPad-T14s-Gen-6:~/fluxibri_core$ sudo wg show
interface: wg0
  public key: mxonpLyvz3sABaAyw/tKctu02v8+80TEsN0rCqC1PEI=
  private key: (hidden)
  listening port: 43650
  fwmark: 0xca6c

peer: FH85XMad+qaaWVkvBTYP+EO46nkk+sK5aoxhJH2mb1g=
  endpoint: 84.61.171.194:51820
  allowed ips: 0.0.0.0/0
  transfer: 0 B received, 148 B sent
matthias@matthias-ThinkPad-T14s-Gen-6:~/fluxibri_core$ 

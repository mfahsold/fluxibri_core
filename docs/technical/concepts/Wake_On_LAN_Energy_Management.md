---
title: Wake-on-LAN Energy Management
summary: Remote system wakeup for energy-aware worker orchestration
updated: 2025-10-09
---

*A tired hummingbird rouses the sleepy machines before dawn.*

Fluxibri integrates Wake-on-LAN (WoL) functionality to dynamically power on idle workers when energy costs drop or solar generation becomes available. This allows the Honey Badger orchestrator to balance performance needs against energy budgets while maintaining instant compute availability.

## Architecture

The `pkg/wol` package provides a minimal Wake-on-LAN implementation that sends magic packets to Wake-on-LAN enabled network interfaces.

```go
// Send magic packet to wake device
err := wol.SendMagicPacket("aa:bb:cc:dd:ee:ff", "192.168.1.255", 9)
```

**Magic Packet Format**:
```
6 bytes: 0xFF repeated (broadcast header)
16 repetitions of target MAC address
Total: 102 bytes sent via UDP broadcast
```

## Integration Points

### Honey Badger Orchestration

The energy scheduler monitors electricity pricing and solar generation:

```go
type EnergyProfile struct {
    PricePerWatt   float32   // $/Watt
    SolarAvailable bool      // PV system active
    GridMixCarbon  float32   // gCO2/kWh
}

type WakeDecision struct {
    TargetMAC     string
    TargetIP      string
    EnergyCost    float32
    ExpectedWorkload int
    WakeupLatency time.Duration
}
```

### Worker Registry Integration

Workers advertise WoL capability during registration:

```yaml
# worker config
wol:
  enabled: true
  mac_address: "aa:bb:cc:dd:ee:ff"
  broadcast_ip: "192.168.1.255"
  port: 9
power_state:
  idle_timeout: "30m"
  wake_on_demand: true
```

### State Machine

```
Idle → Sleeping → Waking → Ready → Active
   ↑           ↑                      ↓
   └───────────┴──────────────────────┘
          user activity / api calls
```

## Security Considerations

**Network Isolation**:
- WoL packets target specific MAC addresses
- Limited to configured broadcast domain
- No authentication beyond network access

**Monitoring**:
```prometheus
# Track WoL success/failure rates
wol_packets_sent_total{worker="worker_big"}
wol_wake_success_total{worker="worker_big"}
wol_wake_timeout_total{worker="worker_big"}
```

## Configuration

```bash
# Worker-specific WoL settings
export WORKER_BIG_WOL_MAC="aa:bb:cc:dd:ee:ff"
export WORKER_BIG_WOL_BROADCAST_IP="192.168.1.255"

# Orchestrator scheduling
export ENERGY_SCHEDULE_ENABLED=1
export WAKE_LATENCY_BUFFER="5s"  # Account for wake time
```

## Limitations

**Network Requirements**:
- WoL-capable NIC (most modern hardware)
- BIOS/UEFI WoL enabled
- Router forwards UDP port 9 (configurable)
- Target device on same broadcast domain

**Timing**:
- Wakeup takes 10-60 seconds depending on hardware
- Orchestrator must buffer wake requests
- Failed wakes require fallback to available workers

**False Positives**:
- Spoofed WoL packets could wake unintended devices
- MAC addresses must be verified against worker registry

## Troubleshooting

**Common Issues**:

*WoL packet not reaching target*:
- Check broadcast IP configuration
- Verify router passes UDP/9
- Test with network utilities: `udp-send aa:bb:cc:dd:ee:ff`

*Device not waking despite packet*:
- Check BIOS WoL settings
- Verify network cable connection
- Test individual NIC WoL support

*Wakeup timing too slow*:
- Measure actual wake times per hardware
- Adjust orchestrator wake buffers
- Consider SSD over HDD for faster POST

**Debug Commands**:
```bash
# Test WoL from another machine
sudo etherwake -i eth0 aa:bb:cc:dd:ee:ff

# Monitor WoL traffic
sudo tcpdump -i eth0 port 9

# Check NIC WoL capability
sudo ethtool eth0 | grep Wake-on
```

## Future Enhancements

**Secure WoL**:
- TLS-encrypted wake requests
- Authentication tokens
- Certificate-based device verification

**Smart Scheduling**:
- Predictive wake based on historical patterns
- Load balancing across multiple similar workers
- Intelligent fallback when WoL fails

**Energy Optimization**:
- Grid frequency monitoring
- Carbon intensity aware scheduling
- Battery state awareness for hybrid setups

---

**Integration Status**: WoL integrated into Honey Badger scheduler  
**Documentation Status**: Core implementation documented  
**Testing Status**: UDP packet generation verified

*Takeaway: Wake-on-LAN enables energy-aware scaling while maintaining compute availability through intelligent power management.*

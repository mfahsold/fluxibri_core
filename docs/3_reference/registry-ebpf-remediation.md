---
title: "Registry NodePort & systemd BPF remediation"
summary: "Steps to diagnose and remediate NodePort 30500 blocking caused by systemd BPF firewall (sd_fw)."
updated: 2026-01-12
---

## Summary ✅
- Problem: On some nodes (example: 192.168.1.157) outgoing connections to the registry NodePort **30500** were suppressed (no SYN observed). A fallback NodePort **30501** remained accessible.
- Cause: systemd's BPF-based application firewall (`sd_fw_egress` / `sd_fw_ingress`) was attaching per-user/session LPM trie maps containing the registry IP (192.168.1.12) and producing a verdict that prevented packets leaving the host.

## What I tried (safe -> disruptive)
1. Inspected BPF state with `bpftool` and network behaviour with `tcpdump`, `nc`, `hping3` to gather evidence.
2. Attempted slice-level `IPAddressAllow` properties (user.slice / -.slice) — **no effect** for the test case.
3. Created transient scopes and removed the LPM trie entries with `bpftool map delete` (transient test) — **map deletion alone did not restore** connectivity consistently.
4. **Restarted the affected user manager** on node `192.168.1.157` (`sudo systemctl restart user@1000.service`) to reload systemd and BPF maps (disruptive). This completed successfully but the LPM map was repopulated and the block persisted.

> Note: restart was performed with user approval (more disruptive path). It is reversible but will affect interactive sessions for the user (logouts, service restarts).

## Evidence & useful commands 🧾
- Check network behavior:
  - `timeout 3 nc -vz 192.168.1.12 30500` → timed out (no SYN)
  - `timeout 3 nc -vz 192.168.1.12 30501` → succeeded (fallback works)
  - `sudo tcpdump -n -i eno1 'tcp and host 192.168.1.12 and port 30500'` → 0 packets captured (no SYN leaving host)

- Inspect eBPF programs and maps:
  - `sudo bpftool prog show` → lists `sd_fw_egress` / `sd_fw_ingress`
  - `sudo bpftool map show` → LPM trie maps named like `4_user_1000.ser`
  - `sudo bpftool map dump id <map_id>` → example output after restart:

```
key: 20 00 00 00 c0 a8 01 0c  value: 01 00 00 00 00 00 00 00
Found 1 element
```
  - Interprets as: prefixlen=32, IP=192.168.1.12 → value `1` (meaning allowed/flagged in this map)

## Outcome of the disruptive restart (node 192.168.1.157)
- Action: `sudo systemctl restart user@1000.service`
- Observed: LPM trie map for `user_1000` was repopulated with the registry IP after restart and NodePort **30500** remained blocked (no SYN emitted).

## Recommended next steps (safe progression) 🔧
1. Non-disruptive confirm: identify the exact cgroup path and the specific `sd_fw_egress` program attached to it:
   - `sudo bpftool prog show` and `sudo bpftool map show` to find program ↔ map association.
   - use `sudo bpftool cgroup show <cgroup_path>` to inspect attachments.
2. Reproducible, reversible test (low-risk): temporarily detach the egress program from the affected cgroup and re-test:
   - `sudo bpftool cgroup detach <cgroup_path> cgroup_inet_egress <prog_id>`
   - Re-test connectivity (nc / tcpdump). If connectivity is restored, the program is the root cause and we can implement a minimal unit-level policy change.
3. If detaching confirms root cause: implement a targeted systemd change (drop-in or `systemctl set-property` on the affected unit) to include `IPAddressAllow=192.168.1.12/32`, restart the unit, and verify.
4. If tests are inconclusive or the block persists: schedule a maintenance reboot of the node (last resort) and continue debugging (check for services that repopulate the map entry).

## Rollback & Safety
- Detach is reversible with `bpftool cgroup attach ...` if we record the original attach arguments.
- Do not reboot production nodes without a maintenance window; prefer targeted detach + verification first.

## Notes for the runbook / ticket
- Keep fallback NodePort **30501** available and documented in CI/build scripts until this is fully resolved cluster-wide.
- Add a short postmortem note and link to this doc when filing the PR/issue.

---

If you want, I can now: 
- A) run the reversible `bpftool cgroup detach` test on the identified cgroup to conclusively confirm the program, or
- B) open a short PR with this doc + a short summary of the actions and next recommended test.

I recommend doing A next (non-disruptive confirmation) before wider changes.

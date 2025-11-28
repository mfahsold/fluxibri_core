matthias@matthias-ThinkPad-T14s-Gen-6:~/fluxibri_core$ # WireGuard-Status + Config (Schlüssel maskieren)
sudo wg show
sudo wg showconf wg0 | sed 's/^PrivateKey.*/PrivateKey = [REDACTED]/'

# DNS- und Resolver-Status
resolvectl status
cat /etc/resolv.conf

# DNS-Tests
dig google.com
dig google.com @1.1.1.1 -4

# Interface/Routes/Policy Routing
ip addr show dev wg0
ip route show table main
ip rule list
ip route show table all | grep wg0

# Systemd-resolved Logs der letzten 10 Minuten
journalctl -u systemd-resolved --since "-10m"
[sudo: authenticate] Password: 
Unable to access interface: No such device
Global
         Protocols: -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
  resolv.conf mode: stub

Link 2 (wlP4p1s0)
    Current Scopes: DNS
         Protocols: +DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
Current DNS Server: 172.20.10.1
       DNS Servers: 172.20.10.1 fe80::44da:30ff:fe09:6264
     Default Route: yes

Link 3 (tailscale0)
    Current Scopes: DNS
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
Current DNS Server: 100.100.100.100
       DNS Servers: 100.100.100.100
        DNS Domain: tailfa97be.ts.net ~0.e.1.a.c.5.1.1.a.7.d.f.ip6.arpa
                    ~100.100.in-addr.arpa ~101.100.in-addr.arpa ~102.100.in-addr.arpa
                    ~103.100.in-addr.arpa ~104.100.in-addr.arpa ~105.100.in-addr.arpa
                    ~106.100.in-addr.arpa ~107.100.in-addr.arpa ~108.100.in-addr.arpa
                    ~109.100.in-addr.arpa ~110.100.in-addr.arpa ~111.100.in-addr.arpa
                    ~112.100.in-addr.arpa ~113.100.in-addr.arpa ~114.100.in-addr.arpa
                    ~115.100.in-addr.arpa ~116.100.in-addr.arpa ~117.100.in-addr.arpa
                    ~118.100.in-addr.arpa ~119.100.in-addr.arpa ~120.100.in-addr.arpa
                    ~121.100.in-addr.arpa ~122.100.in-addr.arpa ~123.100.in-addr.arpa
                    ~124.100.in-addr.arpa ~125.100.in-addr.arpa ~126.100.in-addr.arpa
                    ~127.100.in-addr.arpa ~64.100.in-addr.arpa ~65.100.in-addr.arpa
                    ~66.100.in-addr.arpa ~67.100.in-addr.arpa ~68.100.in-addr.arpa
                    ~69.100.in-addr.arpa ~70.100.in-addr.arpa ~71.100.in-addr.arpa
                    ~72.100.in-addr.arpa ~73.100.in-addr.arpa ~74.100.in-addr.arpa
                    ~75.100.in-addr.arpa ~76.100.in-addr.arpa ~77.100.in-addr.arpa
                    ~78.100.in-addr.arpa ~79.100.in-addr.arpa ~80.100.in-addr.arpa
                    ~81.100.in-addr.arpa ~82.100.in-addr.arpa ~83.100.in-addr.arpa
                    ~84.100.in-addr.arpa ~85.100.in-addr.arpa ~86.100.in-addr.arpa
                    ~87.100.in-addr.arpa ~88.100.in-addr.arpa ~89.100.in-addr.arpa
                    ~90.100.in-addr.arpa ~91.100.in-addr.arpa ~92.100.in-addr.arpa
                    ~93.100.in-addr.arpa ~94.100.in-addr.arpa ~95.100.in-addr.arpa
                    ~96.100.in-addr.arpa ~97.100.in-addr.arpa ~98.100.in-addr.arpa
                    ~99.100.in-addr.arpa ~ts.net
     Default Route: no

Link 4 (br-efeef087015b)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

Link 5 (br-cad79f3e6fd3)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

Link 6 (docker0)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

Link 7 (vethe1e9800)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

Link 11 (veth04b1c77)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

Link 13 (veth011f577)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

Link 15 (vethdee8fe7)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

Link 16 (vethd01d3c4)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

Link 17 (veth19eba88)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

Link 21 (veth519e494)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

Link 22 (veth6908f45)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

Link 23 (veth4237354)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

Link 36 (veth33d5358)
    Current Scopes: none
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
     Default Route: no

# This is /run/systemd/resolve/stub-resolv.conf managed by man:systemd-resolved(8).
# Do not edit.
#
# This file might be symlinked as /etc/resolv.conf. If you're looking at
# /etc/resolv.conf and seeing this text, you have followed the symlink.
#
# This is a dynamic resolv.conf file for connecting local clients to the
# internal DNS stub resolver of systemd-resolved. This file lists all
# configured search domains.
#
# Run "resolvectl status" to see details about the uplink DNS servers
# currently in use.
#
# Third party programs should typically not access this file directly, but only
# through the symlink at /etc/resolv.conf. To manage man:resolv.conf(5) in a
# different way, replace this symlink by a static file or a different symlink.
#
# See man:systemd-resolved.service(8) for details about the supported modes of
# operation for /etc/resolv.conf.

nameserver 127.0.0.53
options edns0 trust-ad
search tailfa97be.ts.net

; <<>> DiG 9.20.11-1ubuntu2.1-Ubuntu <<>> google.com
;; global options: +cmd
;; Got answer:
;; ->>HEADER<<- opcode: QUERY, status: NOERROR, id: 44197
;; flags: qr rd ra; QUERY: 1, ANSWER: 1, AUTHORITY: 0, ADDITIONAL: 1

;; OPT PSEUDOSECTION:
; EDNS: version: 0, flags:; udp: 65494
;; QUESTION SECTION:
;google.com.                    IN      A

;; ANSWER SECTION:
google.com.             148     IN      A       142.251.37.14

;; Query time: 175 msec
;; SERVER: 127.0.0.53#53(127.0.0.53) (UDP)
;; WHEN: Thu Nov 27 16:57:43 CET 2025
;; MSG SIZE  rcvd: 55


; <<>> DiG 9.20.11-1ubuntu2.1-Ubuntu <<>> google.com @1.1.1.1 -4
;; global options: +cmd
;; Got answer:
;; ->>HEADER<<- opcode: QUERY, status: NOERROR, id: 12588
;; flags: qr rd ra; QUERY: 1, ANSWER: 1, AUTHORITY: 0, ADDITIONAL: 1

;; OPT PSEUDOSECTION:
; EDNS: version: 0, flags:; udp: 1232
;; QUESTION SECTION:
;google.com.                    IN      A

;; ANSWER SECTION:
google.com.             92      IN      A       142.250.186.110

;; Query time: 35 msec
;; SERVER: 1.1.1.1#53(1.1.1.1) (UDP)
;; WHEN: Thu Nov 27 16:57:43 CET 2025
;; MSG SIZE  rcvd: 55

Device "wg0" does not exist.
default via 172.20.10.1 dev wlP4p1s0 proto dhcp src 172.20.10.12 metric 600 
10.80.0.0/24 dev br-cad79f3e6fd3 proto kernel scope link src 10.80.0.1 linkdown 
10.80.1.0/24 dev br-efeef087015b proto kernel scope link src 10.80.1.1 
172.17.0.0/16 dev docker0 proto kernel scope link src 172.17.0.1 
172.20.10.0/28 dev wlP4p1s0 proto kernel scope link src 172.20.10.12 metric 600 
0:      from all lookup local
5210:   from all fwmark 0x80000/0xff0000 lookup main
5230:   from all fwmark 0x80000/0xff0000 lookup default
5250:   from all fwmark 0x80000/0xff0000 unreachable
5270:   from all lookup 52
32766:  from all lookup main
32767:  from all lookup default
Nov 27 16:49:54 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[968]: wlP4p1s0: Bus clie>
Nov 27 16:49:54 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[968]: wlP4p1s0: Bus clie>
Nov 27 16:49:54 matthias-ThinkPad-T14s-Gen-6 systemd[1]: Stopping systemd-resolved.ser>
Nov 27 16:49:54 matthias-ThinkPad-T14s-Gen-6 systemd[1]: systemd-resolved.service: Dea>
Nov 27 16:49:54 matthias-ThinkPad-T14s-Gen-6 systemd[1]: Stopped systemd-resolved.serv>
-- Boot 73b2e08676e14e699a3a7349aebc6fe2 --
Nov 27 16:50:28 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Positive Trust Anc>
Nov 27 16:50:28 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: . IN DS 20326 8 2 >
Nov 27 16:50:28 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: . IN DS 38696 8 2 >
Nov 27 16:50:28 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Negative trust anc>
Nov 27 16:50:28 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Using system hostn>
Nov 27 16:50:28 matthias-ThinkPad-T14s-Gen-6 systemd[1]: Started systemd-resolved.serv>
Nov 27 16:50:37 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: wlP4p1s0: Bus clie>
Nov 27 16:50:37 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: wlP4p1s0: Bus clie>
Nov 27 16:50:38 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: tailscale0: Bus cl>
Nov 27 16:50:38 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: tailscale0: Bus cl>
Nov 27 16:50:38 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: tailscale0: Bus cl>
Nov 27 16:50:38 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: tailscale0: Bus cl>
Nov 27 16:50:38 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: tailscale0: Bus cl>
Nov 27 16:50:38 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: tailscale0: Bus cl>
Nov 27 16:50:38 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: tailscale0: Bus cl>
Nov 27 16:50:38 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:38 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:38 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:38 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:39 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: wlP4p1s0: Bus clie>
Nov 27 16:50:39 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:39 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:39 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:40 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:40 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:40 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:40 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:41 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:41 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:44 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:44 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Flushed all caches.
Nov 27 16:50:48 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Using degraded fea>
Nov 27 16:50:59 matthias-ThinkPad-T14s-Gen-6 systemd-resolved[960]: Clock change detec>

matthias@matthias-ThinkPad-T14s-Gen-6:~/fluxibri_core$ sudo wg show
sudo wg showconf wg0 | sed 's/^PrivateKey.*/PrivateKey = [REDACTED]/'
sudo sysctl net.ipv4.ip_forward
sudo iptables -t nat -L -n -v  # oder: sudo nft list ruleset -a
ip route
dig google.com @1.1.1.1 -4
dig @192.168.1.13 google.com -4
Unable to access interface: No such device
net.ipv4.ip_forward = 1
Chain PREROUTING (policy ACCEPT 46 packets, 6336 bytes)
 pkts bytes target     prot opt in     out     source               destination         
    4   400 DOCKER     all  --  *      *       0.0.0.0/0            0.0.0.0/0            ADDRTYPE match dst-type LOCAL

Chain INPUT (policy ACCEPT 0 packets, 0 bytes)
 pkts bytes target     prot opt in     out     source               destination         

Chain OUTPUT (policy ACCEPT 738 packets, 56257 bytes)
 pkts bytes target     prot opt in     out     source               destination         
    0     0 DOCKER     all  --  *      *       0.0.0.0/0           !127.0.0.0/8          ADDRTYPE match dst-type LOCAL

Chain POSTROUTING (policy ACCEPT 811 packets, 64448 bytes)
 pkts bytes target     prot opt in     out     source               destination         
    0     0 MASQUERADE  all  --  *      !docker0  172.17.0.0/16        0.0.0.0/0           
    0     0 MASQUERADE  all  --  *      !br-cad79f3e6fd3  10.80.0.0/24         0.0.0.0/0           
    0     0 MASQUERADE  all  --  *      !br-efeef087015b  10.80.1.0/24         0.0.0.0/0           
  811 64448 ts-postrouting  all  --  *      *       0.0.0.0/0            0.0.0.0/0           

Chain DOCKER (2 references)
 pkts bytes target     prot opt in     out     source               destination         
    0     0 RETURN     all  --  docker0 *       0.0.0.0/0            0.0.0.0/0           
    0     0 RETURN     all  --  br-cad79f3e6fd3 *       0.0.0.0/0            0.0.0.0/0           
    0     0 RETURN     all  --  br-efeef087015b *       0.0.0.0/0            0.0.0.0/0           
    0     0 DNAT       tcp  --  !docker0 *       0.0.0.0/0            0.0.0.0/0            tcp dpt:5000 to:172.17.0.2:5000
    0     0 DNAT       tcp  --  !br-efeef087015b *       0.0.0.0/0            0.0.0.0/0            tcp dpt:6379 to:10.80.1.7:6379
    0     0 DNAT       tcp  --  !br-efeef087015b *       0.0.0.0/0            0.0.0.0/0            tcp dpt:8125 to:10.80.1.10:8125
    0     0 DNAT       tcp  --  !br-efeef087015b *       0.0.0.0/0            0.0.0.0/0            tcp dpt:9001 to:10.80.1.11:9001
    0     0 DNAT       tcp  --  !br-efeef087015b *       0.0.0.0/0            0.0.0.0/0            tcp dpt:9000 to:10.80.1.2:9000
    0     0 DNAT       tcp  --  !br-efeef087015b *       0.0.0.0/0            0.0.0.0/0            tcp dpt:8100 to:10.80.1.6:8100

Chain ts-postrouting (1 references)
 pkts bytes target     prot opt in     out     source               destination         
    0     0 MASQUERADE  all  --  *      *       0.0.0.0/0            0.0.0.0/0            mark match 0x40000/0xff0000
default via 172.20.10.1 dev wlP4p1s0 proto dhcp src 172.20.10.12 metric 600 
10.80.0.0/24 dev br-cad79f3e6fd3 proto kernel scope link src 10.80.0.1 linkdown 
10.80.1.0/24 dev br-efeef087015b proto kernel scope link src 10.80.1.1 
172.17.0.0/16 dev docker0 proto kernel scope link src 172.17.0.1 
172.20.10.0/28 dev wlP4p1s0 proto kernel scope link src 172.20.10.12 metric 600 

; <<>> DiG 9.20.11-1ubuntu2.1-Ubuntu <<>> google.com @1.1.1.1 -4
;; global options: +cmd
;; Got answer:
;; ->>HEADER<<- opcode: QUERY, status: NOERROR, id: 20251
;; flags: qr rd ra; QUERY: 1, ANSWER: 1, AUTHORITY: 0, ADDITIONAL: 1

;; OPT PSEUDOSECTION:
; EDNS: version: 0, flags:; udp: 1232
;; QUESTION SECTION:
;google.com.                    IN      A

;; ANSWER SECTION:
google.com.             183     IN      A       142.250.185.142

;; Query time: 577 msec
;; SERVER: 1.1.1.1#53(1.1.1.1) (UDP)
;; WHEN: Thu Nov 27 16:58:01 CET 2025
;; MSG SIZE  rcvd: 55




























;; communications error to 192.168.1.13#53: timed out





















































































^Cmatthias@matthias-ThinkPad-T14s-Gen-6:~/fluxibri_core# 1) Konfiguration prüfen/anlegen (falls noch nicht da)a)
sudo ls -l /etc/wireguard
sudo nano /etc/wireguard/wg0.conf   # PrivateKey/Peer eintragen, DNS auf erreichbare Server setzen (z.B. 1.1.1.1, 8.8.8.8)

# Minimalbeispiel:
# [Interface]
# Address = 10.6.0.2/32          # an dein Setup anpassen
# PrivateKey = <DEIN_KEY>
# DNS = 1.1.1.1, 8.8.8.8
# [Peer]
# PublicKey = <SERVER_KEY>
# AllowedIPs = 0.0.0.0/0, ::/0    # oder nur interne Netze, falls Split-Tunnel gewünscht
# Endpoint = <SERVER_IP>:51820
# PersistentKeepalive = 25

# 2) Service aktivieren und starten
sudo systemctl enable --now wg-quick@wg0

# 3) Status + Routen kontrollieren
sudo wg show
ip addr show dev wg0
ip route show table main | grep wg0
resolvectl status | sed -n '1,25p'
total 12
-rw------- 1 root root 415 Nov 27 12:07 fluxibri-wg.conf
-rw------- 1 root root 254 Nov 25 15:51 wg-test.conf
-rw------- 1 root root 257 Nov 21 12:22 wg0.conf
Created symlink '/etc/systemd/system/multi-user.target.wants/wg-quick@wg0.service' → '/usr/lib/systemd/system/wg-quick@.service'.
interface: wg0
  public key: mxonpLyvz3sABaAyw/tKctu02v8+80TEsN0rCqC1PEI=
  private key: (hidden)
  listening port: 49210

peer: FH85XMad+qaaWVkvBTYP+EO46nkk+sK5aoxhJH2mb1g=
  endpoint: 84.61.171.194:51820
  allowed ips: 192.168.3.0/24, 192.168.1.0/24
65: wg0: <POINTOPOINT,NOARP,UP,LOWER_UP> mtu 1420 qdisc noqueue state UNKNOWN group default qlen 1000
    link/none 
    inet 192.168.3.3/32 scope global wg0
       valid_lft forever preferred_lft forever
192.168.1.0/24 dev wg0 scope link 
192.168.3.0/24 dev wg0 scope link 
Global
         Protocols: -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
  resolv.conf mode: stub

Link 2 (wlP4p1s0)
    Current Scopes: DNS
         Protocols: +DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
Current DNS Server: 172.20.10.1
       DNS Servers: 172.20.10.1 fe80::44da:30ff:fe09:6264
     Default Route: yes

Link 3 (tailscale0)
    Current Scopes: DNS
         Protocols: -DefaultRoute -LLMNR -mDNS -DNSOverTLS DNSSEC=no/unsupported
Current DNS Server: 100.100.100.100
       DNS Servers: 100.100.100.100
        DNS Domain: tailfa97be.ts.net ~0.e.1.a.c.5.1.1.a.7.d.f.ip6.arpa
                    ~100.100.in-addr.arpa ~101.100.in-addr.arpa
                    ~102.100.in-addr.arpa ~103.100.in-addr.arpa
                    ~104.100.in-addr.arpa ~105.100.in-addr.arpa
                    ~106.100.in-addr.arpa ~107.100.in-addr.arpa
                    ~108.100.in-addr.arpa ~109.100.in-addr.arpa
                    ~110.100.in-addr.arpa ~111.100.in-addr.arpa
                    ~112.100.in-addr.arpa ~113.100.in-addr.arpa
                    ~114.100.in-addr.arpa ~115.100.in-addr.arpa
matthias@matthias-ThinkPad-T14s-Gen-6:~/fluxibri_core$ sudo install -d -m 700 /etc/wireguard
sudo test -f /etc/wireguard/wg0.conf && sudo cp /etc/wireguard/wg0.conf /etc/wireguard/wg0.conf.bak.$(date +%Y%m%d%H%M)

sudo tee /etc/wireguard/wg0.conf >/dev/null <<'EOF'
[Interface]
PrivateKey = EER9IS3b/mX/t4SKPnVe3WDBXb5a787go6+RHJYGiWw=
Address    = 192.168.3.3/32
DNS        = 1.1.1.1, 8.8.8.8     # öffentlich, erreichbar

[Peer]
PublicKey  = FH85XMad+qaaWVkvBTYP+EO46nkk+sK5aoxhJH2mb1g=
AllowedIPs = 192.168.3.0/24, 192.168.1.0/24, 1.1.1.1/32, 8.8.8.8/32
Endpoint   = fluxibri.ddns.net:51820
PersistentKeepalive = 25
EOF

sudo systemctl enable --now wg-quick@wg0
sudo wg show
interface: wg0
  public key: mxonpLyvz3sABaAyw/tKctu02v8+80TEsN0rCqC1PEI=
  private key: (hidden)
  listening port: 49210

peer: FH85XMad+qaaWVkvBTYP+EO46nkk+sK5aoxhJH2mb1g=
  endpoint: 84.61.171.194:51820
  allowed ips: 192.168.3.0/24, 192.168.1.0/24
matthias@matthias-ThinkPad-T14s-Gen-6:~/fluxibri_core$ ping -c3 192.168.3.1      # interner DNS erreichbar?
dig google.com            # Namensauflösung über Stub (127.0.0.53)
dig @1.1.1.1 google.com -4
PING 192.168.3.1 (192.168.3.1) 56(84) bytes of data.

--- 192.168.3.1 ping statistics ---
3 packets transmitted, 0 received, 100% packet loss, time 2071ms

;; communications error to 127.0.0.53#53: timed out
;; communications error to 127.0.0.53#53: timed out
;; communications error to 127.0.0.53#53: timed out

; <<>> DiG 9.20.11-1ubuntu2.1-Ubuntu <<>> google.com
;; global options: +cmd
;; no servers could be reached

; <<>> DiG 9.20.11-1ubuntu2.1-Ubuntu <<>> @1.1.1.1 google.com -4
; (1 server found)
;; global options: +cmd
;; Got answer:
;; ->>HEADER<<- opcode: QUERY, status: NOERROR, id: 1847
;; flags: qr rd ra; QUERY: 1, ANSWER: 1, AUTHORITY: 0, ADDITIONAL: 1

;; OPT PSEUDOSECTION:
; EDNS: version: 0, flags:; udp: 1232
;; QUESTION SECTION:
;google.com.                    IN      A

;; ANSWER SECTION:
google.com.             249     IN      A       142.250.186.78

;; Query time: 62 msec
;; SERVER: 1.1.1.1#53(1.1.1.1) (UDP)
;; WHEN: Thu Nov 27 17:02:36 CET 2025
;; MSG SIZE  rcvd: 55

matthias@matthias-ThinkPad-T14s-Gen-6:~/fluxibri_core$ sudo systemctl enable --now wg-quick@wg0
sudo wg show
interface: wg0
  public key: mxonpLyvz3sABaAyw/tKctu02v8+80TEsN0rCqC1PEI=
  private key: (hidden)
  listening port: 49210

peer: FH85XMad+qaaWVkvBTYP+EO46nkk+sK5aoxhJH2mb1g=
  endpoint: 84.61.171.194:51820
  allowed ips: 192.168.3.0/24, 192.168.1.0/24
  transfer: 0 B received, 2.17 KiB sent
matthias@matthias-ThinkPad-T14s-Gen-6:~/fluxibri_core$ sudo systemctl disable --now wg-
quick@wg0
Removed '/etc/systemd/system/multi-user.target.wants/wg-quick@wg0.service'.
matthias@matthias-ThinkPad-T14s-Gen-6:~/fluxibri_core$ # 1) Backup der bisherigen Konfig (falls vorhanden)
sudo test -f /etc/wireguard/wg0.conf && sudo cp /etc/wireguard/wg0.conf /etc/wireguard/wg0.conf.bak.$(date +%Y%m%d%H%M)

# 2) Neueste Datei aus Downloads übernehmen
sudo install -m 600 ~/Downloads/WireGuard-Fluxibri-SplitTunnel.conf /etc/wireguard/wg0.conf

# 3) Dienst neu starten
sudo systemctl restart wg-quick@wg0

# 4) Status prüfen
sudo wg show
ip route show table main | grep wg0

# 5) Funktionstest
ping -c3 192.168.3.1        # Server-IP
ping -c3 192.168.1.13       # Ziel im Heimnetz
dig google.com              # DNS über dein normales WLAN
dig @1.1.1.1 google.com -4  # externer DNS-Fallback
interface: wg0
  public key: R5zq+jzevP2vHa9TShPPqT1/nqI/fGRXfRN2IAoaGSY=
  private key: (hidden)
  listening port: 44890

peer: FH85XMad+qaaWVkvBTYP+EO46nkk+sK5aoxhJH2mb1g=
  endpoint: 84.61.171.194:51820
  allowed ips: 192.168.1.0/24, 192.168.3.0/24
  transfer: 0 B received, 148 B sent
  persistent keepalive: every 25 seconds
192.168.1.0/24 dev wg0 scope link 
192.168.3.0/24 dev wg0 scope link 
PING 192.168.3.1 (192.168.3.1) 56(84) bytes of data.
64 bytes from 192.168.3.1: icmp_seq=1 ttl=64 time=235 ms
64 bytes from 192.168.3.1: icmp_seq=2 ttl=64 time=32.6 ms
64 bytes from 192.168.3.1: icmp_seq=3 ttl=64 time=42.6 ms

--- 192.168.3.1 ping statistics ---
3 packets transmitted, 3 received, 0% packet loss, time 2004ms
rtt min/avg/max/mdev = 32.605/103.267/234.607/92.960 ms
PING 192.168.1.13 (192.168.1.13) 56(84) bytes of data.
From 192.168.3.1 icmp_seq=1 Destination Host Unreachable
From 192.168.3.1 icmp_seq=2 Destination Host Unreachable
From 192.168.3.1 icmp_seq=3 Destination Host Unreachable

--- 192.168.1.13 ping statistics ---
3 packets transmitted, 0 received, +3 errors, 100% packet loss, time 2084ms
pipe 3

; <<>> DiG 9.20.11-1ubuntu2.1-Ubuntu <<>> google.com
;; global options: +cmd
;; Got answer:
;; ->>HEADER<<- opcode: QUERY, status: NOERROR, id: 19275
;; flags: qr rd ra; QUERY: 1, ANSWER: 1, AUTHORITY: 0, ADDITIONAL: 1

;; OPT PSEUDOSECTION:
; EDNS: version: 0, flags:; udp: 65494
;; QUESTION SECTION:
;google.com.                    IN      A

;; ANSWER SECTION:
google.com.             252     IN      A       142.251.37.14

;; Query time: 23 msec
;; SERVER: 127.0.0.53#53(127.0.0.53) (UDP)
;; WHEN: Thu Nov 27 17:11:20 CET 2025
;; MSG SIZE  rcvd: 55


; <<>> DiG 9.20.11-1ubuntu2.1-Ubuntu <<>> @1.1.1.1 google.com -4
; (1 server found)
;; global options: +cmd
;; Got answer:
;; ->>HEADER<<- opcode: QUERY, status: NOERROR, id: 55484
;; flags: qr rd ra; QUERY: 1, ANSWER: 1, AUTHORITY: 0, ADDITIONAL: 1

;; OPT PSEUDOSECTION:
; EDNS: version: 0, flags:; udp: 1232
;; QUESTION SECTION:
;google.com.                    IN      A

;; ANSWER SECTION:
google.com.             102     IN      A       142.250.186.78

;; Query time: 51 msec
;; SERVER: 1.1.1.1#53(1.1.1.1) (UDP)
;; WHEN: Thu Nov 27 17:11:21 CET 2025
;; MSG SIZE  rcvd: 55

matthias@matthias-ThinkPad-T14s-Gen-6:~/fluxibri_core$ sudo systemctl restart wg-quick@wg0
sudo wg show

# Erreichbarkeit testen
ping -c4 192.168.3.1      # WG-Server
ping -c4 192.168.1.12     # neuer Zielhost
arp -n | grep 192.168.1.12 || sudo ip neigh show dev wg0 | grep 192.168.1.12

# Falls kein Ping: Route/Handshake prüfen
ip route show table main | grep wg0
sudo wg show | grep -A3 transfer

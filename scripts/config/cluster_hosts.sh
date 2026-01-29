# Fluxibri Cluster Hosts Configuration
# Single Source of Truth for Shell and Python Scripts (via sourcing or parsing)
#
# Schema: "role|hostname|ip|username"
# Use this as the canonical source for ops scripts.

HOSTS_CONFIG=(
    "Control Plane|raspillm8850|192.168.1.12|codeai"
    "GPU Worker|codeaijetson-desktop|192.168.1.15|codeaijetson"
    "GPU Worker|codeai-worker-amd64|192.168.1.37|codeai"
    "Inference Worker|codeai-fluxibriserver|192.168.1.16|codeai"
    "Inference Worker|pi-worker-1|192.168.1.219|codeai"
    "Inference Worker|codeai|192.168.1.240|codeai"
    "Inference Worker|codeai-esprimo-q958|192.168.1.157|codeai"
    "Hybrid Workstation|codeai-thinkpad-t14s-gen-6|192.168.1.237|codeai"
)

# Export essential IPs for other scripts
export CONTROL_PLANE_IP="192.168.1.12"
export INGRESS_IP="192.168.1.37" # Worker Node IP (Control Plane blocks port 80)

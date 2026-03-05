FROM ubuntu:24.04

# Install required packages
RUN apt-get update && apt-get install -y \
    openssh-client \
    curl \
    jq \
    && rm -rf /var/lib/apt/lists/*

# Install kubectl
RUN curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl" && \
    chmod +x kubectl && \
    mv kubectl /usr/local/bin/

# Create SSH directory
RUN mkdir -p /root/.ssh && chmod 700 /root/.ssh

# Scripts are provided via ConfigMap or inline commands in k8s manifests
# COPY scripts/ops/update-system-packages.sh /scripts/
# COPY scripts/ops/harmonize-cluster-packages.sh /scripts/
# COPY scripts/ops/cluster-health-check.sh /scripts/

# RUN chmod +x /scripts/*.sh

# Set working directory
WORKDIR /scripts

# Default command
CMD ["/bin/bash"]

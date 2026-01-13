FROM python:3.13-slim

WORKDIR /app

# Minimal energy_manager shim used for smoke tests
COPY infra/docker/energy_manager_dummy/energy_manager_dummy.py /usr/local/bin/energy_manager
RUN chmod +x /usr/local/bin/energy_manager

ENV PYTHONUNBUFFERED=1 \
    ENERGY_MANAGER_GRPC_PORT=9101

EXPOSE 9101

ENTRYPOINT ["/usr/local/bin/energy_manager"]

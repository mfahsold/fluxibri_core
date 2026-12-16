FROM debian:sid-slim@sha256:221cb1673dc474811ff69c5d40750ad1c7043b45df553072709a58328b6a156e AS runtime
ARG BLENDER_PACKAGE=5.2.3+dfsg-1+b1
RUN apt-get update \
 && apt-get install -y --no-install-recommends blender=${BLENDER_PACKAGE} python3 python3-numpy python3-pil ca-certificates curl \
 && rm -rf /var/lib/apt/lists/*
RUN curl --fail --silent --show-error --location \
      https://files.pythonhosted.org/packages/74/8e/ac034ef41d03aa992cf9b286f10e8a8ae91d88905c74193373da178b658b/sand3d-1.7.0-py3-none-any.whl \
      --output /tmp/sand3d.whl \
 && printf '%s  %s\n' '8e903ad1f79d5db13f98e3baa5ee8884e41b2d2c3b7aa4532c80cf72f6c9c8f1' '/tmp/sand3d.whl' | sha256sum --check \
 && python3 -m zipfile -e /tmp/sand3d.whl /opt/sand3d \
 && rm /tmp/sand3d.whl

FROM runtime
COPY --chmod=0444 entry.py blender_job.py protocol.py /opt/fluxibri/
RUN chmod 0555 /opt/fluxibri
ENV HOME=/tmp LANG=C.UTF-8 PYTHONDONTWRITEBYTECODE=1
USER 65532:65532
WORKDIR /tmp
ENTRYPOINT ["/usr/bin/python3", "-Es", "/opt/fluxibri/entry.py"]

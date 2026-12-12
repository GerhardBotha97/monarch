# Lab-only Strix CLI image.
#
# This container is intentionally allowed to talk to the host Docker socket so
# Strix can create its sandbox containers. Do not use it in the default Monarch
# control-plane deployment.
FROM docker:cli AS dockercli

FROM python:3.13-slim

ENV PYTHONUNBUFFERED=1 \
    PIP_NO_CACHE_DIR=1 \
    PIP_DISABLE_PIP_VERSION_CHECK=1

COPY --from=dockercli /usr/local/bin/docker /usr/local/bin/docker
RUN docker --version

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates git curl \
    && rm -rf /var/lib/apt/lists/*

RUN pip install "strix-agent==1.8.0"

WORKDIR /runs
ENTRYPOINT ["strix"]

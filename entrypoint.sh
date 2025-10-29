#!/bin/bash

set -e

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Starting TEE Verifier Tester in Nitro Enclave"

if [ -f /root/.env ]; then
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] Loading environment variables from .env"
    export $(grep -v '^#' /root/.env | xargs)
else
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] ERROR: No .env file found"
    exit 1
fi

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Starting main application (using native vsock)"
/root/tee-verifier-tester

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Application exited with code $?"

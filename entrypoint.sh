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

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Starting vsock proxy"

socat -d TCP-LISTEN:8000,fork,reuseaddr,bind=127.0.0.1 VSOCK-CONNECT:3:8000 &

sleep 2

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Starting main application"
/root/tee-verifier-tester

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Application exited with code $?"

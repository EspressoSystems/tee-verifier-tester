#!/bin/bash

set -e

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Starting TEE Verifier Tester in Nitro Enclave"

# Mount NFS from host
LOG_DIR="/opt/logs"
mkdir -p "${LOG_DIR}"

LOG_FILE="${LOG_DIR}/tee-verifier-tester.log"

# Load environment variables from .env file if it exists
if [ -f .env ]; then
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] Loading environment variables from .env"
    export $(grep -v '^#' .env | xargs)
else
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] ERROR: No .env file found"
    exit 1
fi

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Starting vsock proxy"
socat -b65536 TCP-LISTEN:2049,bind=127.0.0.1,fork,reuseaddr,keepalive VSOCK-CONNECT:3:8004,keepalive,rcvbuf-late=16384,sndbuf-late=16384 >/dev/null 2>&1 &

sleep 2

mount -t nfs4 "127.0.0.1:${LOG_DIR}" "${LOG_DIR}"

sleep 2

# Redirect all output to log file
exec > >(tee -a "${LOG_FILE}") 2>&1

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Starting main application"
./tee-verifier-tester

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Application exited with code $?"

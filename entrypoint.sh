#!/bin/bash

set -e

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Starting TEE Verifier Tester in Nitro Enclave"

HOST_LOG_DIR="/opt/logs"
ENCLAVE_LOG_DIR="/opt/logs"
mkdir -p "${ENCLAVE_LOG_DIR}"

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

if mount -t nfs4 "127.0.0.1:${HOST_LOG_DIR}" "${ENCLAVE_LOG_DIR}" 2>&1; then
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] NFS mounted: ${HOST_LOG_DIR} -> ${ENCLAVE_LOG_DIR}"
else
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] WARNING: NFS mount failed"
fi

sleep 2

LOG_FILE="${ENCLAVE_LOG_DIR}/tee-verifier-tester.log"

exec > >(tee -a "${LOG_FILE}") 2>&1

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Starting main application"
./tee-verifier-tester

echo "[$(date '+%Y-%m-%d %H:%M:%S')] Application exited with code $?"

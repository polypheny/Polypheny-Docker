#!/bin/bash
set -e

VERSION="17-debian"
OFFICIAL_OWNER="polypheny"

usage() {
    echo "Usage (Build Only): $0"
    echo "Usage (Build & Push Local):  $0 --local <registry-address>:<port>"
    echo "Usage (Build & Push Docker): $0 --dockerhub"
    echo ""
    echo "  --local       Builds and pushes to the local registry passed as additional argument"
    echo "  --dockerhub   Builds and pushes to the official Docker Hub org ($OFFICIAL_OWNER)"
    exit 1
}

# Check if arguments were provided. None => "Build Only" mode.
PUSH_ENABLED=false
MODE=""

if [ "$#" -gt 0 ]; then
    PUSH_ENABLED=true
    MODE=$1

    if [ "$MODE" == "--local" ]; then
        if [ "$#" -ne 2 ]; then
            echo "Error: --local requires a registry address."
            echo "Usage: $0 --local <local-address>:<port>"
            exit 1
        fi
        LOCAL_REGISTRY=$2
        REMOTE_PREFIX="${LOCAL_REGISTRY}/${OFFICIAL_OWNER}"
        echo "Mode: Build & Push to Local Registry ($LOCAL_REGISTRY)"

    elif [ "$MODE" == "--dockerhub" ]; then
        if [ "$#" -ne 1 ]; then
            echo "Error: --dockerhub does not take additional arguments."
            usage
        fi
        REMOTE_PREFIX="${OFFICIAL_OWNER}"
        echo "Mode: Build & Push to Docker Hub ($OFFICIAL_OWNER)"

    else
        usage
    fi
else
    echo "Mode: Local Image Creation Only (No Push)"
fi

#
# Compilation
#
#
echo "1/4: Building polypheny/postgres:17-debian..."
docker build -t polypheny/postgres:17-debian -f Dockerfile.base .

echo "2/4: Building polypheny/postgres-pgvector:17-debian..."
docker build -t polypheny/postgres-pgvector:17-debian -f Dockerfile.pgvector .

echo "3/4: Building polypheny/postgres-postgis:17-debian..."
docker build -t polypheny/postgres-postgis:17-debian -f Dockerfile.postgis .

echo "4/4: Building polypheny/postgres-pgvector-postgis:17-debian..."
docker build -t polypheny/postgres-pgvector-postgis:17-debian -f Dockerfile.full .

echo "All local images compiled successfully."
echo ""

# 
# Tagging and Pushing (Only runs if a flag was passed)
#
#
if [ "$PUSH_ENABLED" = true ]; then

    if [ "$MODE" == "--local" ]; then
        echo "Tagging images for local registry..."
        docker tag polypheny/postgres:${VERSION}          ${REMOTE_PREFIX}/postgres:${VERSION}
        docker tag polypheny/postgres-pgvector:${VERSION} ${REMOTE_PREFIX}/postgres-pgvector:${VERSION}
        docker tag polypheny/postgres-postgis:${VERSION}  ${REMOTE_PREFIX}/postgres-postgis:${VERSION}
        docker tag polypheny/postgres-pgvector-postgis:${VERSION} ${REMOTE_PREFIX}/postgres-pgvector-postgis:${VERSION}

        echo "Pushing to local registry..."
        docker push ${REMOTE_PREFIX}/postgres:${VERSION}
        docker push ${REMOTE_PREFIX}/postgres-pgvector:${VERSION}
        docker push ${REMOTE_PREFIX}/postgres-postgis:${VERSION}
        docker push ${REMOTE_PREFIX}/postgres-pgvector-postgis:${VERSION}

        echo "Successfully pushed to local repository."

    elif [ "$MODE" == "--dockerhub" ]; then
        echo "Verifying Docker Hub authentication context..."
        echo "Pushing official images to '$OFFICIAL_OWNER' registry..."
        
        docker push polypheny/postgres:${VERSION}
        docker push polypheny/postgres-pgvector:${VERSION}
        docker push polypheny/postgres-postgis:${VERSION}
        docker push polypheny/postgres-pgvector-postgis:${VERSION}

        echo "Successfully pushed to docker.io"
    fi
else
    echo "Skipping push stage. Build complete."
fi

echo "All tasks finished."
docker images | grep polypheny

#!/bin/bash

set -e

wrapper=""
if [[ "${RESTARTABLE}" == "yes" ]]; then
    wrapper="run-one-constantly"
fi

exec /usr/local/bin/start.sh ${wrapper} jupyter server ${NOTEBOOK_ARGS} "$@"
#!/usr/bin/env bash

docker build -f Dockerfile-mongo -t polypheny/mongo .
docker image push polypheny/mongo

docker build -f Dockerfile-neo -t polypheny/neo .
docker image push polypheny/neo

docker build -f Dockerfile-monet -t polypheny/monet .
docker image push polypheny/monet

docker build -f Dockerfile-postgres -t polypheny/postgres .
docker image push polypheny/postgres

docker build -f Dockerfile-certs -t polypheny/polypheny-connector .
docker image push polypheny/polypheny-connector .

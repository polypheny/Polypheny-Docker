# Original Dockerfile: https://github.com/nginxinc/docker-nginx/blob/b0e153a1b644ca8b2bd378b14913fff316e07cf2/stable/alpine/Dockerfile
FROM nginx:1.23.2-alpine
LABEL MAINTAINER="David Lengweiler <david.lengweiler@unibas.ch>"
RUN apk add --no-cache openssl

COPY resources/create-certs.sh /script/create-certs.sh
COPY resources/nginx-cert.conf /etc/nginx/nginx.conf
COPY resources/entrypoint.sh /docker-entrypoint.d/30_entrypoint.sh

COPY resources/create-config.sh /script/create-config.sh


RUN chmod +x /script/create-config.sh /script/create-certs.sh /docker-entrypoint.d/30_entrypoint.sh

RUN /script/create-config.sh

ENV CREATE_CERTS_WITH_PW="topsecretSecret123" \
    CERTS_DIR=/data/certs \
    CERT_HOSTNAME="localhost" \
    CERT_EXPIRATION_DAYS="365" \
    CA_EXPIRATION_DAYS="900"

ENV POLYPHENY_HOME="/"

HEALTHCHECK --start-period=1s \
            --interval=5s \
            --timeout=5s \
            --retries=12 \
            CMD nc -vz localhost 443 || exit 1

USER root
RUN apk update
RUN apk add eudev
RUN apk add openjdk17-jre

COPY polypheny.jar /polypheny.jar

EXPOSE 8080 8082 8081 443

# set the startup command to execute the jar
# CMD ["java", "-jar", "/demo.jar"]

# Adapted from https://github.com/jupyter/docker-stacks

FROM jupyter/docker-stacks-foundation

COPY --chown=${NB_UID}:${NB_GID} requirements.txt /tmp/
USER 0
RUN apt update &&\
    apt install -y gcc python3-dev

RUN pip install --no-cache-dir --requirement /tmp/requirements.txt &&\
    rm -rf /tmp/requirements.txt &&\
    fix-permissions "${CONDA_DIR}" &&\
    fix-permissions "/home/${NB_USER}"

ENV JUPYTER_PORT=8888
EXPOSE $JUPYTER_PORT


# Configure container startup
CMD ["start-notebook.sh"]

# Copy local files as late as possible to avoid cache busting
COPY start-notebook.sh /usr/local/bin/
COPY jupyter_server_config.py /etc/jupyter/

USER ${NB_UID}

RUN mv "/home/${NB_USER}/work" "/home/${NB_USER}/notebooks" &&\
    fix-permissions "/home/${NB_USER}"

WORKDIR "${HOME}"
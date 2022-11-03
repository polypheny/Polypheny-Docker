mkdir -p /.polypheny/config

cat > /.polypheny/config/polypheny.conf << EOF
"runtime/webuiServerPort"=$UI_PORT
"docker/useDockerNetwork"=true
EOF

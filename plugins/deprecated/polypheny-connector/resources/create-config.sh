mkdir -p /.polypheny/config

echo "Create config folder"

cat > /.polypheny/config/polypheny.conf << EOF
"docker/useDockerNetwork"=true
EOF

mkdir -p "$POLYPHENY_HOME/.polypheny/config"

echo $POLYPHENY_HOME/.polypheny/config

cat > $POLYPHENY_HOME/.polypheny/config/polypheny.conf << EOF
"runtime/webuiServerPort"=$UI_PORT
EOF

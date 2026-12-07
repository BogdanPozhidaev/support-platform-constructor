#!/usr/bin/env bash
set -euo pipefail

temp_dir="$(mktemp -d /tmp/support-ingress.XXXXXXXX)"
case "$temp_dir" in
  /tmp/support-ingress.*) ;;
  *) exit 1 ;;
esac
test_name="support-ingress-smoke-${temp_dir##*/}"
cleanup() {
  docker rm -f "$test_name" >/dev/null 2>&1 || true
  rm -f -- "$temp_dir/tls.crt" "$temp_dir/tls.key"
  rmdir -- "$temp_dir"
}
trap cleanup EXIT

openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=127.0.0.1 \
  -addext subjectAltName=IP:127.0.0.1 -keyout "$temp_dir/tls.key" \
  -out "$temp_dir/tls.crt" >/dev/null 2>&1
# Only this temporary synthetic certificate is shared with the test container.
chmod 755 "$temp_dir"
chmod 644 "$temp_dir/tls.key"
docker run --detach --name "$test_name" --read-only --cap-drop ALL \
  --security-opt no-new-privileges -p 127.0.0.1::8443 \
  --mount "type=bind,source=$temp_dir,target=/run/tls,readonly" \
  -e INGRESS_LISTEN_ADDR=:8443 -e INGRESS_WEB_ROOT=/app/web \
  -e INGRESS_CERT_FILE=/run/tls/tls.crt -e INGRESS_KEY_FILE=/run/tls/tls.key \
  --entrypoint /app/ingress support-platform-preproduction:local >/dev/null

published="$(docker port "$test_name" 8443/tcp)"
for attempt in 1 2 3 4 5; do
  if headers="$(curl --noproxy '*' --silent --fail --cacert "$temp_dir/tls.crt" -D - -o /dev/null "https://$published/p/smoke/tickets")"; then
    break
  fi
  if [[ "$attempt" = 5 ]]; then
    exit 1
  fi
  sleep 1
done
case "$headers" in
  *"frame-ancestors 'none'"*) ;;
  *) exit 1 ;;
esac
[[ "$(docker exec "$test_name" id -u)" = 65532 ]]
printf '%s\n' 'HTTPS ingress image serves the SPA with CSP as UID 65532.'

#!/bin/sh
# Se ejecuta al arrancar el contenedor (lo llama el entrypoint de la imagen de
# nginx). Genera dos archivos que dependen de variables de entorno:
#   - security-headers.conf: cabeceras de seguridad y CSP. La CSP permite los
#     scripts en línea por hash (calculados al compilar) y, según
#     CAPTCHA_PROVIDER, los dominios del proveedor de captcha.
#   - real-ip.conf: proxies de los que se acepta X-Forwarded-For (REAL_IP_FROM).
set -eu

OUT=/etc/nginx/runtime
HASHES=$(cat /etc/nginx/csp-hashes.txt)

case "${CAPTCHA_PROVIDER:-none}" in
  turnstile)
    SCRIPT_EXTRA=" https://challenges.cloudflare.com"
    CONNECT_EXTRA=""
    FRAME_SRC="https://challenges.cloudflare.com"
    ;;
  recaptcha)
    SCRIPT_EXTRA=" https://www.google.com https://www.gstatic.com"
    CONNECT_EXTRA=" https://www.google.com"
    FRAME_SRC="https://www.google.com"
    ;;
  none)
    SCRIPT_EXTRA=""
    CONNECT_EXTRA=""
    FRAME_SRC="'none'"
    ;;
  *)
    echo "CAPTCHA_PROVIDER inválido: ${CAPTCHA_PROVIDER} (none, turnstile o recaptcha)" >&2
    exit 1
    ;;
esac

CSP="default-src 'self'; script-src 'self' ${HASHES}${SCRIPT_EXTRA}; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'${CONNECT_EXTRA}; frame-src ${FRAME_SRC}; object-src 'none'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"

cat > "$OUT/security-headers.conf" <<CONF
add_header Strict-Transport-Security "max-age=31536000; includeSubDomains" always;
add_header X-Content-Type-Options "nosniff" always;
add_header X-Frame-Options "DENY" always;
add_header Referrer-Policy "strict-origin-when-cross-origin" always;
add_header Permissions-Policy "camera=(), microphone=(), geolocation=()" always;
add_header Content-Security-Policy "${CSP}" always;
CONF

# Solo IPs o rangos CIDR: cualquier otro carácter podría inyectar directivas
# en la configuración de nginx.
: > "$OUT/real-ip.conf"
for ip in ${REAL_IP_FROM:-}; do
  if ! echo "$ip" | grep -Eq '^[0-9A-Fa-f.:]+(/[0-9]{1,3})?$'; then
    echo "REAL_IP_FROM inválido: $ip" >&2
    exit 1
  fi
  echo "set_real_ip_from $ip;" >> "$OUT/real-ip.conf"
done
if [ -s "$OUT/real-ip.conf" ]; then
  echo "real_ip_header X-Forwarded-For;" >> "$OUT/real-ip.conf"
  echo "real_ip_recursive on;" >> "$OUT/real-ip.conf"
fi

# Reverse proxy

Set `BASE_URL` to the public address and `SECURE_COOKIES=true` behind HTTPS — browsers only share where you are (the "where am I" button) over HTTPS. See [deploy/reverse-proxy/Caddyfile](../deploy/reverse-proxy/Caddyfile). Map files are uploaded in one request: if your proxy limits request bodies, allow `MAX_BODY_BYTES` (64 MB by default). `/api/*` is reachable for Homepage widgets, Shortcuts and linked apps; they send their own bearer token.

# 09 — Installation Guide

Target: **Ubuntu 22.04/24.04, Debian 12, Rocky/Alma 9, Alpine** (x86_64 /
arm64). Needs `curl`, `openssl`, `systemd` (systemd is optional but
recommended).

## One-line install

```bash
sudo bash -c "$(curl -fsSL https://example.com/install.sh)"
# or, with a versioned binary:
sudo VERSION=v0.1.0 bash -c "$(curl -fsSL https://example.com/install.sh)"
```

What it does:
1. Detects the distro/package manager.
2. Installs `git`, `nginx`, Docker + compose plugin when missing.
3. Creates user `aetherdeploy`, adds to the `docker` group.
4. Installs the binary to `/usr/local/bin`.
5. Generates `/etc/aetherdeploy/config.yml` with a random JWT secret.
6. Creates the shared `aetherdeploy` docker network.
7. Installs and starts `aetherdeploy.service`.
8. Polls `http://127.0.0.1:8080/api/health` until healthy.

Flags: `--skip-systemd`, `--force` (regenerate config/binary),
`--binary-url https://…`.

## Manual install

```bash
# 1. build (or download) the binary — needs Go 1.22+
make build                      # produces bin/aetherdeploy (static)
# 2. copy assets
sudo install -m 0755 bin/aetherdeploy /usr/local/bin/
sudo mkdir -p /etc/aetherdeploy
sudo cp deploy/aetherdeploy.example.yml /etc/aetherdeploy/config.yml
sudo $EDITOR /etc/aetherdeploy/config.yml     # set passwords + secret
# 3. system user + dirs
sudo useradd --system -m -d /var/lib/aetherdeploy -s /usr/sbin/nologin aetherdeploy
sudo usermod -aG docker aetherdeploy
sudo mkdir -p /var/lib/aetherdeploy/{mirrors,nginx,webroot,work}
sudo chown -R aetherdeploy:aetherdeploy /var/lib/aetherdeploy
# 4. systemd
sudo install -m 0644 deploy/systemd/aetherdeploy.service /etc/systemd/system/
sudo systemctl daemon-reload && sudo systemctl enable --now aetherdeploy
# 5. wire nginx to include generated vhosts
echo 'include /etc/aetherdeploy/nginx/*.conf;' >> /etc/nginx/nginx.conf
sudo systemctl reload nginx
```

## First boot

```bash
export AETHER_ADMIN_PASSWORD='your-strong-password'   # or set in config
sudo systemctl restart aetherdeploy
curl http://127.0.0.1:8080/api/health        # → {"status":"ok",…}
```

Open `http://<vm>:8080`, sign in as `admin`, then:

1. **Projects → New project** — name, repo URL, branch, deployment type.
2. Copy the webhook URL + secret from the project page.
3. In GitHub: repo → Settings → Webhooks → Add webhook.
   - Payload URL: `http(s)://<vm>/api/webhooks/github/<project-id>`
   - Content type: `application/json`
   - Secret: the project secret
   - Events: *Just the push event*
4. Press **Deploy now** to smoke-test.

## Verification

```bash
systemctl status aetherdeploy            # active (running)
curl -s http://127.0.0.1:8080/api/health
docker network ls | grep aetherdeploy    # shared network exists
```

## Uninstall

```bash
sudo systemctl disable --now aetherdeploy
sudo rm /etc/systemd/system/aetherdeploy.service
sudo rm /usr/local/bin/aetherdeploy
sudo rm -rf /var/lib/aetherdeploy /etc/aetherdeploy
sudo userdel aetherdeploy
```

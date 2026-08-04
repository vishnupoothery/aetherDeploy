#!/usr/bin/env bash
#
# AetherDeploy — run INSIDE a Linux VM to set up a full local instance from
# the repository checkout. Installs system deps, builds the binary, creates
# the system user + config with generated secrets, and enables the systemd
# service. Docker, nginx and git are installed automatically.
#
# Usage (from the repo root, as root or with sudo):
#   sudo bash deploy/setup.sh
#   sudo bash deploy/setup.sh --admin-password s3cret --port 8080
#   sudo bash deploy/setup.sh --skip-build --binary-bin ./aetherdeploy
#   sudo AETHER_ADMIN_PASSWORD=s3cret bash deploy/setup.sh
#
# Steps:
#   1. Install git / nginx / docker (+ compose plugin) / curl / openssl
#   2. Obtain the binary: existing ./aetherdeploy or bin/aetherdeploy,
#      build it with Go (official tarball from go.dev if the distro's Go
#      is too old) + Node.js (NodeSource on Debian/RedHat, apk otherwise),
#      or --binary-url download
#   3. Create the 'aetherdeploy' system user and data directories
#   4. Write /etc/aetherdeploy/config.yml with generated random secrets
#   5. Install the hardened systemd unit and start the service
#   6. Create the shared docker network and wire nginx includes
#   7. Verify /api/health and print a summary with next steps

set -euo pipefail

BIN_DIR="/usr/local/bin"
BIN_NAME="aetherdeploy"
DATA_DIR="/var/lib/aetherdeploy"
CONFIG_DIR="/etc/aetherdeploy"
CONFIG_FILE="${CONFIG_DIR}/config.yml"
SVC_USER="aetherdeploy"
PORT="${PORT:-8080}"
ADMIN_PASSWORD="${AETHER_ADMIN_PASSWORD:-}"

log()  { printf '\033[1;34m[aetherdeploy]\033[0m %s\n' "$*"; }
info() { printf '\033[1;32m[aetherdeploy]\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31m[aetherdeploy]\033[0m ERROR: %s\n' "$*" >&2; exit 1; }

# ---------- argument parsing ----------
BUILD_BIN=""
BINARY_URL=""
INSTALL_GO=1
while [[ $# -gt 0 ]]; do
  case "$1" in
    --binary-url)       BINARY_URL="$2"; shift 2 ;;
    --binary)           BUILD_BIN="$2"; shift 2 ;;
    --skip-go-install)  INSTALL_GO=0; shift ;;
    --admin-password)   ADMIN_PASSWORD="$2"; shift 2 ;;
    --port)             PORT="$2"; shift 2 ;;
    --data-dir)         DATA_DIR="$2"; shift 2 ;;
    --config-dir)       CONFIG_DIR="$2"; CONFIG_FILE="${CONFIG_DIR}/config.yml"; shift 2 ;;
    --skip-systemd)     SKIP_SYSTEMD=1; shift ;;
    --force)            FORCE=1; shift ;;
    -h|--help)          sed -n '2,36p' "$0"; exit 0 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
done

# ---------- sanity ----------
[[ $EUID -eq 0 ]] || fail "run as root (sudo bash deploy/setup.sh)"
command -v bash >/dev/null 2>&1 || fail "bash is required"

# ---------- package manager ----------
detect_pkg() {
  if   command -v apt-get >/dev/null 2>&1; then echo apt
  elif command -v dnf      >/dev/null 2>&1; then echo dnf
  elif command -v yum      >/dev/null 2>&1; then echo yum
  elif command -v apk      >/dev/null 2>&1; then echo apk
  else echo unknown; fi
}
PKG=$(detect_pkg)

install_pkg() {
  case "$PKG" in
    apt) DEBIAN_FRONTEND=noninteractive apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "$@" ;;
    dnf|yum) "$PKG" install -y -q "$@" ;;
    apk) apk add --no-cache "$@" ;;
    *) fail "unsupported package manager — install git nginx docker curl openssl manually, then re-run" ;;
  esac
}

ensure_cmd() {
  local cmd="$1"; shift
  if ! command -v "$cmd" >/dev/null 2>&1; then
    log "installing $cmd ($*)"
    install_pkg "$@"
  fi
}

log "package manager: $PKG"
ensure_cmd curl curl
ensure_cmd openssl openssl
ensure_cmd git git
ensure_cmd nginx nginx
ensure_cmd tar gzip tar

if ! command -v docker >/dev/null 2>&1; then
  log "installing Docker via official convenience script"
  curl -fsSL https://get.docker.com | sh || fail "docker install failed (install manually, then re-run)"
fi
if ! docker compose version >/dev/null 2>&1; then
  log "installing docker compose plugin"
  case "$PKG" in
    apt) install_pkg docker-compose-plugin || true ;;
    dnf) install_pkg docker-compose-plugin || true ;;
  esac
fi
docker compose version >/dev/null 2>&1 || log "docker compose plugin missing — compose deploys will fail; install it manually"
systemctl enable --now docker nginx 2>/dev/null || true

# ---------- toolchains (used only when building from source) ----------
# GO_VERSION  env  — Go release to fetch from go.dev (default: 1.26.5)
# NODE_MAJOR  env  — Node major for NodeSource installs (default: 20)

version_ge() {  # version_ge <have> <want> → 0 if have >= want
  local have="$1" want="$2"
  [[ -z "$have" || -z "$want" ]] && return 1
  [[ "$(printf '%s\n%s' "$have" "$want" | sort -V | head -1)" == "$want" ]]
}

ensure_go() {
  local want="${GO_VERSION:-1.26.5}"
  if command -v go >/dev/null 2>&1; then
    local have
    have=$(go version | sed -E 's/.*go([0-9]+(\.[0-9]+)*).*/\1/')
    if version_ge "$have" "$want"; then
      log "go $have found (>= $want)"
      return 0
    fi
    log "go $have too old (project requires $want)"
  else
    log "go not found"
  fi
  [[ "$INSTALL_GO" == "1" ]] || fail "need Go >= $want — install it, or pass --binary-url"
  local arch
  case "$(uname -m)" in
    x86_64|amd64) arch="amd64" ;;
    aarch64|arm64) arch="arm64" ;;
    *) fail "unsupported arch $(uname -m) for Go toolchain" ;;
  esac
  log "downloading go$want.linux-$arch from go.dev"
  curl -fsSL "https://go.dev/dl/go${want}.linux-${arch}.tar.gz" -o /tmp/aether-go.tgz \
    || fail "failed to download Go $want (set GO_VERSION to a released version)"
  rm -rf /usr/local/go
  tar -C /usr/local -xzf /tmp/aether-go.tgz
  ln -sf /usr/local/go/bin/go /usr/local/bin/go
  ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt
  rm -f /tmp/aether-go.tgz
  log "installed go $want"
}

ensure_node() {
  if command -v node >/dev/null 2>&1; then
    local have major
    have=$(node --version | tr -d 'v')
    major="${have%%.*}"
    if (( major >= 18 )); then
      log "node $have found"
      command -v npm >/dev/null 2>&1 || fail "npm missing — install npm or pass --binary-url"
      return 0
    fi
    log "node $have too old (need >= 18)"
  else
    log "node not found"
  fi
  local major="${NODE_MAJOR:-20}"
  case "$PKG" in
    apt)
      log "installing Node.js $major via NodeSource"
      curl -fsSL "https://deb.nodesource.com/setup_${major}.x" | bash -
      install_pkg nodejs
      ;;
    dnf|yum)
      log "installing Node.js $major via NodeSource"
      curl -fsSL "https://rpm.nodesource.com/setup_${major}.x" | bash -
      "$PKG" install -y -q nodejs
      ;;
    apk) install_pkg nodejs npm ;;
    *) fail "install Node >= 18 manually, or pass --binary-url" ;;
  esac
  command -v node >/dev/null 2>&1 || fail "Node install failed — install it manually or pass --binary-url"
  log "installed $(node --version)"
}

# ---------- obtain the binary ----------
mkdir -p bin
if [[ -n "$BINARY_URL" ]]; then
  log "downloading binary from $BINARY_URL"
  curl -fsSL "$BINARY_URL" -o "bin/${BIN_NAME}"
elif [[ -f "$BIN_DIR/${BIN_NAME}" && -z "${FORCE:-}" ]]; then
  log "using existing $BIN_DIR/$BIN_NAME"
elif [[ -n "$BUILD_BIN" ]]; then
  log "copying provided binary: $BUILD_BIN"
  install -m 0755 "$BUILD_BIN" "bin/${BIN_NAME}"
elif [[ -f "bin/${BIN_NAME}" ]]; then
  log "using existing build: bin/$BIN_NAME"
else
  log "no binary found — building from source"
  ensure_go
  ensure_node
  if [[ ! -d frontend/node_modules ]]; then
    log "building frontend (npm ci)"
    (cd frontend && npm ci --no-audit --no-fund)
  fi
  log "building binary"
  make build >/dev/null || { (cd frontend && npm ci --no-audit --no-fund) && make build >/dev/null; }
fi
install -m 0755 bin/"$BIN_NAME" "$BIN_DIR/$BIN_NAME"
log "installed $BIN_DIR/$BIN_NAME"

# ---------- system user ----------
if ! id "$SVC_USER" >/dev/null 2>&1; then
  log "creating system user '$SVC_USER'"
  useradd --system --home "$DATA_DIR" --shell /usr/sbin/nologin "$SVC_USER"
fi
usermod -aG docker "$SVC_USER" 2>/dev/null || true

# ---------- data / config dirs ----------
mkdir -p "$DATA_DIR" "$CONFIG_DIR" \
  "$DATA_DIR/mirrors" "$DATA_DIR/work" "$DATA_DIR/webroot" "$CONFIG_DIR/nginx"
chown -R "$SVC_USER:$SVC_USER" "$DATA_DIR"

# ---------- config ----------
if [[ ! -f "$CONFIG_FILE" || -n "${FORCE:-}" ]]; then
  if [[ -z "$ADMIN_PASSWORD" ]]; then
    ADMIN_PASSWORD=$(head -c 16 /dev/urandom | od -An -tx1 | tr -d ' \n')
    GENERATED_PW=1
  fi
  JWT_SECRET=$(head -c 64 /dev/urandom | od -An -tx1 | tr -d ' \n')
  log "writing config to $CONFIG_FILE"
  cat > "$CONFIG_FILE" <<EOF
# AetherDeployment configuration — generated by deploy/setup.sh
server:
  host: 0.0.0.0
  port: $PORT
  data_dir: $DATA_DIR

auth:
  admin_username: admin
  admin_password: "$ADMIN_PASSWORD"
  jwt_secret: $JWT_SECRET
  jwt_expiry: 24h

queue:
  workers: 2
  job_timeout: 30m
  retry_backoff: 5s
  max_retries: 3

git:
  mirror_dir: $DATA_DIR/mirrors
  clone_depth: 50
  user_email: aetherdeploy@localhost
  user_name: AetherDeploy
  timeout: 30m

nginx:
  enabled: true
  config_dir: $CONFIG_DIR/nginx
  reload_cmd: "systemctl reload nginx"
  test_cmd: "nginx -t"
  web_root: $DATA_DIR/webroot
  default_upstream_port: 8080

docker:
  socket: unix:///var/run/docker.sock
  compose_path: docker
  network_name: aetherdeploy
EOF
  # make nginx pick up our vhosts
  if [[ -f /etc/nginx/nginx.conf ]]; then
    grep -q "aetherdeploy/nginx" /etc/nginx/nginx.conf \
      || printf '\ninclude %s/nginx/*.conf;\n' "$CONFIG_DIR" >> /etc/nginx/nginx.conf
  fi
  chown root:"$SVC_USER" "$CONFIG_DIR"
  chmod 640 "$CONFIG_FILE"
else
  log "config already exists at $CONFIG_FILE (use --force to regenerate)"
fi

# ---------- shared docker network ----------
docker network inspect aetherdeploy >/dev/null 2>&1 || {
  log "creating shared docker network 'aetherdeploy'"
  docker network create aetherdeploy || true
}

# ---------- systemd ----------
if [[ -z "${SKIP_SYSTEMD:-}" ]] && command -v systemctl >/dev/null 2>&1; then
  SRC_UNIT="${PWD}/deploy/systemd/aetherdeploy.service"
  if [[ -f "$SRC_UNIT" ]]; then
    log "installing bundled systemd unit"
    install -m 0644 "$SRC_UNIT" /etc/systemd/system/aetherdeploy.service
  else
    log "using bundled unit template"  # fallback to inline (same as install.sh)
    cat > /etc/systemd/system/aetherdeploy.service <<UNIT
[Unit]
Description=AetherDeploy deployment platform
After=docker.service nginx.service network-online.target
Wants=network-online.target

[Service]
Type=simple
User=$SVC_USER
Group=$SVC_USER
ExecStart=$BIN_DIR/$BIN_NAME serve --config $CONFIG_FILE
Restart=on-failure
RestartSec=5
Environment=HOME=$DATA_DIR

[Install]
WantedBy=multi-user.target
UNIT
  fi
  systemctl daemon-reload
  systemctl enable aetherdeploy
  systemctl restart aetherdeploy
  log "started aetherdeploy.service"
else
  SKIP_SYSTEMD=1
fi

# ---------- verify ----------
log "verifying health endpoint"
for _ in $(seq 1 15); do
  if command -v systemctl >/dev/null 2>&1; then
    systemctl is-active --quiet aetherdeploy && break
  fi
  sleep 2
done
if curl -fsS "http://127.0.0.1:${PORT}/api/health" >/dev/null 2>&1; then
  info "AetherDeployment is UP at http://<vm>:${PORT}"
  info "login: admin / $ADMIN_PASSWORD${GENERATED_PW+ (generated — change it)}${ADMIN_PASSWORD:+}"
else
  fail "health check failed — inspect: journalctl -u aetherdeploy -n 50"
fi

# ---------- summary ----------
info "--------------------------------------------------------------"
info " VM ${HOSTNAME} — AetherDeploy is ready"
info "   web UI     http://<vm-ip>:${PORT}"
info "   login      admin : ${ADMIN_PASSWORD}${GENERATED_PW:+ (generated — change it after first login)}"
info ""
info " port forwarding from host (choose one):"
info "   ssh -L ${PORT}:127.0.0.1:${PORT} user@<vm-ip>      # ssh tunnel"
info "   # VM network settings: forward host ${PORT} -> VM ${PORT}"
info ""
info " GitHub webhook payload:"
info "   URL    http://<vm-ip>:${PORT}/api/webhooks/github/<project-id>"
info "   secret shown on the project page (regenerate anytime)"
info ""
info " no public IP? expose the UI with:"
info "   cloudflared tunnel --url http://127.0.0.1:${PORT}"
info "-----------------------------------------------------------------"
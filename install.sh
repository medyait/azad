#!/usr/bin/env bash
# Azad — MedyaIT · designed by Saeed
# azad installer — Ubuntu/Debian/CentOS/Alma/Rocky (systemd), amd64 + arm64.
#
#   bash <(curl -Ls https://raw.githubusercontent.com/medyait/azad/main/install.sh)
#   CF_TOKEN=xxxx bash install.sh --domain panel.example.com   (domain behind Cloudflare proxy)
#   bash install.sh --domain panel.example.com --email me@example.com --bot-token 123:ABC --admin-ids 111,222
#   bash install.sh --restore /tmp/azad-backup.db.gz        # new server from a backup
#   bash install.sh --update                                    # upgrade in place (auto-backup + rollback)
#   bash install.sh --node-panel https://panel.example.com:2053/path --node-token TOKEN   # a node, not a panel
#   bash install.sh --remove-node                              # take the node off this server again
set -Eeuo pipefail

REPO="${AZAD_REPO:-medyait/azad}"
INSTALL_DIR=/usr/local/azad
DATA_DIR=/etc/azad
SERVICE=azad
# Public keys that may sign a release (the same as internal/release/release.pub). Empty: checksum only.
RELEASE_KEYS=""

VERSION=latest XRAY_VERSION=v26.12.22 DOMAIN="" SUB_DOMAIN="" EMAIL="" PORT="" SUB_PORT="" SUB_PATH="" USERNAME="" PASSWORD=""
BOT_TOKEN="" ADMIN_IDS="" RESTORE="" UPDATE=0 NO_SSL=0 CF_TOKEN="${CF_TOKEN:-}"
NODE_PANEL="" NODE_TOKEN="" NODE_INSECURE=0 REMOVE_NODE=0

red()  { printf '\033[31m%s\033[0m\n' "$*" >&2; }
cyn()  { printf '\033[36m%s\033[0m\n' "$*"; }
mag()  { printf '\033[35m%s\033[0m\n' "$*"; }
blu()  { printf '\033[34m%s\033[0m\n' "$*"; }
ask() { local color=$1; shift; printf '%b' "$color"; read -r -p "$*" REPLY; printf '\033[0m'; }
ask_secret() { printf '\033[35m'; read -r -s -p "$*" REPLY; printf '\033[0m\n'; }
grn()  { printf '\033[32m%s\033[0m\n' "$*"; }
ylw()  { printf '\033[33m%s\033[0m\n' "$*"; }
die()  { red "ERROR: $*"; exit 1; }

usage() { sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//'; cat <<'U'

Options:
  --version TAG        panel release tag (default: latest)
  --xray-version TAG   Xray-core tag, or "latest" (default: v26.12.22, the release this version of Azad was tested with)
  --domain NAME        domain for the panel (enables Let's Encrypt SSL; DNS must already point here)
  --email ADDR         e-mail for Let's Encrypt
  --port N             admin panel port (default: 2053)
  --sub-domain D       a separate domain for subscriptions, links and the Telegram mini app, with its own certificate;
                       the panel's domain then never appears in anything a customer sees
  --sub-port N         public subscription port (default: 2083)
  --sub-path PATH      public subscription path (default: /sub)
  --username/--password   admin credentials (prompted on interactive install)
  --bot-token T        Telegram bot token        --admin-ids A,B   Telegram admin numeric IDs
  --restore FILE       restore database from a backup (.db.gz) after installing
  --cf-token T         Cloudflare API token (Zone:DNS:Edit): issue the certificate by DNS validation,
                       so the domain can stay behind Cloudflare's proxy (orange cloud). Env CF_TOKEN works too.
  --no-ssl             skip certificate issuing
  --update             upgrade binaries only, keep data/config (auto rollback on failure)
  --node-panel URL     install this server as a NODE of an existing panel (no panel, bot or database here);
  --node-token T       URL and token come from the panel's Nodes page. Run the same command again to update.
  --node-insecure      allow an http:// panel URL (only on a network you trust)
  --remove-node        stop and delete the node on this server (service, files, token). Refused on a panel server.

  Run with no options at a keyboard and the installer asks whether this server is the panel or a node.
U
}

while [ $# -gt 0 ]; do
  case "$1" in
    --version) VERSION=$2; shift 2;;      --xray-version) XRAY_VERSION=$2; shift 2;;
    --domain) DOMAIN=$2; shift 2;;        --sub-domain) SUB_DOMAIN=$2; shift 2;; --email) EMAIL=$2; shift 2;;
    --port) PORT=$2; shift 2;;            --sub-port) SUB_PORT=$2; shift 2;; --sub-path) SUB_PATH=$2; shift 2;;
    --username) USERNAME=$2; shift 2;;
    --password) PASSWORD=$2; shift 2;;    --bot-token) BOT_TOKEN=$2; shift 2;;
    --admin-ids) ADMIN_IDS=$2; shift 2;;  --restore) RESTORE=$2; shift 2;;
    --cf-token) CF_TOKEN=$2; shift 2;;    --no-ssl) NO_SSL=1; shift;;           --update) UPDATE=1; shift;;
    --node-panel) NODE_PANEL=$2; shift 2;; --node-token) NODE_TOKEN=$2; shift 2;; --node-insecure) NODE_INSECURE=1; shift;;
    --remove-node) REMOVE_NODE=1; shift;;
    -h|--help) usage; exit 0;;
    *) die "unknown option: $1 (try --help)";;
  esac
done

[ "$(id -u)" -eq 0 ] || die "run as root (sudo -i)"
command -v systemctl >/dev/null || die "systemd is required"

# >>> remove-node
# A panel server keeps its database in $DATA_DIR and shares $INSTALL_DIR with nothing else, so it is refused: the
# node's files and the panel's would be the same files.
remove_node() {
  local nd=${NODE_DIR:-/etc/azad-node} unit=${NODE_UNIT:-/etc/systemd/system/azad-node.service}
  [ ! -f "$DATA_DIR/azad.db" ] || die "this server runs a panel; --remove-node is only for node servers"
  [ -d "$nd" ] || [ -f "$unit" ] || die "there is no Azad node on this server; nothing was removed"
  systemctl disable --now azad-node >/dev/null 2>&1 || true
  rm -f "$unit"
  systemctl daemon-reload || true
  rm -rf "$INSTALL_DIR" "$INSTALL_DIR.bak" "$nd"
  grn "✔ the node is removed from this server. Delete it on the panel's Nodes page too, and close its inbound ports."
}
if [ "$REMOVE_NODE" -eq 1 ]; then
  [ -z "$NODE_PANEL$NODE_TOKEN" ] && [ "$UPDATE" -eq 0 ] || die "--remove-node cannot be combined with install options"
  remove_node
  exit 0
fi
# <<< remove-node
[ -z "$RESTORE" ] || [ -f "$RESTORE" ] || die "backup file not found: $RESTORE"
[ -z "$PORT" ] || { [[ "$PORT" =~ ^[0-9]+$ ]] && [ "$PORT" -ge 1 ] && [ "$PORT" -le 65535 ]; } || die "invalid --port"
[ -z "$SUB_PORT" ] || { [[ "$SUB_PORT" =~ ^[0-9]+$ ]] && [ "$SUB_PORT" -ge 1 ] && [ "$SUB_PORT" -le 65535 ]; } || die "invalid --sub-port"
[ -z "$PORT" ] || [ -z "$SUB_PORT" ] || [ "$PORT" != "$SUB_PORT" ] || die "panel and subscription ports must be different"
[ -z "$SUB_DOMAIN" ] || { [[ "$SUB_DOMAIN" =~ ^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)+$ ]] && [[ "$SUB_DOMAIN" =~ [A-Za-z] ]]; } || die "invalid --sub-domain: use a domain name such as sub.example.com"
[ -z "$PASSWORD" ] || [ "${#PASSWORD}" -ge 8 ] || die "--password must be at least 8 characters"
if [ -n "$NODE_PANEL$NODE_TOKEN" ]; then
  [ -n "$NODE_PANEL" ] && [ -n "$NODE_TOKEN" ] || die "--node-panel and --node-token go together"
  [[ "$NODE_PANEL" =~ ^https?://[A-Za-z0-9._:/-]+$ ]] || die "invalid --node-panel"
  [[ "$NODE_PANEL" == https://* ]] || [ "$NODE_INSECURE" -eq 1 ] || die "--node-panel must start with https:// (the token and the Reality keys travel over it); --node-insecure allows http on a network you trust"
  [[ "$NODE_TOKEN" =~ ^[A-Za-z0-9]{32,}$ ]] || die "invalid --node-token"
  [ -z "$RESTORE$DOMAIN$BOT_TOKEN" ] || die "panel options cannot be combined with --node-panel"
fi

# >>> panel-or-node
# Asked only when a person is at the keyboard and nothing on the command line already decided it. A server
# that already runs a panel is never asked (that is an update). A piped install (curl ... | bash) has no
# keyboard and installs a panel, as before; use --node-panel and --node-token for a node there.
choose_mode() {
  local old_panel="" old_tok="" nd=/etc/azad-node
  if [ -f "$nd/node.env" ]; then
    old_panel=$(sed -n 's/^AZAD_NODE_PANEL=//p' "$nd/node.env" | head -1)
    old_tok=$(sed -n 's/^AZAD_NODE_TOKEN=//p' "$nd/node.env" | head -1)
  fi
  echo
  cyn "What do you want to install on this server?"
  echo "  1) Panel - the main server: panel, Telegram bot and the customer database"
  echo "  2) Node  - an extra server that only runs Xray for a panel you already have"
  local def=1 ans
  [ -z "$old_panel" ] || { def=2; ylw "     (this server is already a node of $old_panel)"; }
  while :; do
    ask '\033[36m' "Choose 1 or 2 [$def]: "
    ans=$(printf '%s' "${REPLY:-$def}" | tr '[:upper:]' '[:lower:]')
    case "$ans" in 1|panel) return 0;; 2|node) break;; *) ylw "Type 1 for a panel or 2 for a node.";; esac
  done
  echo
  ylw "Open the panel's Nodes page, add this server there, and copy its address and token from the command it shows."
  while :; do
    ask '\033[36m' "Panel address (like https://panel.example.com:2053/abc123)${old_panel:+ [$old_panel]}: "
    NODE_PANEL=${REPLY:-$old_panel}
    [[ "$NODE_PANEL" =~ ^https?://[A-Za-z0-9._:/-]+$ ]] && break
    ylw "That is not a panel address. Copy the part after --node-panel."
  done
  if [[ "$NODE_PANEL" != https://* ]]; then
    ylw "This address is plain http: the token and the Reality keys would travel unencrypted. Only do this on a network you trust."
    ask '\033[33m' "Type yes to continue: "
    [ "$REPLY" = yes ] || die "cancelled"
    NODE_INSECURE=1
  fi
  while :; do
    ask_secret "Node token${old_tok:+ (Enter keeps the saved one)}: "
    NODE_TOKEN=${REPLY:-$old_tok}
    [[ "$NODE_TOKEN" =~ ^[A-Za-z0-9]{32,}$ ]] && break
    ylw "That is not a node token. Copy the part after --node-token (letters and digits only)."
  done
  if [ "$VERSION" = latest ]; then
    ask '\033[34m' "Release to install [latest] (use the same version as the panel; the Nodes page shows it): "
    if [ -n "$REPLY" ]; then
      case "$REPLY" in [0-9]*) REPLY=v$REPLY;; esac
      [[ "$REPLY" =~ ^[A-Za-z0-9._-]+$ ]] || die "invalid release"
      VERSION=$REPLY
    fi
  fi
}
if [ -t 0 ] && [ "$UPDATE" -eq 0 ] && [ "$NO_SSL" -eq 0 ] && [ ! -f "$DATA_DIR/azad.db" ] &&
   [ -z "$NODE_PANEL$NODE_TOKEN$RESTORE$DOMAIN$SUB_DOMAIN$EMAIL$BOT_TOKEN$ADMIN_IDS$USERNAME$PASSWORD$CF_TOKEN$PORT$SUB_PORT$SUB_PATH" ]; then
  choose_mode
fi
# <<< panel-or-node

# ---- system detection ----
case "$(uname -m)" in
  x86_64|amd64)  ARCH=amd64; XRAY_ASSET=Xray-linux-64;;
  aarch64|arm64) ARCH=arm64; XRAY_ASSET=Xray-linux-arm64-v8a;;
  *) die "unsupported CPU architecture: $(uname -m)";;
esac

install_deps() {
  if command -v apt-get >/dev/null; then
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -y >/dev/null
    apt-get install -y curl tar unzip socat ca-certificates openssl cron jq >/dev/null
    apt-get install -y wireguard-tools >/dev/null 2>&1 || true
  elif command -v dnf >/dev/null; then
    dnf install -y curl tar unzip socat ca-certificates openssl cronie jq >/dev/null
    dnf install -y wireguard-tools >/dev/null 2>&1 || true
  elif command -v yum >/dev/null; then
    yum install -y curl tar unzip socat ca-certificates openssl cronie jq >/dev/null
    yum install -y wireguard-tools >/dev/null 2>&1 || true
  else
    die "unsupported package manager (need apt, dnf or yum)"
  fi
}


install_wgcf() {
  local asset api digest tmp
  asset="wgcf_2.3.1_linux_${ARCH}"
  api=$(curl -fsSL --max-time 20 https://api.github.com/repos/ViRb3/wgcf/releases/tags/v2.3.1 2>/dev/null) || return 1
  digest=$(printf '%s' "$api" | jq -r --arg n "$asset" '.assets[] | select(.name==$n) | .digest // empty' | head -1)
  [[ "$digest" =~ ^sha256:[0-9a-fA-F]{64}$ ]] || return 1
  tmp=$(mktemp)
  if ! curl -fL --retry 2 -sS -o "$tmp" "https://github.com/ViRb3/wgcf/releases/download/v2.3.1/$asset"; then rm -f "$tmp"; return 1; fi
  if ! printf '%s  %s\n' "${digest#sha256:}" "$tmp" | sha256sum -c - >/dev/null; then rm -f "$tmp"; return 1; fi
  install -m 0755 "$tmp" "$INSTALL_DIR/bin/wgcf"
  rm -f "$tmp"
  grn "    wgcf 2.3.1 installed (SHA-256 verified)"
}


# Resolve "latest" through the redirect (the REST API is rate-limited per IP: bad for many servers).
latest_tag() {
  curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$1/releases/latest" | sed 's#.*/tag/##'
}

dl() { curl -fL --retry 3 --retry-delay 2 -sS -o "$2" "$1"; }

# >>> release-signature
# verify_release TAG SUMS SIG: the checksum list must be signed by one of RELEASE_KEYS. With openssl 3 it is
# checked here; an older openssl cannot, so an already installed azad does it. Returns 1 for a bad signature and
# 2 when this server has nothing that could check it (a first install with an old openssl).
verify_release() {
  local tag=$1 sums=$2 sig=$3 dir line help
  help=$(openssl pkeyutl -help 2>&1 || true)
  dir=$(mktemp -d)
  if [[ "$help" == *-rawin* ]]; then
    { printf 'azad-release %s\n' "$tag"; cat "$sums"; } > "$dir/msg"
    for line in $RELEASE_KEYS; do
      printf -- '-----BEGIN PUBLIC KEY-----\n%s\n-----END PUBLIC KEY-----\n' "$line" > "$dir/pub.pem"
      if openssl pkeyutl -verify -rawin -pubin -inkey "$dir/pub.pem" -in "$dir/msg" -sigfile "$sig" >/dev/null 2>&1; then
        rm -rf "$dir"; return 0
      fi
    done
  elif [ ! -x "$INSTALL_DIR/azad" ]; then
    rm -rf "$dir"; return 2
  elif "$INSTALL_DIR/azad" verify-release -tag "$tag" -sums "$sums" -sig "$sig" >/dev/null 2>&1; then
    rm -rf "$dir"; return 0
  fi
  rm -rf "$dir"; return 1
}
# <<< release-signature

rand_port() {
  local p
  for _ in $(seq 1 50); do
    p=$(( (RANDOM % 40000) + 20000 ))
    if ! grep -q ":$p\$" <<<"$(ss -ltn 2>/dev/null | awk '{print $4}')"; then echo "$p"; return; fi
  done
  echo 2053
}

rand_str() { LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c "$1" || true; }

public_ip() {
  local ip s
  for s in https://api.ipify.org https://ifconfig.me https://icanhazip.com; do
    ip=$(curl -4fsS --max-time 6 "$s" 2>/dev/null | tr -d '[:space:]') || true
    if [[ "$ip" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then echo "$ip"; return; fi
  done
}

TMP=$(mktemp -d); trap 'rm -rf "$TMP"' EXIT

grn "  ▲  Azad"
echo "     Internet is everyone's right"
echo "     MedyaIT · designed by Saeed · www.medyait.com"
echo
echo "==> Installing dependencies"
install_deps

EXISTING=0; [ ! -f "$DATA_DIR/azad.db" ] || EXISTING=1

# ---- upgrade bookkeeping: keep the previous install for rollback ----
FRESH=1
if [ -x "$INSTALL_DIR/azad" ]; then
  FRESH=0
  if [ "$UPDATE" -eq 1 ] && [ -f "$DATA_DIR/azad.db" ]; then
    echo "==> Backing up database before update"
    mkdir -p "$DATA_DIR/backups"
    AZAD_BACKUP_PASS="" AZAD_DIR=$DATA_DIR "$INSTALL_DIR/azad" backup -o "$DATA_DIR/backups/pre-update-$(date +%Y%m%d-%H%M%S).db.gz" >/dev/null || ylw "pre-update backup failed (continuing)"
  fi
  rm -rf "$INSTALL_DIR.bak"; cp -a "$INSTALL_DIR" "$INSTALL_DIR.bak"
fi
[ "$UPDATE" -eq 0 ] || [ "$FRESH" -eq 0 ] || die "--update: no existing installation found"

# ---- download + verify panel ----
[ "$VERSION" = latest ] || [[ "$VERSION" =~ ^[A-Za-z0-9._-]+$ ]] || die "invalid --version"
[ "$VERSION" != latest ] || VERSION=$(latest_tag "$REPO")
[ -n "$VERSION" ] || die "could not determine the latest release of $REPO (is there a published release?)"
echo "==> Downloading azad $VERSION ($ARCH)"
ASSET="azad_linux_${ARCH}.tar.gz"
BASE_URL="https://github.com/$REPO/releases/download/$VERSION"
dl "$BASE_URL/$ASSET" "$TMP/$ASSET"
dl "$BASE_URL/checksums.txt" "$TMP/checksums.txt"
if [ -n "$RELEASE_KEYS" ]; then
  if [ "${AZAD_SKIP_SIGNATURE:-}" = 1 ]; then
    ylw "    signature NOT checked (AZAD_SKIP_SIGNATURE=1)"
  else
    dl "$BASE_URL/checksums.txt.sig" "$TMP/checksums.txt.sig" || die "release $VERSION has no signature; nothing was changed"
    sig_rc=0; verify_release "$VERSION" "$TMP/checksums.txt" "$TMP/checksums.txt.sig" || sig_rc=$?
    case $sig_rc in
      0) echo "    signature OK";;
      # A first install already trusts this script itself; an update never gets here, azad is there to check.
      2) ylw "    this openssl is too old to check the signature (OpenSSL 3 is needed); only the checksum is checked for this first install";;
      *) die "the signature of release $VERSION could not be verified; nothing was changed";;
    esac
  fi
fi
( cd "$TMP" && grep " $ASSET\$" checksums.txt | sha256sum -c - >/dev/null ) || die "checksum mismatch for $ASSET — aborting"
echo "    checksum OK"

# ---- download + verify Xray-core ----
[ "$XRAY_VERSION" != latest ] || XRAY_VERSION=$(latest_tag XTLS/Xray-core)
[ -n "$XRAY_VERSION" ] || die "could not determine the latest Xray-core release"
echo "==> Downloading Xray-core $XRAY_VERSION"
XURL="https://github.com/XTLS/Xray-core/releases/download/$XRAY_VERSION/$XRAY_ASSET.zip"
dl "$XURL" "$TMP/xray.zip"
dl "$XURL.dgst" "$TMP/xray.dgst"
WANT=$(awk -F'= ' '/^SHA2-256/ {print $2}' "$TMP/xray.dgst" | tr -d '[:space:]')
GOT=$(sha256sum "$TMP/xray.zip" | awk '{print $1}')
[ -n "$WANT" ] && [ "$WANT" = "$GOT" ] || die "Xray checksum mismatch — aborting"
echo "    checksum OK"

# ---- a node is only the agent and Xray, run by its own service; nothing of the panel is installed ----
if [ -n "$NODE_PANEL" ]; then
  [ ! -f "$DATA_DIR/azad.db" ] || die "this server already runs a panel; install nodes on other servers"
  ND=/etc/azad-node
  systemctl stop azad-node 2>/dev/null || true
  mkdir -p "$INSTALL_DIR/bin" "$ND"; chmod 700 "$ND"
  tar -xzf "$TMP/$ASSET" -C "$INSTALL_DIR"
  unzip -oq "$TMP/xray.zip" -d "$INSTALL_DIR/bin"
  chmod 755 "$INSTALL_DIR/azad" "$INSTALL_DIR/bin/xray"
  echo "$REPO" > "$INSTALL_DIR/repo"
  ( umask 077
    { printf 'AZAD_NODE_PANEL=%s\nAZAD_NODE_TOKEN=%s\n' "$NODE_PANEL" "$NODE_TOKEN"
      [ "$NODE_INSECURE" -eq 0 ] || printf 'AZAD_NODE_INSECURE=1\n'; } > "$ND/node.env" )
  cat > /etc/systemd/system/azad-node.service <<'UNIT'
[Unit]
Description=azad node (serves inbounds for a panel)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
Environment=AZAD_DIR=/etc/azad-node
Environment=XRAY_BIN=/usr/local/azad/bin/xray
EnvironmentFile=/etc/azad-node/node.env
ExecStart=/usr/local/azad/azad node
Restart=always
RestartSec=3
LimitNOFILE=1048576
NoNewPrivileges=true
ProtectSystem=full
# /usr/local/azad is writable so the panel can update this node (Nodes page → Update)
ReadWritePaths=/etc/azad-node /usr/local/azad

[Install]
WantedBy=multi-user.target
UNIT
  systemctl daemon-reload
  systemctl enable azad-node >/dev/null 2>&1
  systemctl restart azad-node
  sleep 3
  systemctl is-active --quiet azad-node || { journalctl -u azad-node -n 30 --no-pager; die "the node service failed to start"; }
  grn "✔ azad node $VERSION is running and talks to $NODE_PANEL"
  ylw "Open each inbound port you create for this node in this server's firewall / security group (the panel cannot do that)."
  ylw "Logs: journalctl -u azad-node -f"
  exit 0
fi

# ---- install files ----
systemctl stop "$SERVICE" 2>/dev/null || true
mkdir -p "$INSTALL_DIR/bin" "$DATA_DIR/cert" "$DATA_DIR/backups"
chmod 700 "$DATA_DIR" "$DATA_DIR/cert"
tar -xzf "$TMP/$ASSET" -C "$INSTALL_DIR"
unzip -oq "$TMP/xray.zip" -d "$INSTALL_DIR/bin"
install_wgcf || ylw "wgcf auto-install skipped; later run: azad warp install"
chmod 755 "$INSTALL_DIR/azad" "$INSTALL_DIR/azad.sh" "$INSTALL_DIR/bin/xray"
echo "$REPO" > "$INSTALL_DIR/repo"
ln -sf "$INSTALL_DIR/azad.sh" /usr/bin/azad
install -m 644 "$INSTALL_DIR/azad.service" /etc/systemd/system/azad.service
systemctl daemon-reload

rollback() {
  red "New version failed to start — rolling back"
  systemctl stop "$SERVICE" 2>/dev/null || true
  if [ -d "$INSTALL_DIR.bak" ]; then rm -rf "$INSTALL_DIR"; mv "$INSTALL_DIR.bak" "$INSTALL_DIR"; systemctl start "$SERVICE" || true; fi
  exit 1
}

ctl() { AZAD_DIR=$DATA_DIR "$INSTALL_DIR/azad" "$@"; }

if [ "$UPDATE" -eq 0 ]; then
  # ---- configuration ----
  if [ -n "$RESTORE" ]; then
    echo "==> Restoring database from $RESTORE"
    if [ "$(head -c 7 "$RESTORE" | tr -d '\0')" = AZADBK1 ] && [ -z "${AZAD_BACKUP_PASS:-}" ]; then
      [ -t 0 ] || die "locked backup: export AZAD_BACKUP_PASS first"
      ask_secret "Backup password: "; AZAD_BACKUP_PASS=$REPLY; export AZAD_BACKUP_PASS
    fi
    case "$RESTORE" in
      *.enc)
        [ -n "${AZAD_BACKUP_PASS:-}" ] || die "encrypted backup: export AZAD_BACKUP_PASS first"
        openssl enc -d -aes-256-cbc -pbkdf2 -pass env:AZAD_BACKUP_PASS -in "$RESTORE" -out "$TMP/restore.db.gz" || die "wrong password or corrupt backup"
        RESTORE="$TMP/restore.db.gz";;
    esac
    ctl restore -f "$RESTORE"
  fi

  IP=$(public_ip || true)
  GEN_PASS=0
  if [ -z "$RESTORE" ] && [ "$EXISTING" -eq 0 ]; then
    PORT=${PORT:-2053}; SUB_PORT=${SUB_PORT:-2083}; SUB_PATH=${SUB_PATH:-/sub}
    if [ -t 0 ]; then
      grn "==> First-time setup — colored sections help identify each group"
      cyn "[1/4] SERVER / DOMAIN"
      if [ -z "$DOMAIN" ]; then ask '\033[36m' "Panel / subscription domain or public IP [${IP:-}]: "; DOMAIN=$REPLY; DOMAIN=${DOMAIN:-$IP}; fi
      if [ -z "$EMAIL" ]; then ask '\033[36m' "Let's Encrypt email (optional): "; EMAIL=$REPLY; fi
      mag "[2/4] ADMIN ACCOUNT"
      if [ -z "$USERNAME" ]; then ask '\033[35m' "Admin username [admin]: "; USERNAME=$REPLY; USERNAME=${USERNAME:-admin}; fi
      if [ -z "$PASSWORD" ]; then while :; do ask_secret "Admin password (min 8 chars): "; PASSWORD=$REPLY; [ ${#PASSWORD} -ge 8 ] && break; ylw "Password must be at least 8 characters."; done; fi
      blu "[3/4] PORTS / SUBSCRIPTION"
      ask '\033[34m' "Admin panel port [$PORT]: "; _ans=$REPLY; PORT=${_ans:-$PORT}
      ask '\033[34m' "User subscription port [$SUB_PORT]: "; _ans=$REPLY; SUB_PORT=${_ans:-$SUB_PORT}
      ask '\033[34m' "Subscription URL path [$SUB_PATH]: "; _ans=$REPLY; SUB_PATH=${_ans:-$SUB_PATH}
      ylw "[4/4] TELEGRAM BOT (OPTIONAL)"
      if [ -z "$BOT_TOKEN" ]; then ask '\033[33m' "Telegram Bot Token (optional): "; BOT_TOKEN=$REPLY; fi
      if [ -z "$ADMIN_IDS" ]; then ask '\033[33m' "Telegram admin numeric ID(s), comma-separated (optional): "; ADMIN_IDS=$REPLY; fi
    else
      [ -n "$USERNAME" ] || USERNAME="admin"
      [ -n "$PASSWORD" ] || { PASSWORD=$(rand_str 18); GEN_PASS=1; }
    fi
    [[ "$SUB_PATH" == /* ]] || SUB_PATH="/$SUB_PATH"
    [[ "$SUB_PATH" =~ ^/[A-Za-z0-9/_-]+$ ]] && [[ "$SUB_PATH" != *//* ]] || die "invalid subscription path; use letters, numbers, slash, dash or underscore"
    [[ "$PORT" =~ ^[0-9]+$ ]] && [ "$PORT" -ge 1 ] && [ "$PORT" -le 65535 ] || die "invalid panel port"
    [[ "$SUB_PORT" =~ ^[0-9]+$ ]] && [ "$SUB_PORT" -ge 1 ] && [ "$SUB_PORT" -le 65535 ] || die "invalid subscription port"
    [ "$PORT" != "$SUB_PORT" ] || die "panel and subscription ports must be different"
    [ ${#PASSWORD} -ge 8 ] || die "admin password must be at least 8 characters"
  fi
  SET_ARGS=()
  [ -z "$USERNAME" ] || SET_ARGS+=(-username "$USERNAME")
  [ -z "$PASSWORD" ] || SET_ARGS+=(-password "$PASSWORD")
  [ -z "$PORT" ] || SET_ARGS+=(-port "$PORT")
  [ -z "$SUB_PORT" ] || SET_ARGS+=(-sub-port "$SUB_PORT")
  [ -z "$SUB_PATH" ] || SET_ARGS+=(-sub-path "$SUB_PATH")
  [ -z "$SUB_DOMAIN" ] || SET_ARGS+=(-sub-domain "$SUB_DOMAIN")
  [ -z "$BOT_TOKEN" ] || SET_ARGS+=(-bot-token "$BOT_TOKEN")
  [ -z "$ADMIN_IDS" ] || SET_ARGS+=(-admin-ids "$ADMIN_IDS")
  if [ -n "$DOMAIN" ]; then SET_ARGS+=(-domain "$DOMAIN"); elif [ -n "$IP" ] && [ -z "$RESTORE" ] && [ "$EXISTING" -eq 0 ]; then SET_ARGS+=(-domain "$IP"); fi
  ctl setting ${SET_ARGS[@]+"${SET_ARGS[@]}"} >/dev/null
fi

# ---- firewall (only if ufw is already active; cloud security groups are on you) ----
if command -v ufw >/dev/null && grep -q "Status: active" <<<"$(ufw status 2>/dev/null || true)"; then
  P=$(ctl setting -show | awk -F': *' '/^panel port/ {print $2}')
  SP=$(ctl setting -show | awk -F': *' '/^subscription port/ {print $2}')
  ufw allow "$P/tcp" >/dev/null || true; ufw allow "$SP/tcp" >/dev/null || true; ufw allow 80/tcp >/dev/null || true; ufw allow 443/tcp >/dev/null || true
  SA=$(ctl setting -show | awk -F': *' '/^second sub port/ {print $2}')
  if [[ "$SA" =~ ^[0-9]+$ ]]; then ufw allow "$SA/tcp" >/dev/null || true; fi
fi

# ---- SSL ----
if [ "$UPDATE" -eq 0 ] && [ -n "$DOMAIN" ] && [ "$NO_SSL" -eq 0 ]; then
  if [[ "$DOMAIN" =~ [A-Za-z] ]]; then
    echo "==> Issuing SSL certificate for $DOMAIN"
    export CF_TOKEN
    "$INSTALL_DIR/azad.sh" ssl --domain "$DOMAIN" ${EMAIL:+--email "$EMAIL"} --no-restart || ylw "SSL step failed — panel and subscriptions will run on HTTP. Fix DNS/port 80, then run: azad ssl --domain $DOMAIN"
  else
    ylw "IP address detected; SSL was skipped. Set a domain later and run: azad ssl --domain your.domain"
  fi
fi

if [ "$UPDATE" -eq 0 ] && [ -n "$SUB_DOMAIN" ] && [ "$NO_SSL" -eq 0 ]; then
  echo "==> Issuing SSL certificate for the subscription domain $SUB_DOMAIN"
  export CF_TOKEN
  "$INSTALL_DIR/azad.sh" ssl --domain "$SUB_DOMAIN" --sub ${EMAIL:+--email "$EMAIL"} --no-restart || ylw "SSL step for the subscription domain failed — subscriptions will use the panel's certificate or plain HTTP. Fix DNS/port 80, then run: azad ssl --domain $SUB_DOMAIN --sub"
fi

# ---- start ----
systemctl enable "$SERVICE" >/dev/null 2>&1
systemctl restart "$SERVICE"
sleep 3
systemctl is-active --quiet "$SERVICE" || { if [ -d "$INSTALL_DIR.bak" ]; then rollback; fi; journalctl -u "$SERVICE" -n 30 --no-pager; die "service failed to start"; }
rm -rf "$INSTALL_DIR.bak"

grn "✔ azad $VERSION is running"
echo
ctl setting -show
PANEL_URL=$(ctl setting -show | sed -n 's/^url[[:space:]]*:[[:space:]]*//p' | head -1)
printf '\033[44;33m  PANEL: %s  \033[0m\n' "${PANEL_URL:-not configured}"
if [ "${GEN_PASS:-0}" = 1 ] || { [ "$UPDATE" -eq 0 ] && [ -z "$RESTORE" ] && [ -n "$PASSWORD" ]; }; then
  echo "password : $PASSWORD   (shown once — store it now, or change it with: azad setting -password NEW)"
fi
echo
[ "$EXISTING" -eq 0 ] || ylw "Existing data found in $DATA_DIR: your login and settings were kept."
[ -z "$RESTORE" ] || ylw "Restored settings keep the old domain/IP in links. If this server has a new address run: azad setting -domain NEW_DOMAIN_OR_IP"
P=$(ctl setting -show | awk -F': *' '/^panel port/ {print $2}'); SP=$(ctl setting -show | awk -F': *' '/^subscription port/ {print $2}')
SA=$(ctl setting -show | awk -F': *' '/^second sub port/ {print $2}')
if [[ "$SA" =~ ^[0-9]+$ ]]; then ylw "Also open TCP $SA (second subscription port)."; fi
ylw "Open TCP ports $P (admin panel), $SP (user subscriptions), 80 (SSL issue/renew), and each Xray inbound port in your firewall / AWS Security Group."
ylw "Manage with:  azad   (interactive menu)   ·   Problems? run:  azad doctor"

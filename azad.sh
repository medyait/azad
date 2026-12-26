#!/usr/bin/env bash
# Azad — MedyaIT · designed by Saeed
# azad management tool (installed as /usr/bin/azad). Run without arguments for the menu.
set -Eeuo pipefail

INSTALL_DIR=/usr/local/azad
DATA_DIR=/etc/azad
CERT_DIR=$DATA_DIR/cert
SERVICE=azad
BIN="$INSTALL_DIR/azad"
export AZAD_DIR=$DATA_DIR

red() { printf '\033[31m%s\033[0m\n' "$*" >&2; }
grn() { printf '\033[32m%s\033[0m\n' "$*"; }
ylw() { printf '\033[33m%s\033[0m\n' "$*"; }
cyn() { printf '\033[36m%s\033[0m\n' "$*"; }
mag() { printf '\033[35m%s\033[0m\n' "$*"; }
blu() { printf '\033[34m%s\033[0m\n' "$*"; }

panel_link() {
  local u; u=$("$BIN" setting -show 2>/dev/null | sed -n 's/^url[[:space:]]*:[[:space:]]*//p' | head -1)
  [ -n "$u" ] || u='(domain/IP not configured)'
  printf '\033[44;33m  PANEL: %s  \033[0m\n' "$u"
}

die() { red "ERROR: $*"; exit 1; }
need_root() { [ "$(id -u)" -eq 0 ] || die "run as root"; }
repo() { cat "$INSTALL_DIR/repo" 2>/dev/null || die "repo not recorded; reinstall with install.sh"; }

cmd_backup() {  # backup [FILE]   (set AZAD_BACKUP_PASS, at least 10 characters, to lock the file with AES-256)
  local ext=db.gz; [ -z "${AZAD_BACKUP_PASS:-}" ] || ext=azb
  local out=${1:-"azad-backup-$(date +%Y%m%d-%H%M%S).$ext"}
  "$BIN" backup -o "$out" >/dev/null   # the binary reads AZAD_BACKUP_PASS itself
  chmod 600 "$out"; echo "$out"
}

cmd_restore() {  # restore [--check] FILE   (--check only inspects the file; nothing is stopped or changed)
  local check=0
  [ "${1:-}" = "--check" ] && { check=1; shift; }
  local f=${1:-}; [ -f "$f" ] || die "usage: azad restore [--check] FILE"
  [ "$check" = 1 ] || need_root
  local tmp=""
  if [ "$(head -c 7 "$f" | tr -d '\0')" = AZADBK1 ] && [ -z "${AZAD_BACKUP_PASS:-}" ]; then
    [ -t 0 ] || die "locked backup: export AZAD_BACKUP_PASS first"
    read -r -s -p "backup password: " AZAD_BACKUP_PASS; echo
    export AZAD_BACKUP_PASS
  fi
  case "$f" in
    *.enc)  # made by versions before 2.8.0
      [ -n "${AZAD_BACKUP_PASS:-}" ] || die "encrypted backup: export AZAD_BACKUP_PASS first"
      tmp=$(mktemp); trap 'rm -f "$tmp"' RETURN
      openssl enc -d -aes-256-cbc -pbkdf2 -pass env:AZAD_BACKUP_PASS -in "$f" -out "$tmp" || die "wrong password or corrupt file"
      f=$tmp;;
  esac
  # Inspect first, while the service is still running: a bad file must never leave the panel stopped.
  "$BIN" restore -check -f "$f" || die "refusing to restore; the running service was not touched"
  [ "$check" = 1 ] && return 0
  mkdir -p "$DATA_DIR/backups"
  AZAD_BACKUP_PASS="" "$BIN" backup -o "$DATA_DIR/backups/before-restore-$(date +%Y%m%d-%H%M%S).db.gz" >/dev/null 2>&1 || true
  systemctl stop "$SERVICE"
  if ! "$BIN" restore -f "$f"; then
    systemctl start "$SERVICE" || true
    die "restore failed; the previous data was kept and the service was started again"
  fi
  systemctl start "$SERVICE"
  grn "restored and started"
}

cmd_migrate() {  # migrate user@host [--ssh-port N] [--domain NAME]
  need_root
  local target=${1:-}; shift || true
  [ -n "$target" ] || die "usage: azad migrate user@new-server [--ssh-port 22] [--domain NAME] [--email ADDR]"
  local sshp=22 domain="" email=""
  while [ $# -gt 0 ]; do
    case "$1" in
      --ssh-port) sshp=$2; shift 2;; --domain) domain=$2; shift 2;; --email) email=$2; shift 2;;
      *) die "unknown option $1";;
    esac
  done
  local snap; snap=$(mktemp -d); trap 'rm -rf "$snap"' RETURN
  local f="$snap/azad-migrate.db.gz"
  AZAD_BACKUP_PASS="" "$BIN" backup -o "$f" >/dev/null
  local SSH=(ssh -p "$sshp" -o StrictHostKeyChecking=accept-new) 
  echo "==> Copying backup to $target"
  scp -P "$sshp" -o StrictHostKeyChecking=accept-new "$f" "$target:/root/azad-migrate.db.gz"
  echo "==> Installing + restoring on $target"
  # shellcheck disable=SC2029
  "${SSH[@]}" "$target" "AZAD_REPO=$(repo) bash <(curl -fsSL https://raw.githubusercontent.com/$(repo)/main/install.sh) --restore /root/azad-migrate.db.gz ${domain:+--domain $domain} ${email:+--email $email}; shred -u /root/azad-migrate.db.gz 2>/dev/null || rm -f /root/azad-migrate.db.gz"
  grn "Migration finished."
  ylw "Next: point your DNS (or customers' sub domain) to the new server, test the panel, then stop the old one: systemctl disable --now $SERVICE"
  ylw "Users keep their links as long as the domain stays the same."
}

cmd_ssl() {  # ssl --domain D [--sub] [--email E] [--cf-token T | env CF_TOKEN] [--renew] [--no-restart]
  need_root
  local domain="" email="" restart=1 cftoken="${CF_TOKEN:-}" sub=0
  while [ $# -gt 0 ]; do
    case "$1" in
      --domain) domain=$2; shift 2;; --email) email=$2; shift 2;; --no-restart) restart=0; shift;;
      --cf-token) cftoken=$2; shift 2;; --sub) sub=1; shift;;
      --renew) "$HOME/.acme.sh/acme.sh" --cron; return;;
      *) die "unknown option $1";;
    esac
  done
  [ -n "$domain" ] || die "usage: azad ssl --domain example.com [--sub] [--email you@example.com]   (--sub: the certificate and domain customers use for subscriptions, separate from the panel's)"
  [[ "$domain" =~ ^[A-Za-z0-9.-]+$ ]] || die "invalid domain"
  local myip dnsip LISTEN_V6=0
  myip=$(curl -4fsS --max-time 8 https://api.ipify.org 2>/dev/null || true)
  if [ -z "$cftoken" ]; then
    # HTTP-01 mode: DNS must point straight at this server (Cloudflare proxy OFF / grey cloud while issuing).
    dnsip=$(getent ahostsv4 "$domain" | awk 'NR==1{print $1}')
    [ -n "$dnsip" ] || die "$domain does not resolve. Create an A record pointing to ${myip:-this server} first."
    if [ -n "$myip" ] && [ "$dnsip" != "$myip" ]; then
      die "$domain resolves to $dnsip but this server is $myip. If the domain is behind Cloudflare's proxy (orange cloud), either turn it grey while issuing, or use DNS validation: export CF_TOKEN=... and rerun."
    fi
    local who; who=$(ss -ltnp 2>/dev/null | awk '$4 ~ /:80$/' | head -3)
    if [ -n "$who" ]; then
      red "port 80 is already used by:"; echo "$who" >&2
      die "stop that service first (e.g. systemctl stop nginx apache2), then retry"
    fi
    # Let's Encrypt prefers IPv6: a stale AAAA record that does not point here makes validation fail.
    local aaaa; aaaa=$(getent ahostsv6 "$domain" 2>/dev/null | awk '$1 !~ /^::[fF]{4}:/ {print $1; exit}')  # skip IPv4-mapped (::ffff:a.b.c.d) answers: they are NOT real AAAA records
    if [ -n "$aaaa" ]; then
      local my6; my6=$(curl -6fsS --max-time 6 https://api64.ipify.org 2>/dev/null || true)
      if [ -n "$my6" ] && [ "$aaaa" = "$my6" ]; then
        LISTEN_V6=1
      else
        die "$domain has an AAAA (IPv6) record ($aaaa) that does not point to this server. Delete the AAAA record at your DNS provider (or point it here), wait a few minutes and retry."
      fi
    fi
  fi
  if [ ! -x "$HOME/.acme.sh/acme.sh" ]; then
    curl -fsSL https://get.acme.sh | sh -s "email=${email:-admin@$domain}" >/dev/null
  fi
  local acme="$HOME/.acme.sh/acme.sh"
  "$acme" --set-default-ca --server letsencrypt >/dev/null
  local acmelog="$DATA_DIR/acme.log"
  local issue_args=(--standalone --httpport 80)
  [ "$LISTEN_V6" -eq 0 ] || issue_args+=(--listen-v6)
  if [ -n "$cftoken" ]; then export CF_Token="$cftoken"; issue_args=(--dns dns_cf); fi
  local rc=0
  "$acme" --issue -d "$domain" "${issue_args[@]}" --keylength ec-384 --log "$acmelog" || rc=$?
  # 2 = acme.sh kept the certificate it already has (not due yet). After any other failure its folder can hold
  # a new key beside the old certificate, so nothing is installed and the server keeps the pair it is using.
  if [ "$rc" -ne 0 ] && { [ "$rc" -ne 2 ] || [ ! -s "$HOME/.acme.sh/${domain}_ecc/fullchain.cer" ]; }; then
    red "---- last lines of $acmelog ----"; tail -n 25 "$acmelog" >&2 || true
    ylw "Common causes: (1) port 80 blocked by the cloud firewall / Security Group / provider panel, or by iptables on the server (run: azad doctor);"
    ylw "(2) DNS A record not pointing here yet, or a wrong AAAA record; (3) Let's Encrypt rate limit after several failed tries (wait ~1 hour)."
    die "certificate issue failed"
  fi
  mkdir -p "$CERT_DIR"; chmod 700 "$CERT_DIR"
  # --sub keeps a second pair for the subscription domain, so the panel's domain never shows up on what customers meet.
  local crt="$CERT_DIR/fullchain.pem" key="$CERT_DIR/privkey.pem"
  if [ "$sub" -eq 1 ]; then crt="$CERT_DIR/sub-fullchain.pem"; key="$CERT_DIR/sub-privkey.pem"; fi
  "$acme" --install-cert -d "$domain" --ecc --fullchain-file "$crt" --key-file "$key" \
    --reloadcmd "systemctl restart $SERVICE" >/dev/null
  chmod 600 "$key"
  if [ "$sub" -eq 1 ]; then
    "$BIN" setting -sub-domain "$domain" -sub-cert "$crt" -sub-key "$key" >/dev/null
    grn "SSL ready for the subscription domain $domain (auto-renewal via acme.sh cron)"
  else
    "$BIN" setting -domain "$domain" -cert "$crt" -key "$key" >/dev/null
    grn "SSL ready for $domain (auto-renewal via acme.sh cron)"
  fi
  if [ "$restart" -eq 1 ]; then systemctl restart "$SERVICE"; fi
}

cmd_warp_install() {
  need_root
  command -v curl >/dev/null || die "curl is required"
  if ! command -v jq >/dev/null; then
    if command -v apt-get >/dev/null; then apt-get update -y >/dev/null && apt-get install -y jq >/dev/null
    elif command -v dnf >/dev/null; then dnf install -y jq >/dev/null
    elif command -v yum >/dev/null; then yum install -y jq >/dev/null
    else die "jq is required to verify the wgcf release"; fi
  fi
  local arch asset api digest tmp
  case "$(uname -m)" in x86_64|amd64) arch=amd64;; aarch64|arm64) arch=arm64;; *) die "unsupported architecture for wgcf";; esac
  asset="wgcf_2.3.1_linux_${arch}"
  api=$(curl -fsSL https://api.github.com/repos/ViRb3/wgcf/releases/tags/v2.3.1) || die "could not read wgcf release metadata"
  digest=$(printf '%s' "$api" | jq -r --arg n "$asset" '.assets[] | select(.name==$n) | .digest // empty' | head -1)
  [[ "$digest" =~ ^sha256:[0-9a-fA-F]{64}$ ]] || die "GitHub did not provide a SHA-256 digest for $asset; refusing an unverified binary"
  tmp=$(mktemp); trap 'rm -f "$tmp"' RETURN
  curl -fL --retry 3 -o "$tmp" "https://github.com/ViRb3/wgcf/releases/download/v2.3.1/$asset" || die "wgcf download failed"
  printf '%s  %s\n' "${digest#sha256:}" "$tmp" | sha256sum -c - >/dev/null || die "wgcf checksum mismatch"
  install -m 0755 "$tmp" "$INSTALL_DIR/bin/wgcf"
  grn "wgcf 2.3.1 installed and checksum verified"
}

cmd_warp_menu() {
  if [ ! -x "$INSTALL_DIR/bin/wgcf" ]; then
    ylw "wgcf is not installed."
    read -r -p "Install verified wgcf binary now? [y/N] " a
    [ "${a,,}" = y ] && cmd_warp_install || return 0
  fi
  if [ -f "$DATA_DIR/warp/wgcf-profile.conf" ]; then
    grn "WARP profile exists: $DATA_DIR/warp/wgcf-profile.conf"
    (cd "$DATA_DIR/warp" && "$INSTALL_DIR/bin/wgcf" status) || true
  else
    ylw "No WARP profile yet. Open the admin panel → Cloudflare WARP → Create account."
  fi
  panel_link
}

# This output is made to be sent to somebody. Lines written before 2.19.0 can hold a customer's name and address, and
# the panel's address has the secret path in it.
private() {
  sed -u -E -e 's/limit: .* is over its device limit.*/limit: (a line about one customer, removed)/' \
    -e 's/\b([0-9]{1,3}\.){3}[0-9]{1,3}\b/[ip]/g' -e 's/([0-9a-fA-F]{1,4}:){3,}[0-9a-fA-F:]*/[ip]/g' \
    -e 's#(https?://[^/ ]+/)[^ ]+#\1(secret path)#g' -e 's/^(.*base[^:]*:[[:space:]]*).+/\1(secret path)/' -e 's/^(username[[:space:]]*: ).*/\1(hidden)/'
}

cmd_doctor() {
  echo "== service";  systemctl is-active "$SERVICE" || true
  echo "== recent panel log"; journalctl -u "$SERVICE" -n 25 --no-pager 2>/dev/null | private || true
  echo "== xray binary"; ls -l "$INSTALL_DIR/bin/xray" 2>&1; "$INSTALL_DIR/bin/xray" version 2>&1 | head -1 || true
  echo "== xray config test"
  if [ -f "$DATA_DIR/xray-config.json" ]; then
    XRAY_LOCATION_ASSET="$INSTALL_DIR/bin" "$INSTALL_DIR/bin/xray" run -test -c "$DATA_DIR/xray-config.json" 2>&1 | tail -8 || true
  else
    ylw "no $DATA_DIR/xray-config.json yet (the panel could not even generate/validate a config; see the log above)"
  fi
  echo "== xray log"; if [ -f "$DATA_DIR/xray.log" ]; then tail -n 15 "$DATA_DIR/xray.log" | private; else echo "(no xray.log: Xray was never started)"; fi
  echo "== listening ports"; ss -ltnp 2>/dev/null | grep -E 'azad|xray|:80 ' || echo "(nothing from azad/xray)"
  echo "== settings"; "$BIN" setting -show | private || true
  local d; d=$("$BIN" setting -show 2>/dev/null | awk -F': *' '/^domain/ {print $2}')
  if [ -n "$d" ] && [[ "$d" =~ [A-Za-z] ]]; then
    echo "== DNS for $d"
    echo "A    : $(getent ahostsv4 "$d" | awk 'NR==1{print $1}')    (this server: $(curl -4fsS --max-time 6 https://api.ipify.org 2>/dev/null))"
    echo "AAAA : $(getent ahostsv6 "$d" | awk '$1 !~ /^::[fF]{4}:/ {print $1; exit}')    (should be empty unless it points here)"
  fi
  echo "== firewall on this server"
  command -v ufw >/dev/null && ufw status 2>/dev/null | head -8
  iptables -S INPUT 2>/dev/null | grep -E 'REJECT|DROP|dport (80|443)' | head -8 || true
  ylw "Port 80 also has to be open in the CLOUD firewall (AWS Security Group / provider panel) — it cannot be checked from inside the server."
  ylw "Send this whole output when asking for help (it contains no passwords, customer names or addresses)."
}

# The new release is downloaded and checked by the azad that is already installed, and the installer that runs
# is the one inside that release. Nothing is taken from the repository's branch, which has no signature.
cmd_update() {  # update [--version vX.Y.Z] [--xray-version TAG]
  need_root
  local r tag="" asked="" arch tmp cur asset base
  local -a rest=()
  while [ $# -gt 0 ]; do
    case "$1" in
      --version) asked=${2:-}; shift; [ $# -eq 0 ] || shift;;
      *) rest+=("$1"); shift;;
    esac
  done
  r=$(repo)
  case "$(uname -m)" in x86_64|amd64) arch=amd64;; aarch64|arm64) arch=arm64;; *) die "unsupported CPU architecture";; esac
  tag=$asked
  [ -n "$tag" ] || tag=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$r/releases/latest" | sed 's#.*/tag/##')
  [[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "not a release tag: $tag"
  cur=$("$BIN" version 2>/dev/null || true)
  # "latest" must never take a server back; going back needs --version.
  if [ -z "$asked" ] && [[ "$cur" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] && [ "${tag#v}" != "$cur" ] &&
     [ "$(printf '%s\n%s\n' "${tag#v}" "$cur" | sort -V | head -n 1)" = "${tag#v}" ]; then
    die "the latest release ($tag) is older than the installed $cur; to go back use: azad update --version $tag"
  fi
  tmp=$(mktemp -d)
  # shellcheck disable=SC2064
  trap "rm -rf '$tmp'" EXIT
  asset="azad_linux_$arch.tar.gz"; base="https://github.com/$r/releases/download/$tag"
  curl -fsSL --retry 3 -o "$tmp/$asset" "$base/$asset" || die "could not download $tag"
  curl -fsSL --retry 3 -o "$tmp/checksums.txt" "$base/checksums.txt" || die "could not download the checksums"
  curl -fsSL --retry 3 -o "$tmp/checksums.txt.sig" "$base/checksums.txt.sig" || rm -f "$tmp/checksums.txt.sig"
  if [ "${AZAD_SKIP_SIGNATURE:-}" != 1 ]; then
    "$BIN" verify-release -tag "$tag" -sums "$tmp/checksums.txt" -sig "$tmp/checksums.txt.sig" || die "nothing was changed"
  fi
  ( cd "$tmp" && grep " $asset\$" checksums.txt | sha256sum -c - >/dev/null ) || die "checksum mismatch; nothing was changed"
  tar -xzf "$tmp/$asset" -C "$tmp" install.sh 2>/dev/null || die "release $tag has no installer inside (older than 2.9.0); nothing was changed"
  AZAD_REPO="$r" bash "$tmp/install.sh" --update --version "$tag" ${rest[@]+"${rest[@]}"}
  exit $?   # the installer has just replaced this very script: read nothing more from it
}

cmd_uninstall() {
  need_root
  read -r -p "Remove azad and Xray? [y/N] " a; [ "${a,,}" = y ] || exit 0
  systemctl disable --now "$SERVICE" 2>/dev/null || true
  rm -f /etc/systemd/system/azad.service /usr/bin/azad; systemctl daemon-reload
  rm -rf "$INSTALL_DIR"
  read -r -p "Also DELETE all data (users, orders, keys) in $DATA_DIR? [y/N] " b
  if [ "${b,,}" = y ]; then rm -rf "$DATA_DIR"; else ylw "data kept in $DATA_DIR"; fi
  grn "uninstalled"
}

# ---------- interactive menu ----------
# Every item is registered once (label + function). Numbers come from the registration order, so they
# are continuous and unique by construction; 0 is always Exit.

pause() {  # wait for a key on the terminal; never hangs when there is none (cron, pipes)
  if { : </dev/tty >/dev/tty; } 2>/dev/null; then
    printf '\nPress any key to continue ...' >/dev/tty
    IFS= read -r -s -n1 _ </dev/tty || true
    printf '\n' >/dev/tty
  fi
}

# pad TEXT to WIDTH display columns. Labels are plain text; ${#s} counts characters, not bytes, when the
# locale is UTF-8 (forced below), so the box does not drift when a label contains non-ASCII letters.
pad() {
  local s=$1 w=$2 n
  n=$(( w - ${#s} )); [ "$n" -lt 0 ] && { s=${s:0:w}; n=0; }
  printf '%s%*s' "$s" "$n" ''
}

M_SEC=() M_ISEC=() M_NUM=() M_LABEL=() M_FN=()
m_section() { M_SEC+=("$1"); }
m_item() {  # m_item LABEL FUNCTION [NUMBER]
  local n=${3:-$(( ${#M_NUM[@]} + 1 ))}
  M_ISEC+=("$(( ${#M_SEC[@]} - 1 ))"); M_NUM+=("$n"); M_LABEL+=("$1"); M_FN+=("$2")
}

# an action runs in a subshell, so a failing helper (die/exit) ends only that action; the result is
# always summarised and followed by the pause
run_action() {  # run_action NUMBER
  local k rc=0
  for k in "${!M_NUM[@]}"; do
    [ "${M_NUM[$k]}" = "$1" ] || continue
    echo
    ( "${M_FN[$k]}" ) || rc=$?
    echo
    if [ "$rc" -eq 0 ]; then grn "✔ ${M_LABEL[$k]}: done"; else red "✘ ${M_LABEL[$k]}: failed (exit code $rc)"; fi
    pause
    [ "${M_FN[$k]}" = act_uninstall ] && [ "$rc" -eq 0 ] && exit 0
    return 0
  done
  ylw "Invalid option: $1"
  pause
}

draw_menu() {
  # one box, no blank lines between sections; both columns are 34 wide, so every row is 71 columns
  local half=34 bar='' i c='\033[36m' z='\033[0m' b='\033[1;33m'
  for ((i = 0; i < half; i++)); do bar+='═'; done
  local top="╔${bar}═${bar}╗" plain="╠${bar}═${bar}╣" open="╠${bar}╦${bar}╣" close="╠${bar}╩${bar}╣" end="╚${bar}╩${bar}╝"
  local s k idx rows cells L R
  printf '%b%s%b\n' "$c" "$top" "$z"
  printf '%b║%b %s %b║%b\n' "$c" "$b" "$(pad "AZAD — SERVER CONTROL CENTER" $((half * 2 - 1)))" "$c" "$z"
  for s in "${!M_SEC[@]}"; do
    if [ "$s" -eq 0 ]; then printf '%b%s%b\n' "$c" "$plain" "$z"; else printf '%b%s%b\n' "$c" "$close" "$z"; fi
    printf '%b║%b %s %b║%b\n' "$c" "$b" "$(pad "${M_SEC[$s]}" $((half * 2 - 1)))" "$c" "$z"
    printf '%b%s%b\n' "$c" "$open" "$z"
    cells=()
    for k in "${!M_NUM[@]}"; do
      [ "${M_ISEC[$k]}" = "$s" ] && cells+=("$(printf '%2d) %s' "${M_NUM[$k]}" "${M_LABEL[$k]}")")
    done
    # column-major: the left column holds the first half in order, the right column the rest, so the
    # numbers run down the left side first (11 12 13 14) and then down the right (15 16 17 18)
    rows=$(( (${#cells[@]} + 1) / 2 ))
    for ((idx = 0; idx < rows; idx++)); do
      L=${cells[$idx]}; R=${cells[$((idx + rows))]:-}
      printf '%b║%b %s %b║%b %s %b║%b\n' "$c" "$z" "$(pad "$L" $((half - 2)))" "$c" "$z" "$(pad "$R" $((half - 2)))" "$c" "$z"
    done
  done
  printf '%b%s%b\n' "$c" "$end" "$z"
}

act_status()   { systemctl status "$SERVICE" --no-pager | head -12; }
act_restart()  { need_root; systemctl restart "$SERVICE"; }
act_stop()     { need_root; systemctl stop "$SERVICE"; }
act_logs()     { journalctl -u "$SERVICE" -n 80 --no-pager | private; }
act_creds() {
  local u p args=()
  need_root
  read -r -p "new username (blank = keep): " u; read -r -s -p "new password (min 8): " p; echo
  [ -z "$u" ] || args+=(-username "$u"); [ -z "$p" ] || args+=(-password "$p")
  [ ${#args[@]} -gt 0 ] || { ylw "nothing to change"; return 0; }
  "$BIN" setting "${args[@]}" >/dev/null; systemctl restart "$SERVICE"
}
act_restore()  { local f; read -r -p "backup file: " f; cmd_restore "$f"; }
act_check()    { local f; read -r -p "backup file to check: " f; cmd_restore --check "$f"; }
act_migrate()  { local t d; read -r -p "target (user@host): " t; read -r -p "domain on new server (blank = none): " d; cmd_migrate "$t" ${d:+--domain "$d"}; }
# domain + certificate for one of the two parts. Panel = the admin panel's own address (azad ssl --domain D);
# subscription = what customers meet (azad ssl --domain D --sub). A Cloudflare token (optional) validates by DNS,
# so the domain can stay behind the orange cloud; it is read silently and kept out of the process list.
ask_ssl() {  # ask_ssl panel|sub
  local part=$1 d e t args=()
  if [ "$part" = sub ]; then
    echo "Subscription domain: used in customers' links, QR codes and the Telegram mini app. Use a different name from the panel's."
    args+=(--sub)
  else
    echo "Panel domain: the address you open the admin panel on. Customers never see it when a subscription domain is set."
  fi
  read -r -p "domain (e.g. $([ "$part" = sub ] && echo sub || echo panel).example.com): " d
  [ -n "$d" ] || { ylw "no domain given"; return 1; }
  read -r -p "email (optional): " e
  read -r -s -p "Cloudflare API token (optional, blank = validate over port 80): " t; echo
  CF_TOKEN="$t" cmd_ssl --domain "$d" ${e:+--email "$e"} ${args[@]+"${args[@]}"}
}
act_ssl_panel() { ask_ssl panel; }
act_ssl_sub()   { ask_ssl sub; }
act_sub_off() {
  need_root
  read -r -p "Remove the subscription domain and its certificate setting (links use the panel domain again)? [y/N] " a
  [ "${a,,}" = y ] || { ylw "nothing changed"; return 0; }
  "$BIN" setting -sub-domain off >/dev/null; systemctl restart "$SERVICE"
}
act_domains()  { "$BIN" setting -show | grep -Ei 'domain|ssl|tls|panel allow|panel bind|2fa|port|path' || true; }
act_no2fa() {
  need_root
  read -r -p "Turn off two-factor login (use this when the phone and the recovery codes are lost)? [y/N] " a
  [ "${a,,}" = y ] || { ylw "nothing changed"; return 0; }
  "$BIN" setting -no-2fa >/dev/null; systemctl restart "$SERVICE"
}
act_open_panel() {
  need_root
  read -r -p "Remove the IP allowlist and the listen address of the panel port (use this when you locked yourself out)? [y/N] " a
  [ "${a,,}" = y ] || { ylw "nothing changed"; return 0; }
  "$BIN" setting -panel-allow off -panel-bind all >/dev/null; systemctl restart "$SERVICE"
}
act_uninstall() { cmd_uninstall; }

menu() {
  # ${#s} must count characters, not bytes
  if grep -qix 'c.utf-\?8' <<<"$(locale -a 2>/dev/null || true)"; then export LC_ALL=C.UTF-8; fi
  m_section "SERVICE / PANEL"
  m_item "Service status"           act_status
  m_item "Restart service"          act_restart
  m_item "Stop service"             act_stop
  m_item "Show panel URL"           panel_link
  m_item "View service logs"        act_logs
  m_item "Reset admin credentials"  act_creds
  m_section "BACKUP / RECOVERY / MIGRATION"
  m_item "Create backup"            cmd_backup
  m_item "Check a backup file"      act_check
  m_item "Restore backup"           act_restore
  m_item "Migrate to another server" act_migrate
  m_section "NETWORK / SECURITY"
  # left column = the panel side, right column = subscription side, WARP and diagnosis
  m_item "Panel domain + SSL"       act_ssl_panel
  m_item "Show domains and security" act_domains
  m_item "Turn off 2FA (lost phone)" act_no2fa
  m_item "Open panel port to all IPs" act_open_panel
  m_item "Subscription domain + SSL" act_ssl_sub
  m_item "Remove subscription domain" act_sub_off
  m_item "Cloudflare WARP manager"  cmd_warp_menu
  m_item "Diagnose server"          cmd_doctor
  m_section "MAINTENANCE / SYSTEM"
  m_item "Update AZAD"              cmd_update
  m_item "Uninstall AZAD"           act_uninstall
  m_item "Exit"                     true 0
  local c
  while true; do
    echo
    draw_menu
    read -r -p "Select an option: " c || exit 0
    [ "$c" = 0 ] && exit 0
    run_action "$c"
  done
}

case "${1:-menu}" in
  menu) menu;;
  start|stop|restart|status|enable|disable) need_root; systemctl "$1" "$SERVICE";;
  log|logs) journalctl -u "$SERVICE" -f | private;;
  setting) shift; "$BIN" setting "$@"; ylw "restart to apply port/path/cert changes: azad restart";;
  backup) shift; cmd_backup "$@";;
  restore) shift; cmd_restore "$@";;
  migrate) shift; cmd_migrate "$@";;
  ssl) shift; cmd_ssl "$@";;
  update) shift; cmd_update "$@";;
  uninstall) cmd_uninstall;;
  warp) shift; case "${1:-menu}" in install) cmd_warp_install;; *) cmd_warp_menu;; esac;;
  doctor) cmd_doctor;;
  version) "$BIN" version;;
  *) echo "usage: azad [start|stop|restart|status|log|setting|backup|restore|migrate|ssl|doctor|update|uninstall|warp|version]"; exit 2;;
esac

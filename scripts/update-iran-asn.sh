#!/usr/bin/env bash
# Rebuilds internal/geo/ir_prefixes.txt and ir_names.txt, the tables that guess a visitor's Iranian operator.
# Source: github.com/ipverse (as-metadata for the AS list, asn-ip for the address ranges). Needs curl and python3.
# Run it from the repository root, look at `git diff --stat`, run `go test ./internal/geo/`, then commit.
set -euo pipefail
out=internal/geo
[ -d "$out" ] || { echo "run this from the repository root" >&2; exit 1; }
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsS -m 120 -o "$tmp/as.csv" https://raw.githubusercontent.com/ipverse/as-metadata/master/as.csv
python3 -I - "$tmp" <<'PY'
import csv, sys
tmp = sys.argv[1]
rows = [r for r in csv.reader(open(tmp + '/as.csv', encoding='utf-8')) if r and r[-1] == 'IR']
open(tmp + '/ir.csv', 'w', encoding='utf-8').write('\n'.join(','.join(r) for r in rows))
open(tmp + '/asns.txt', 'w').write('\n'.join(r[0] for r in rows))
print(len(rows), 'Iranian AS numbers')
PY
mkdir -p "$tmp/out"
fetch() {
  for f in 4 6; do
    curl -sS -m 40 --retry 2 -o "$tmp/out/$1.$f" "https://raw.githubusercontent.com/ipverse/asn-ip/master/as/$1/ipv$f-aggregated.txt" || true
  done
}
export -f fetch; export tmp
xargs -P 12 -I{} bash -c 'fetch {}' < "$tmp/asns.txt"
python3 -I - "$tmp" "$out" <<'PY'
import csv, ipaddress, os, sys, time
tmp, out = sys.argv[1], sys.argv[2]
names = {r[0]: r for r in csv.reader(open(tmp + '/ir.csv', encoding='utf-8'))}
lines, seen = [], set()
for a in sorted(names, key=int):
    for f in ('4', '6'):
        p = f'{tmp}/out/{a}.{f}'
        if not os.path.exists(p):
            continue
        for ln in open(p, encoding='utf-8'):
            ln = ln.strip()
            if not ln or ln.startswith('#') or ln.startswith('404'):
                continue
            try:
                k = str(ipaddress.ip_network(ln, strict=True))
            except ValueError:
                continue
            if k not in seen:
                seen.add(k)
                lines.append((a, k))
if len(lines) < 2000:
    sys.exit('only %d ranges came back; the download looks incomplete, nothing was written' % len(lines))
with open(out + '/ir_prefixes.txt', 'w', encoding='utf-8') as f:
    f.write('# Iranian address ranges per AS number: "<asn> <prefix>". Source: ipverse/asn-ip (rir-based, public), fetched %s.\n' % time.strftime('%Y-%m-%d'))
    for a, k in lines:
        f.write(f'{a} {k}\n')
with open(out + '/ir_names.txt', 'w', encoding='utf-8') as f:
    f.write('# "<asn>\\t<handle>\\t<description>" for Iranian AS numbers. Source: ipverse/as-metadata.\n')
    for a in sorted(names, key=int):
        r = names[a]
        f.write(f'{a}\t{r[1]}\t{r[2]}\n')
print(len(lines), 'ranges written')
PY

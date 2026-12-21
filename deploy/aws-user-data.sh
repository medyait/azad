#!/bin/bash
# Azad — medyait · designed by Saeed
# Paste into EC2 / Lightsail "User data" (Advanced details). Runs once at first boot as root.
# 1) Point your DNS A record at the instance's Elastic IP BEFORE launching (or drop --domain and run `azad ssl` later).
# 2) Security Group inbound: 22 (your IP only), 80, 443, and the panel + inbound ports.
export AZAD_REPO="medyait/azad"   # <-- your GitHub owner/repo
bash <(curl -fsSL "https://raw.githubusercontent.com/${AZAD_REPO}/main/install.sh") \
  --domain panel.example.com --email you@example.com \
  --bot-token "" --admin-ids ""
# Output (panel URL + credentials) is in /var/log/cloud-init-output.log

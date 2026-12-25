#!/usr/bin/env bash
# Chuẩn bị máy chủ Ubuntu 24.04 hoặc 26.04, chạy một lần: sudo deploy/scripts/setup-vm.sh
# Cài Docker, tường lửa, tự vá bảo mật và các tác vụ hẹn giờ. Chạy lại được.
# SSH_ALLOW_FROM=203.0.113.7 (hoặc dải địa chỉ): chỉ cho SSH từ đó.
set -euo pipefail
umask 022
. "$(dirname "$0")/lib.sh"

[[ $EUID -eq 0 ]] || die "Chạy bằng sudo."
user="${SUDO_USER:-}"
[[ -n "$user" && "$user" != root ]] || die "Đăng nhập bằng tài khoản thường rồi dùng sudo, không đăng nhập thẳng bằng root."
home="$(getent passwd "$user" | cut -d: -f6)"
[[ -s "$home/.ssh/authorized_keys" ]] || die "Tài khoản $user chưa có khóa SSH. Thêm khóa trước, vì script sẽ tắt đăng nhập bằng mật khẩu."

export DEBIAN_FRONTEND=noninteractive
apt-get update -q
apt-get install -yq docker.io docker-compose-v2 docker-buildx git make jq curl openssl ufw unattended-upgrades openssh-server
usermod -aG docker "$user"
systemctl enable --now docker

cat > /etc/apt/apt.conf.d/20auto-upgrades <<'CONF'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
CONF

# 00-: file đọc trước thắng, kể cả khi ảnh máy của nhà cung cấp bật mật khẩu ở file khác.
cat > /etc/ssh/sshd_config.d/00-vietedu.conf <<'CONF'
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
CONF
install -d -m 755 /run/sshd
sshd -t
systemctl reload-or-restart ssh

mapfile -t ports < <(sshd -T | awk '$1 == "port" { print $2 }' | sort -u)
[[ ${#ports[@]} -gt 0 ]] || die "Không đọc được cổng SSH, chưa bật tường lửa."
# Bỏ luật SSH của lần chạy trước, để đổi SSH_ALLOW_FROM có tác dụng.
ufw show added | sed -n "s/^ufw \(.*\) comment 'vietedu-ssh'$/\1/p" | while read -r -a rule; do
  ufw --force delete "${rule[@]}"
done
for port in "${ports[@]}"; do
  if [[ -n "${SSH_ALLOW_FROM:-}" ]]; then
    ufw allow from "$SSH_ALLOW_FROM" to any port "$port" proto tcp comment vietedu-ssh
  else
    ufw limit "$port/tcp" comment vietedu-ssh
  fi
done
ufw allow 80/tcp
ufw allow 443
ufw --force enable

for unit in systemd/*; do
  sed -e "s|@DIR@|$PWD|g" -e "s|@USER@|$user|g" "$unit" > "/etc/systemd/system/$(basename "$unit")"
done
systemctl daemon-reload
systemctl enable --now vietedu-backup.timer vietedu-health.timer vietedu-restore-drill.timer

echo "✓ Xong. Mở một cửa sổ SSH mới để thử đăng nhập trước khi đóng cửa sổ này."

#!/data/data/com.termux/files/usr/bin/sh
# Simpan sebagai ~/.termux/boot/wa-bot.sh (butuh `pkg install termux-boot`).
# Menjalankan ulang proses pm2 yang sudah di-`pm2 save`, plus wake lock
# supaya Android tidak mematikan Termux.
export PATH="$PREFIX/bin:$PATH"

termux-wake-lock

cd "$HOME/wa.me-bot" || exit 1
mkdir -p logs

# pm2 daemon belum jalan setelah reboot
pm2 resurrect || pm2 start deploy/termux/ecosystem.config.js
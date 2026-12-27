const getBotMenu = require('./menuHandler');
const { getSubscribersByPhone } = require('./prayerSubscriptionHandler');
const { getPrayerSchedule, formatDate } = require('../utils/prayerUtils');

async function handlePrayerTimes(message) {
    const city = message.body.slice(6).trim();
    
    // Use message.from directly to handle both personal and group messages
    const phoneNumber = message.from;

    if (!city) {
        return `Format: /azan <nama_kota>\n\nContoh: /azan Jakarta\n\n${getBotMenu()}`;
    }

    try {
        // Get prayer timings menggunakan shared utility
        const prayerSchedule = await getPrayerSchedule(city);
        if (!prayerSchedule) {
            return `Maaf, kota *${city}* tidak ditemukan. Silakan coba dengan nama kota yang lain.`;
        }

        const timings = prayerSchedule;
        const prayerData = prayerSchedule.rawData;
        const dateInfo = prayerData.date;

        // Format tanggal gregorian
        const { date } = formatDate();
        const options = { weekday: 'long', year: 'numeric', month: 'long', day: 'numeric' };
        const gregorianDate = date.toLocaleDateString('id-ID', options);

        // Cek apakah user sudah subscribe kota ini
        const subscriptions = getSubscribersByPhone(phoneNumber);
        const isSubscribed = subscriptions.some(sub => sub.city.toLowerCase() === city.toLowerCase());

        // Format hijri date
        const hijriMonth = dateInfo.hijri?.month?.en || dateInfo.hijri?.month?.ar || 'Bulan';
        const hijriText = `${dateInfo.hijri?.day} ${hijriMonth} ${dateInfo.hijri?.year} H`;

        let message_text = `Jadwal Sholat di *${city}*:\n` +
               `_${gregorianDate} (${hijriText})_\n\n` +
               `🌅 Subuh: ${timings.Fajr}\n` +
               `🌄 Terbit: ${timings.Sunrise}\n` +
               `☀️ Dzuhur: ${timings.Dhuhr}\n` +
               `🌤️ Ashar: ${timings.Asr}\n` +
               `🌆 Maghrib: ${timings.Maghrib}\n` +
               `🌙 Isya: ${timings.Isha}\n\n` +
               `_Waktu sholat dapat bervariasi tergantung lokasi dan metode perhitungan._\n\n`;

        // Tambahkan opsi subscribe/unsubscribe
        if (isSubscribed) {
            message_text += `✅ *Anda sudah berlangganan notifikasi shalat untuk kota/wilayah ${city}*\n\n` +
                           `Ketik: /unsubscribe ${city}\n` +
                           `Untuk berhenti berlangganan.\n\n${getBotMenu()}`;
        } else {
            message_text += `⭕ *Anda belum berlangganan notifikasi shalat untuk kota/wilayah ${city}*\n\n` +
                           `Ketik: /subscribe ${city}\n` +
                           `Untuk mendapatkan notifikasi saat waktu shalat tiba.\n\n${getBotMenu()}`;
        }

        return message_text;
    } catch (error) {
        console.error('Error fetching prayer times:', error.message);
        return 'Maaf, terjadi kesalahan saat mengambil jadwal sholat. Silakan coba lagi nanti.';
    }
}

module.exports = handlePrayerTimes;
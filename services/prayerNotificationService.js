const cron = require('node-cron');
const {
    getAllActiveSubscribers,
    readDatabase,
    writeDatabase
} = require('../handlers/prayerSubscriptionHandler');
const { getPrayerSchedule } = require('../utils/prayerUtils');

// Fungsi untuk format pesan notifikasi
function formatPrayerMessage(prayerName, city, time) {
    const messages = {
        'Fajr': `🌅 Waktu shalat *Subuh* telah tiba\n\nKota: ${city}\nWaktu: ${time} WIB`,
        'Dhuhr': `☀️ Waktu shalat *Dzuhur* telah tiba\n\nKota: ${city}\nWaktu: ${time} WIB`,
        'Asr': `🌤️ Waktu shalat *Ashar* telah tiba\n\nKota: ${city}\nWaktu: ${time} WIB`,
        'Maghrib': `🌆 Waktu shalat *Maghrib* telah tiba\n\nKota: ${city}\nWaktu: ${time} WIB`,
        'Isha': `🌙 Waktu shalat *Isya* telah tiba\n\nKota: ${city}\nWaktu: ${time} WIB`
    };

    return messages[prayerName] || `Waktu shalat telah tiba\n\nKota: ${city}\nWaktu: ${time} WIB`;
}

// Fungsi untuk mengubah format waktu (HH:MM) ke dalam cache key untuk setiap hari
function getCacheKey(city) {
    const now = new Date();
    const dateStr = now.toISOString().split('T')[0];
    return `${city}_${dateStr}`;
}

// Fungsi untuk mendapatkan cache prayer times (berlaku sepanjang hari yang sama)
function getCachedPrayerTimes(city) {
    const db = readDatabase();
    if (!db.cache) {
        db.cache = {};
    }

    const cacheKey = getCacheKey(city);
    const cached = db.cache[cacheKey];

    // Cache berlaku selama tanggalnya cocok (cacheKey berakhiran YYYY-MM-DD hari ini)
    if (cached && cached.data) {
        return cached.data;
    }

    return null;
}

// Fungsi untuk menyimpan prayer times ke cache
function cachePrayerTimes(city, data) {
    const db = readDatabase();
    if (!db.cache) {
        db.cache = {};
    }

    const cacheKey = getCacheKey(city);
    db.cache[cacheKey] = {
        data: data,
        timestamp: new Date().toISOString()
    };

    writeDatabase(db);
}

// Fungsi untuk cleanup cache lama (lebih dari 7 hari)
function cleanupOldCache() {
    try {
        const db = readDatabase();
        if (!db.cache) {
            return;
        }

        const sevenDaysAgo = new Date(Date.now() - 7 * 24 * 60 * 60 * 1000).toISOString().split('T')[0];
        let deletedCount = 0;

        // Iterate through cache keys dan hapus yang lebih lama dari 7 hari
        Object.keys(db.cache).forEach(key => {
            // Format key: "city_YYYY-MM-DD"
            const dateInKey = key.split('_').pop();
            
            if (dateInKey && dateInKey < sevenDaysAgo) {
                delete db.cache[key];
                deletedCount++;
            }
        });

        if (deletedCount > 0) {
            writeDatabase(db);
            console.log(`🧹 Cleanup cache: ${deletedCount} cache(s) lama dihapus`);
        }
    } catch (error) {
        console.error('Error in cleanupOldCache:', error.message);
    }
}

// Fungsi untuk cek apakah sudah dikirim notifikasi hari ini
function hasNotificationSentToday(phoneNumber, city, prayerName) {
    const db = readDatabase();
    if (!db.sentNotifications) {
        db.sentNotifications = [];
    }

    const now = new Date();
    const today = now.toISOString().split('T')[0];
    const key = `${phoneNumber}_${city}_${prayerName}_${today}`;

    return db.sentNotifications.includes(key);
}

// Fungsi untuk tandai bahwa notifikasi sudah dikirim
function markNotificationSent(phoneNumber, city, prayerName) {
    const db = readDatabase();
    if (!db.sentNotifications) {
        db.sentNotifications = [];
    }

    const now = new Date();
    const today = now.toISOString().split('T')[0];
    const key = `${phoneNumber}_${city}_${prayerName}_${today}`;

    if (!db.sentNotifications.includes(key)) {
        db.sentNotifications.push(key);

        // Bersihkan notifikasi lama (lebih dari 7 hari)
        const sevenDaysAgo = new Date(Date.now() - 7 * 24 * 60 * 60 * 1000).toISOString().split('T')[0];
        db.sentNotifications = db.sentNotifications.filter(notification => {
            const notifDate = notification.split('_').pop();
            return notifDate >= sevenDaysAgo;
        });

        writeDatabase(db);
    }
}

// Fungsi untuk mendapatkan waktu saat ini dalam format HH:MM
function getCurrentTime() {
    const now = new Date();
    return `${now.getHours().toString().padStart(2, '0')}:${now.getMinutes().toString().padStart(2, '0')}`;
}

// Helper: Hitung selisih menit (currentTime - prayerTime)
function getMinutesDiff(timeCurrent, timeTarget) {
    if (!timeCurrent || !timeTarget) return 999;
    const [hCur, mCur] = timeCurrent.split(':').map(Number);
    const [hTar, mTar] = timeTarget.split(':').map(Number);
    return (hCur * 60 + mCur) - (hTar * 60 + mTar);
}

// Fungsi untuk cek dan kirim notifikasi
async function checkAndSendNotifications(getClient) {
    try {
        const subscribers = getAllActiveSubscribers();

        if (subscribers.length === 0) {
            return; // Tidak ada subscriber
        }

        const currentTime = getCurrentTime();
        const citiesMap = new Map();

        // Group subscribers by city
        subscribers.forEach(sub => {
            if (!citiesMap.has(sub.city)) {
                citiesMap.set(sub.city, []);
            }
            citiesMap.get(sub.city).push(sub);
        });

        // Cek setiap kota
        for (const [city, citySubscribers] of citiesMap) {
            try {
                let prayerTimes = getCachedPrayerTimes(city);

                if (!prayerTimes) {
                    prayerTimes = await getPrayerSchedule(city);
                    if (!prayerTimes) {
                        console.log(`Gagal mendapatkan jadwal shalat untuk kota/wilayah ${city}`);
                        continue;
                    }
                    cachePrayerTimes(city, prayerTimes);
                }

                // Cek setiap waktu shalat
                const prayerNames = ['Fajr', 'Dhuhr', 'Asr', 'Maghrib', 'Isha'];

                for (const prayerName of prayerNames) {
                    const prayerTime = prayerTimes[prayerName];
                    const diffMinutes = getMinutesDiff(currentTime, prayerTime);

                    // Toleransi 15 menit: waktu adzan sudah tiba dan belum lewat 15 menit
                    // Mencegah terlewat jika HP Android sempat sleep/doze atau cron tertunda
                    if (diffMinutes >= 0 && diffMinutes <= 15) {
                        // Kirim ke semua subscriber di kota ini
                        for (const sub of citySubscribers) {
                            const phoneNumber = sub.phoneNumber;
                            const targetAccountId = sub.accountId;
                            const client = typeof getClient === 'function' ? getClient(targetAccountId) : getClient;

                            if (!client || !client.info) {
                                console.warn(`Client untuk akun '${targetAccountId}' belum siap, melewati notifikasi ke ${phoneNumber}`);
                                continue;
                            }

                            if (!hasNotificationSentToday(phoneNumber, city, prayerName)) {
                                try {
                                    const originalCityName = sub.city || city;
                                    const message = formatPrayerMessage(prayerName, originalCityName, prayerTime);
                                    const formattedNumber = phoneNumber.includes('@') ? phoneNumber : phoneNumber + '@c.us';

                                    await client.sendMessage(formattedNumber, message);
                                    markNotificationSent(phoneNumber, city, prayerName);

                                    console.log(`[${new Date().toLocaleTimeString('id-ID')}] Notifikasi ${prayerName} via [${targetAccountId || 'default'}] terkirim ke ${formattedNumber} untuk kota/wilayah ${city} (diff: ${diffMinutes}m)`);
                                } catch (error) {
                                    console.error(`Gagal mengirim notifikasi ke ${phoneNumber}:`, error.message);
                                }
                            }
                        }
                    }
                }
            } catch (error) {
                console.error(`Error processing city ${city}:`, error.message);
            }
        }
    } catch (error) {
        console.error('Error in checkAndSendNotifications:', error);
    }
}

// Fungsi untuk mulai scheduling
function startPrayerNotificationSchedule(getClient) {
    // Cek setiap menit untuk kirim notifikasi
    cron.schedule('* * * * *', async () => {
        await checkAndSendNotifications(getClient);
    });

    // Cleanup cache setiap hari jam 00:00 (tengah malam)
    cron.schedule('0 0 * * *', () => {
        console.log('🧹 Memulai cleanup cache...');
        cleanupOldCache();
    });

    console.log('✅ Prayer notification scheduler dimulai');
}

// Fungsi untuk test manual (kirim notifikasi sekarang untuk testing)
async function testSendNotification(client, prayerName = 'Dhuhr') {
    try {
        const subscribers = getAllActiveSubscribers();

        if (subscribers.length === 0) {
            console.log('❌ Tidak ada subscriber untuk test');
            return;
        }

        // Group by city
        const citiesMap = new Map();
        subscribers.forEach(sub => {
            if (!citiesMap.has(sub.city)) {
                citiesMap.set(sub.city, []);
            }
            citiesMap.get(sub.city).push(sub.phoneNumber);
        });

        // Send test notification
        for (const [city, phoneNumbers] of citiesMap) {
            try {
                let prayerTimes = getCachedPrayerTimes(city);

                if (!prayerTimes) {
                    prayerTimes = await getPrayerSchedule(city);
                    if (!prayerTimes) {
                        console.log(`❌ Gagal mendapatkan jadwal shalat untuk ${city}`);
                        continue;
                    }
                    cachePrayerTimes(city, prayerTimes);
                }

                const prayerTime = prayerTimes[prayerName];

                for (const phoneNumber of phoneNumbers) {
                    try {
                        const subscriberList = getAllActiveSubscribers();
                        const originalCityName = subscriberList.find(sub =>
                            sub.phoneNumber === phoneNumber && sub.city.toLowerCase() === city.toLowerCase()
                        )?.city || city;

                        const message = formatPrayerMessage(prayerName, originalCityName, prayerTime);
                        const formattedNumber = phoneNumber.includes('@') ? phoneNumber : phoneNumber + '@c.us';

                        await client.sendMessage(formattedNumber, message);

                        console.log(`✅ [TEST] Notifikasi ${prayerName} terkirim ke ${formattedNumber} untuk ${city}`);
                    } catch (error) {
                        console.error(`❌ [TEST] Gagal mengirim notifikasi ke ${phoneNumber}:`, error.message);
                    }
                }
            } catch (error) {
                console.error(`❌ [TEST] Error processing city ${city}:`, error.message);
            }
        }
    } catch (error) {
        console.error('❌ [TEST] Error in testSendNotification:', error);
    }
}

module.exports = {
    startPrayerNotificationSchedule,
    checkAndSendNotifications,
    testSendNotification,
    cleanupOldCache
};

const axios = require('axios');
const { PRAYER_TIME_ADJUSTMENTS, PRAYER_API_SETTINGS } = require('../config/api');

// Built-in coordinates untuk kota-kota besar di Indonesia (instan, anti-timeout, zero-network)
const KNOWN_COORDINATES = {
    'bogor': { latitude: -6.595, longitude: 106.816 },
    'kabupaten bogor': { latitude: -6.48, longitude: 106.82 },
    'kab. bogor': { latitude: -6.48, longitude: 106.82 },
    'kota bogor': { latitude: -6.595, longitude: 106.816 },
    'jakarta': { latitude: -6.2088, longitude: 106.8456 },
    'jakarta pusat': { latitude: -6.1805, longitude: 106.8284 },
    'jakarta selatan': { latitude: -6.2615, longitude: 106.8106 },
    'jakarta barat': { latitude: -6.1683, longitude: 106.7588 },
    'jakarta timur': { latitude: -6.2250, longitude: 106.9004 },
    'jakarta utara': { latitude: -6.1384, longitude: 106.8640 },
    'depok': { latitude: -6.4025, longitude: 106.7942 },
    'tangerang': { latitude: -6.1783, longitude: 106.6319 },
    'tangerang selatan': { latitude: -6.2888, longitude: 106.7179 },
    'tangsel': { latitude: -6.2888, longitude: 106.7179 },
    'bekasi': { latitude: -6.2383, longitude: 106.9756 },
    'bandung': { latitude: -6.9175, longitude: 107.6191 },
    'semarang': { latitude: -6.9667, longitude: 110.4167 },
    'surabaya': { latitude: -7.2575, longitude: 112.7521 },
    'yogyakarta': { latitude: -7.7956, longitude: 110.3695 },
    'jogja': { latitude: -7.7956, longitude: 110.3695 },
    'solo': { latitude: -7.5755, longitude: 110.8243 },
    'surakarta': { latitude: -7.5755, longitude: 110.8243 },
    'malang': { latitude: -7.9666, longitude: 112.6326 },
    'cirebon': { latitude: -6.7320, longitude: 108.5523 },
    'serang': { latitude: -6.1104, longitude: 106.1640 },
    'sukabumi': { latitude: -6.9277, longitude: 106.9300 },
    'tasikmalaya': { latitude: -7.3274, longitude: 108.2207 },
    'medan': { latitude: 3.5952, longitude: 98.6722 },
    'palembang': { latitude: -2.9761, longitude: 104.7754 },
    'padang': { latitude: -0.9471, longitude: 100.4172 },
    'pekanbaru': { latitude: 0.5071, longitude: 101.4478 },
    'lampung': { latitude: -5.4500, longitude: 105.2667 },
    'bandar lampung': { latitude: -5.4500, longitude: 105.2667 },
    'denpasar': { latitude: -8.6705, longitude: 115.2126 },
    'bali': { latitude: -8.6705, longitude: 115.2126 },
    'makassar': { latitude: -5.1477, longitude: 119.4327 },
    'banjarmasin': { latitude: -3.3167, longitude: 114.5901 },
    'samarinda': { latitude: -0.5022, longitude: 117.1536 },
    'balikpapan': { latitude: -1.2654, longitude: 116.8312 },
    'pontianak': { latitude: -0.0263, longitude: 109.3425 },
    'manado': { latitude: 1.4748, longitude: 124.8421 },
    'mataram': { latitude: -8.5833, longitude: 116.1167 },
    'lombok': { latitude: -8.5833, longitude: 116.1167 },
    'aceh': { latitude: 5.5483, longitude: 95.3238 },
    'banda aceh': { latitude: 5.5483, longitude: 95.3238 }
};

// Fungsi untuk menyesuaikan waktu shalat
function adjustTime(time, minutes) {
    if (!time) return '00:00';
    const [hours, mins] = time.split(':').map(Number);
    let totalMinutes = hours * 60 + mins + (minutes || 0);
    if (totalMinutes < 0) totalMinutes += 24 * 60;
    const newHours = Math.floor(totalMinutes / 60) % 24;
    const newMins = totalMinutes % 60;
    return `${newHours.toString().padStart(2, '0')}:${newMins.toString().padStart(2, '0')}`;
}

// Fungsi untuk mendapatkan koordinat dari nama kota
async function getCityCoordinates(city) {
    if (!city) return null;
    const normalized = city.toLowerCase().trim();

    // 1. Cek koordinat lokal terlebih dahulu
    if (KNOWN_COORDINATES[normalized]) {
        return KNOWN_COORDINATES[normalized];
    }

    // 2. Fallback: Coba Aladhan timingsByCity (Aladhan menyediakan koordinat di metadata)
    try {
        const aladhanResponse = await axios.get('https://api.aladhan.com/v1/timingsByCity', {
            params: {
                city: city,
                country: 'Indonesia',
                method: 20
            },
            timeout: 5000
        });

        if (aladhanResponse.data?.data?.meta) {
            return {
                latitude: aladhanResponse.data.data.meta.latitude,
                longitude: aladhanResponse.data.data.meta.longitude
            };
        }
    } catch (e) {
        // Lanjutkan ke fallback berikutnya
    }

    // 3. Fallback: Nominatim OpenStreetMap dengan try/catch terisolasi dan timeout pendek
    try {
        const nominatimResponse = await axios.get('https://nominatim.openstreetmap.org/search', {
            params: {
                q: `${city}, Indonesia`,
                format: 'json',
                limit: 1
            },
            timeout: 4000,
            headers: {
                'User-Agent': 'Mozilla/5.0 (compatible; wa-bot/1.0)'
            }
        });

        if (nominatimResponse.data && nominatimResponse.data.length > 0) {
            const result = nominatimResponse.data[0];
            return {
                latitude: parseFloat(result.lat),
                longitude: parseFloat(result.lon)
            };
        }
    } catch (e) {
        // Nominatim sering diblokir provider seluler, abaikan error ini
    }

    return null;
}

// Fallback: Ambil jadwal shalat via MyQuran API (Kemenag RI)
async function getScheduleFromMyQuran(city) {
    try {
        const searchRes = await axios.get(`https://api.myquran.com/v2/sholat/kota/cari/${encodeURIComponent(city)}`, {
            timeout: 5000
        });

        const cities = searchRes.data?.data;
        if (!cities || cities.length === 0) return null;

        const cityId = cities[0].id;
        const now = new Date();
        const year = now.getFullYear();
        const month = String(now.getMonth() + 1).padStart(2, '0');
        const day = String(now.getDate()).padStart(2, '0');

        const schedRes = await axios.get(`https://api.myquran.com/v2/sholat/jadwal/${cityId}/${year}/${month}/${day}`, {
            timeout: 5000
        });

        const jadwal = schedRes.data?.data?.jadwal;
        if (!jadwal) return null;

        return {
            Fajr: jadwal.subuh,
            Sunrise: jadwal.terbit,
            Dhuhr: jadwal.dzuhur,
            Asr: jadwal.ashar,
            Maghrib: jadwal.maghrib,
            Isha: jadwal.isya,
            rawData: {
                date: {
                    readable: jadwal.tanggal,
                    hijri: { day: '', month: { en: '' }, year: '' }
                }
            }
        };
    } catch (err) {
        console.warn(`[MyQuran] Gagal mengambil jadwal alternatif untuk ${city}:`, err.message);
        return null;
    }
}

// Fungsi utama untuk mendapatkan jadwal shalat dari API
async function getPrayerSchedule(city) {
    try {
        // 1. Ambil koordinat kota
        const coords = await getCityCoordinates(city);

        if (coords) {
            const now = new Date();
            const day = String(now.getDate()).padStart(2, '0');
            const month = String(now.getMonth() + 1).padStart(2, '0');
            const year = now.getFullYear();

            // Fetch jadwal Aladhan via koordinat
            const response = await axios.get(
                `https://api.aladhan.com/v1/timings/${day}-${month}-${year}`,
                {
                    params: {
                        latitude: coords.latitude,
                        longitude: coords.longitude,
                        method: PRAYER_API_SETTINGS.method,
                        methodSettings: PRAYER_API_SETTINGS.methodSettings
                    },
                    timeout: 7000
                }
            );

            const prayerData = response.data?.data;
            if (prayerData?.timings) {
                const timings = prayerData.timings;
                return {
                    Fajr: adjustTime(timings.Fajr, PRAYER_TIME_ADJUSTMENTS.Fajr),
                    Sunrise: adjustTime(timings.Sunrise, PRAYER_TIME_ADJUSTMENTS.Sunrise),
                    Dhuhr: adjustTime(timings.Dhuhr, PRAYER_TIME_ADJUSTMENTS.Dhuhr),
                    Asr: adjustTime(timings.Asr, PRAYER_TIME_ADJUSTMENTS.Asr),
                    Maghrib: adjustTime(timings.Maghrib, PRAYER_TIME_ADJUSTMENTS.Maghrib),
                    Isha: adjustTime(timings.Isha, PRAYER_TIME_ADJUSTMENTS.Isha),
                    rawData: prayerData
                };
            }
        }
    } catch (error) {
        console.warn(`[Aladhan] Error fetching prayer schedule for ${city}:`, error.message);
    }

    // 2. Fallback cadangan: Gunakan API MyQuran Kemenag jika Aladhan / koordinat terkendala
    const myQuranSchedule = await getScheduleFromMyQuran(city);
    if (myQuranSchedule) {
        console.log(`[PrayerSchedule] Menggunakan jadwal cadangan MyQuran Kemenag untuk ${city}`);
        return myQuranSchedule;
    }

    console.error(`Jadwal shalat tidak dapat ditemukan untuk kota: ${city}`);
    return null;
}

// Fungsi untuk format tanggal
function formatDate() {
    const now = new Date();
    const day = String(now.getDate()).padStart(2, '0');
    const month = String(now.getMonth() + 1).padStart(2, '0');
    const year = now.getFullYear();
    return { day, month, year, date: now };
}

module.exports = {
    adjustTime,
    getCityCoordinates,
    getPrayerSchedule,
    formatDate
};

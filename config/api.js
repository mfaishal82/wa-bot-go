require('dotenv').config();
const ImageKit = require('imagekit');

const API_BASE_URL = process.env.API_URL;

// ImageKit configuration
let imagekit = null;
if (process.env.IMAGEKIT_PUBLIC_KEY && process.env.IMAGEKIT_PRIVATE_KEY && process.env.IMAGEKIT_URL_ENDPOINT) {
    try {
        imagekit = new ImageKit({
            publicKey: process.env.IMAGEKIT_PUBLIC_KEY,
            privateKey: process.env.IMAGEKIT_PRIVATE_KEY,
            urlEndpoint: process.env.IMAGEKIT_URL_ENDPOINT
        });
    } catch (e) {
        console.warn('Gagal inisialisasi ImageKit:', e.message);
    }
}

// Prayer time adjustment settings (in minutes)
// Berdasarkan Kementerian Agama RI
const PRAYER_TIME_ADJUSTMENTS = {
    Fajr: 2,          // +2 menit
    Sunrise: -3,      // -3 menit
    Dhuhr: 3,         // +3 menit
    Asr: 0,           // +1 menit
    Maghrib: 2,       // +2 menit
    Isha: 1           // +1 menit
};

// Prayer API settings
const PRAYER_API_SETTINGS = {
    method: 99,
    methodSettings: '20,null,18'  // Fajr angle 20°, Isha angle 18°
};

module.exports = {
    API_BASE_URL,
    PRAYER_TIME_ADJUSTMENTS,
    PRAYER_API_SETTINGS,
    imagekit
};

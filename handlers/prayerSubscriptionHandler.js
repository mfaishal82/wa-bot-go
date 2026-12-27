const fs = require('fs');
const path = require('path');

const DB_PATH = path.join(__dirname, '../data/prayerSubscribers.json');
const DATA_DIR = path.dirname(DB_PATH);

// Fungsi untuk memastikan directory ada
function ensureDirectoryExists() {
    if (!fs.existsSync(DATA_DIR)) {
        fs.mkdirSync(DATA_DIR, { recursive: true });
    }
}

// Fungsi untuk membaca database dengan retry
function readDatabase() {
    try {
        ensureDirectoryExists(); // Pastikan folder ada

        if (!fs.existsSync(DB_PATH)) {
            const initialData = { subscribers: [], sentNotifications: [], cache: {} };
            fs.writeFileSync(DB_PATH, JSON.stringify(initialData, null, 2));
            return initialData;
        }
        const data = fs.readFileSync(DB_PATH, 'utf8');
        return JSON.parse(data);
    } catch (error) {
        console.error('Error reading database:', error.message);
        return { subscribers: [], sentNotifications: [], cache: {} };
    }
}

// Fungsi untuk menulis database dengan atomic write
function writeDatabase(data) {
    try {
        ensureDirectoryExists(); // Pastikan folder ada

        const tempPath = DB_PATH + '.tmp';
        fs.writeFileSync(tempPath, JSON.stringify(data, null, 2));
        fs.renameSync(tempPath, DB_PATH);
        return true;
    } catch (error) {
        console.error('Error writing database:', error.message);
        return false;
    }
}

// Fungsi untuk menambah subscriber dengan validasi
function addSubscriber(phoneNumber, city, accountId) {
    try {
        // Validasi input
        if (!phoneNumber || !city) {
            return { success: false, message: 'Nomor telepon dan nama kota tidak boleh kosong' };
        }

        const db = readDatabase();

        // Normalize city name untuk perbandingan case-insensitive
        const normalizedCity = city.toLowerCase().trim();

        // Normalize phone number untuk perbandingan konsisten
        // Extract phone number tanpa @c.us atau @g.us untuk comparison
        const phoneNumberNormalized = phoneNumber.replace(/@c\.us|@g\.us/, '');

        // Cek apakah sudah ada subscriber dengan nomor (tanpa @) dan kota yang sama
        // Ini memastikan tidak ada duplikat subscribe untuk kota yang sama, baik personal maupun grup
        const exists = db.subscribers.some(sub => {
            const existingPhoneNormalized = sub.phoneNumber.replace(/@c\.us|@g\.us/, '');
            return existingPhoneNormalized === phoneNumberNormalized && sub.city.toLowerCase() === normalizedCity;
        });

        if (exists) {
            return { success: false, message: `Anda sudah pernah berlangganan notifikasi shalat untuk kota/wilayah *${city}*` };
        }

        db.subscribers.push({
            phoneNumber: phoneNumber,
            city: city,
            accountId: accountId || 'default',
            subscribedAt: new Date().toISOString(),
            active: true
        });

        if (writeDatabase(db)) {
            return { success: true, message: `Berhasil berlangganan notifikasi shalat untuk kota/wilayah *${city}*` };
        } else {
            return { success: false, message: 'Gagal menyimpan data subscriber' };
        }
    } catch (error) {
        console.error('Error in addSubscriber:', error.message);
        return { success: false, message: 'Terjadi kesalahan saat memproses subscribe' };
    }
}

// Fungsi untuk menghapus subscriber dengan validasi
function removeSubscriber(phoneNumber, city) {
    try {
        // Validasi input
        if (!phoneNumber || !city) {
            return { success: false, message: 'Nomor telepon dan nama kota tidak boleh kosong' };
        }

        const db = readDatabase();

        // Normalize city name untuk perbandingan case-insensitive
        const normalizedCity = city.toLowerCase().trim();

        // Normalize phone number untuk perbandingan konsisten
        const phoneNumberNormalized = phoneNumber.replace(/@c\.us|@g\.us/, '');

        const initialLength = db.subscribers.length;
        db.subscribers = db.subscribers.filter(sub => {
            const existingPhoneNormalized = sub.phoneNumber.replace(/@c\.us|@g\.us/, '');
            return !(existingPhoneNormalized === phoneNumberNormalized && sub.city.toLowerCase() === normalizedCity);
        });

        if (db.subscribers.length < initialLength) {
            if (writeDatabase(db)) {
                return { success: true, message: `Berhasil berhenti berlangganan notifikasi shalat untuk kota/wilayah *${city}*` };
            }
        }

        return { success: false, message: `Tidak ditemukan langganan untuk kota/wilayah *${city}*` };
    } catch (error) {
        console.error('Error in removeSubscriber:', error.message);
        return { success: false, message: 'Terjadi kesalahan saat memproses unsubscribe' };
    }
}

// Fungsi untuk mendapatkan semua subscriber dari user
function getSubscribersByPhone(phoneNumber) {
    try {
        if (!phoneNumber) return [];
        const db = readDatabase();
        // Normalize untuk comparison - handle both @c.us dan @g.us format
        const phoneNumberNormalized = phoneNumber.replace(/@c\.us|@g\.us/, '');
        return db.subscribers.filter(sub => {
            const subPhoneNormalized = sub.phoneNumber.replace(/@c\.us|@g\.us/, '');
            return subPhoneNormalized === phoneNumberNormalized && sub.active;
        });
    } catch (error) {
        console.error('Error in getSubscribersByPhone:', error.message);
        return [];
    }
}

// Fungsi untuk mendapatkan semua subscriber yang aktif
function getAllActiveSubscribers() {
    try {
        const db = readDatabase();
        return db.subscribers.filter(sub => sub.active);
    } catch (error) {
        console.error('Error in getAllActiveSubscribers:', error.message);
        return [];
    }
}

module.exports = {
    addSubscriber,
    removeSubscriber,
    getSubscribersByPhone,
    getAllActiveSubscribers,
    readDatabase,
    writeDatabase
};

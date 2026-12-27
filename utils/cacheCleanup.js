const fs = require('fs');
const path = require('path');
const cron = require('node-cron');

const AUTH_DIR = path.join(__dirname, '../.wwebjs_auth');
const TEMP_DIR = path.join(__dirname, '../temp');

// Target folder cache yang aman dihapus di Chromium tanpa merusak login (IndexedDB & LocalStorage tetap aman)
const SAFE_CACHE_PATTERNS = [
    'Cache',
    'Code Cache',
    'GPUCache',
    'DawnGraphiteCache',
    'DawnWebGPUCache',
    'AutofillAiModelCache'
];

/**
 * Hapus isi direktori secara rekursif
 */
function cleanDirectory(dirPath) {
    if (!fs.existsSync(dirPath)) return;
    try {
        const files = fs.readdirSync(dirPath);
        for (const file of files) {
            const curPath = path.join(dirPath, file);
            try {
                if (fs.lstatSync(curPath).isDirectory()) {
                    cleanDirectory(curPath);
                    fs.rmdirSync(curPath);
                } else {
                    fs.unlinkSync(curPath);
                }
            } catch (err) {
                // Abaikan file yang sedang di-lock oleh Chromium
            }
        }
    } catch (err) {
        // Abaikan error read directory
    }
}

/**
 * Membersihkan cache browser Chromium dan file temporary
 */
function cleanupBrowserCache() {
    console.log('🧹 [Auto-Cleanup] Memulai pembersihan cache browser Chromium...');
    let cleanedDirs = 0;

    // 1. Bersihkan cache di seluruh session (session-bot1, session-bot2, dll.)
    if (fs.existsSync(AUTH_DIR)) {
        try {
            const sessions = fs.readdirSync(AUTH_DIR);
            for (const session of sessions) {
                if (!session.startsWith('session')) continue;
                const defaultDir = path.join(AUTH_DIR, session, 'Default');
                if (!fs.existsSync(defaultDir)) continue;

                for (const cacheName of SAFE_CACHE_PATTERNS) {
                    const targetCachePath = path.join(defaultDir, cacheName);
                    if (fs.existsSync(targetCachePath)) {
                        cleanDirectory(targetCachePath);
                        cleanedDirs++;
                    }
                }
            }
        } catch (err) {
            console.error('⚠️ [Auto-Cleanup] Gagal scan folder auth:', err.message);
        }
    }

    // 2. Bersihkan file di folder temp
    if (fs.existsSync(TEMP_DIR)) {
        cleanDirectory(TEMP_DIR);
    }

    console.log(`✅ [Auto-Cleanup] Selesai membersihkan ${cleanedDirs} folder cache Chromium.`);
}

/**
 * Menjalankan jadwal otomatis pembersihan cache setiap hari pukul 03.00 WIB
 */
function startCacheCleanupSchedule() {
    // Jadwalkan setiap hari jam 03:00 pagi
    cron.schedule('0 3 * * *', () => {
        cleanupBrowserCache();
    });

    console.log('⏱️ [Auto-Cleanup] Scheduler pembersihan cache aktif (harian jam 03:00 WIB).');
}

module.exports = {
    cleanupBrowserCache,
    startCacheCleanupSchedule
};

const { testSendNotification } = require('../services/prayerNotificationService');

function setupPrayerRoutes(app, getClient) {
    // GET /test-prayer-notification - Test notifikasi shalat
    // Query: ?account= - opsional, pilih akun (default: akun pertama yang dikonfigurasi)
    app.get('/test-prayer-notification', async (req, res) => {
        const targetAccount = typeof req.query.account === 'string' ? req.query.account.trim() : req.query.account;
        const client = getClient(targetAccount);
        if (!client) {
            return res.status(404).json({ error: `Akun '${req.query.account}' tidak ditemukan` });
        }
        if (!client.info) {
            return res.status(503).json({ error: 'Client belum siap' });
        }

        try {
            const prayerName = req.query.prayer || 'Dhuhr';
            const validPrayers = ['Fajr', 'Dhuhr', 'Asr', 'Maghrib', 'Isha'];
            
            if (!validPrayers.includes(prayerName)) {
                return res.status(400).json({ 
                    error: 'Prayer name tidak valid', 
                    validPrayers: validPrayers,
                    usage: 'GET /test-prayer-notification?prayer=Dhuhr'
                });
            }

            console.log(`\n🔔 [TESTING] Manual test untuk notifikasi ${prayerName} via [${targetAccount || 'default'}]`);
            await testSendNotification(client, prayerName);

            res.json({
                success: true,
                message: `Test notifikasi ${prayerName} sedang dikirim...`,
                prayer: prayerName
            });
        } catch (error) {
            console.error('Error in test-prayer-notification:', error.message);
            res.status(500).json({ error: 'Gagal mengirim test notifikasi' });
        }
    });

    // POST /test-prayer-notification - Test notifikasi shalat (alternative)
    app.post('/test-prayer-notification', async (req, res) => {
        const { prayerName, account } = req.body;
        const targetAccount = typeof account === 'string' ? account.trim() : account;
        const client = getClient(targetAccount);
        if (!client) {
            return res.status(404).json({ error: `Akun '${account}' tidak ditemukan` });
        }
        if (!client.info) {
            return res.status(503).json({ error: 'Client belum siap' });
        }

        try {
            const prayer = prayerName || 'Dhuhr';
            const validPrayers = ['Fajr', 'Dhuhr', 'Asr', 'Maghrib', 'Isha'];
            
            if (!validPrayers.includes(prayer)) {
                return res.status(400).json({ 
                    error: 'Prayer name tidak valid', 
                    validPrayers: validPrayers
                });
            }

            console.log(`\n🔔 [TESTING] Manual test untuk notifikasi ${prayer} via [${targetAccount || 'default'}]`);
            await testSendNotification(client, prayer);

            res.json({
                success: true,
                message: `Test notifikasi ${prayer} telah dikirim`,
                prayer: prayer
            });
        } catch (error) {
            console.error('Error in test-prayer-notification:', error.message);
            res.status(500).json({ error: 'Gagal mengirim test notifikasi' });
        }
    });
}

module.exports = { setupPrayerRoutes };
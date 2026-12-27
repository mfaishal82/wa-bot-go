function setupMessageRoutes(app, getClient, listAccountIds) {
    // GET /accounts - Daftar akun WhatsApp yang terkonfigurasi dan status siapnya
    app.get('/accounts', (req, res) => {
        const accounts = listAccountIds().map(id => ({
            id,
            ready: Boolean(getClient(id).info)
        }));
        res.json(accounts);
    });

    // POST /send-message - Kirim pesan ke nomor tertentu
    // Body: { number, message, account? } - account merujuk ke id di GET /accounts,
    // dan boleh dikosongkan untuk memakai akun default (akun pertama yang dikonfigurasi)
    app.post('/send-message', async (req, res) => {
        const { number, message, account } = req.body;
        const targetAccount = typeof account === 'string' ? account.trim() : account;
        const client = getClient(targetAccount);
        if (!client) {
            return res.status(404).json({ error: `Akun '${account}' tidak ditemukan` });
        }
        if (!client.info) {
            return res.status(503).json({ error: 'Client belum siap' });
        }

        if (!number || !message) {
            return res.status(400).json({ error: 'Nomor dan pesan wajib diisi' });
        }

        try {
            let digits = number.replace(/[^0-9]/g, '');
            if (digits.startsWith('0')) {
                digits = '62' + digits.slice(1);
            }
            const formattedNumber = digits + '@c.us';
            const sentMsg = await client.sendMessage(formattedNumber, message);

            res.json({
                success: true,
                messageId: sentMsg?.id?._serialized ?? null,
                timestamp: sentMsg?.timestamp ?? null
            });
        } catch (error) {
            console.error('Error sending message:', error.message);
            res.status(500).json({ error: 'Gagal mengirim pesan' });
        }
    });

    // GET /get-groups - Dapatkan daftar semua grup
    // Query: ?account= - opsional, sama seperti account di /send-message
    app.get('/get-groups', async (req, res) => {
        const targetAccount = typeof req.query.account === 'string' ? req.query.account.trim() : req.query.account;
        const client = getClient(targetAccount);
        if (!client) {
            return res.status(404).json({ error: `Akun '${req.query.account}' tidak ditemukan` });
        }
        if (!client.info) {
            return res.status(503).json({ error: 'Client belum siap' });
        }

        try {
            const chats = await client.getChats();
            const groups = chats.filter(chat => chat.isGroup);

            res.json(groups.map(group => ({
                id: group.id._serialized,
                name: group.name,
                participants: group.participants.length
            })));
        } catch (error) {
            console.error('Error getting groups:', error.message);
            res.status(500).json({ error: 'Gagal mengambil daftar grup' });
        }
    });
}

module.exports = { setupMessageRoutes };

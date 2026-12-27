const { imagekit } = require('../config/api');
const { MessageMedia } = require('whatsapp-web.js');

// Session storage untuk upload mode: Map keyed by `${accountId}:${chatId}`
const uploadSessions = new Map();

// Helper to make session key per-account
function getSessionKey(accountId, chatId) {
    return `${accountId || 'default'}:${chatId}`;
}

// Timeout untuk auto-cleanup session (5 menit)
const SESSION_TIMEOUT = 5 * 60 * 1000;

/**
 * Upload image ke ImageKit
 * @param {string} base64Data - Image base64 string
 * @param {string} fileName - Nama file
 * @param {string} folder - Folder path
 * @returns {Promise<Object>} - Upload result dengan URL
 */
async function uploadToImageKit(base64Data, fileName, folder) {
    try {
        if (!imagekit) {
            console.warn('[ImageKit] ImageKit belum dikonfigurasi di .env');
            return {
                success: false,
                error: 'ImageKit belum dikonfigurasi di .env'
            };
        }

        // Validate base64 data
        if (!base64Data || base64Data.length === 0) {
            throw new Error('Empty base64 data');
        }

        console.log(`[ImageKit] Uploading ${fileName} to ${folder} (${base64Data.length} chars)`);

        const result = await imagekit.upload({
            file: base64Data, // ImageKit accepts base64 string
            fileName: fileName,
            folder: folder,
            useUniqueFileName: true,
            tags: ['whatsapp-bot', 'user-upload']
        });

        console.log(`[ImageKit] Upload success: ${result.url}`);

        return {
            success: true,
            url: result.url,
            fileId: result.fileId,
            name: result.name,
            size: result.size
        };
    } catch (error) {
        console.error('[ImageKit] Upload error:', error.message);
        return {
            success: false,
            error: error.message
        };
    }
}

/**
 * Format file size
 */
function formatFileSize(bytes) {
    if (bytes < 1024) return bytes + ' B';
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(2) + ' KB';
    return (bytes / (1024 * 1024)).toFixed(2) + ' MB';
}

/**
 * Start upload session untuk user
 */
function startUploadSession(sessionKey, chatId, client) {
    const session = {
        active: true,
        files: [],
        startTime: Date.now(),
        timeoutId: null,
        client: client,
        chatId: chatId
    };

    // Set auto-cleanup timeout
    session.timeoutId = setTimeout(async () => {
        if (uploadSessions.has(sessionKey)) {
            await sendSessionSummary(sessionKey, true);
        }
    }, SESSION_TIMEOUT);

    uploadSessions.set(sessionKey, session);
    return session;
}

/**
 * Finish upload session dan kirim summary
 */
async function finishUploadSession(sessionKey) {
    const session = uploadSessions.get(sessionKey);
    if (!session) return null;

    // Clear timeout
    if (session.timeoutId) {
        clearTimeout(session.timeoutId);
    }

    // Generate summary
    const summary = {
        total: session.files.length,
        files: session.files
    };

    // Cleanup session
    uploadSessions.delete(sessionKey);

    return summary;
}

/**
 * Send session summary to user
 */
async function sendSessionSummary(sessionKey, isTimeout = false) {
    const session = uploadSessions.get(sessionKey);
    if (!session) return;

    const chatId = session.chatId;
    const phoneNumber = chatId.split('@')[0];
    const summary = await finishUploadSession(sessionKey);
    
    if (!summary) return;

    try {
        let summaryText = '';
        
        if (isTimeout) {
            summaryText = '⏱️ *Upload Session Timeout*\n\n';
        } else {
            summaryText = '📊 *Upload Session Selesai*\n\n';
        }

        if (summary.total === 0) {
            summaryText += 'Tidak ada gambar yang diupload.';
        } else {
            summaryText += `✅ Total: ${summary.total} gambar berhasil diupload\n\n`;
            summaryText += `📁 Folder: ${phoneNumber}\n\n`;
            summaryText += `🔗 *Link Gambar:*\n`;
            
            summary.files.forEach((file, index) => {
                summaryText += `\n${index + 1}. ${file.name}\n`;
                summaryText += `   📊 ${formatFileSize(file.size)}\n`;
                summaryText += `   ${file.url}\n`;
            });
        }

        await session.client.sendMessage(chatId, summaryText);
    } catch (error) {
        console.error('[Upload] Error sending summary:', error);
    }
}

/**
 * Handle upload command - Hybrid mode
 */
async function handleImageKitUpload(client, message, accountId) {
    const chatId = message.from;
    const sessionKey = getSessionKey(accountId, chatId);
    const phoneNumber = chatId.split('@')[0];
    const folder = `/${phoneNumber}`;

    // Check if message has media (image)
    const hasMedia = message.hasMedia;
    const messageBody = message.body.trim();

    // Scenario 1: User ketik /upload (tanpa gambar) -> Start batch session
    if (messageBody.toLowerCase() === '/upload' && !hasMedia) {
        // Check if already in session
        if (uploadSessions.has(sessionKey)) {
            await message.reply('⚠️ Kamu sudah dalam mode upload. Kirim gambar atau ketik /done untuk selesai.');
            return;
        }

        // Start new session
        startUploadSession(sessionKey, chatId, client);
        await message.reply(
            '📤 *Mode Upload Aktif!*\n\n' +
            '✅ Kirim gambar sebanyak yang kamu mau\n' +
            '✅ Ketik /done untuk selesai\n' +
            '✅ Ketik /cancel untuk batalkan\n\n' +
            '⏱️ Session akan otomatis berakhir dalam 5 menit jika tidak ada aktivitas.'
        );
        return;
    }

    // Scenario 2: User kirim gambar dengan caption /upload -> Quick upload
    if (hasMedia && messageBody.toLowerCase() === '/upload') {
        try {
            await message.reply('⏳ Mengupload gambar...');

            // Download media dari WhatsApp
            const media = await message.downloadMedia();
            
            if (!media || !media.mimetype || media.mimetype.indexOf('image') === -1) {
                await message.reply('❌ File harus berupa gambar (jpg, png, gif, dll)');
                return;
            }

            console.log(`[Upload] Media downloaded - mimetype: ${media.mimetype}, data length: ${media.data.length}`);

            // Generate filename
            const timestamp = Date.now();
            const ext = media.mimetype.split('/')[1].replace('jpeg', 'jpg');
            const fileName = `img_${timestamp}.${ext}`;

            // Upload to ImageKit using base64 string directly
            const result = await uploadToImageKit(media.data, fileName, folder);

            if (result.success) {
                await message.reply(
                    '✅ *Gambar berhasil diupload!*\n\n' +
                    `📁 Nama: ${result.name}\n` +
                    `📊 Ukuran: ${formatFileSize(result.size)}\n` +
                    `🔗 Link:\n${result.url}`
                );
            } else {
                await message.reply(`❌ Upload gagal: ${result.error}`);
            }
        } catch (error) {
            console.error('[Upload] Error:', error);
            await message.reply('❌ Terjadi kesalahan saat upload. Coba lagi nanti.');
        }
        return;
    }

    // Scenario 3: User dalam session dan kirim gambar
    const session = uploadSessions.get(sessionKey);
    if (session && session.active && hasMedia) {
        try {
            // Download media
            const media = await message.downloadMedia();
            
            if (!media || !media.mimetype || media.mimetype.indexOf('image') === -1) {
                await message.reply('⚠️ Hanya gambar yang bisa diupload. File diabaikan.');
                return;
            }

            console.log(`[Upload] Batch media - mimetype: ${media.mimetype}, data length: ${media.data.length}`);

            // Generate filename
            const timestamp = Date.now();
            const ext = media.mimetype.split('/')[1].replace('jpeg', 'jpg');
            const fileName = `img_${timestamp}.${ext}`;

            // Upload using base64 string directly
            const result = await uploadToImageKit(media.data, fileName, folder);

            if (result.success) {
                // Add to session files
                session.files.push(result);
                
                await message.reply(`✅ Gambar ${session.files.length} berhasil diupload!`);
            } else {
                await message.reply(`❌ Upload gagal: ${result.error}`);
            }
        } catch (error) {
            console.error('[Upload] Batch error:', error);
            await message.reply('❌ Terjadi kesalahan saat upload gambar ini.');
        }
        return;
    }

    // Scenario 4: User ketik /done -> Finish session
    if (messageBody.toLowerCase() === '/done') {
        if (!session) {
            await message.reply('⚠️ Kamu tidak sedang dalam mode upload.');
            return;
        }

        await sendSessionSummary(sessionKey, false);
        return;
    }

    // Scenario 5: User ketik /cancel -> Cancel session
    if (messageBody.toLowerCase() === '/cancel') {
        if (!session) {
            await message.reply('⚠️ Kamu tidak sedang dalam mode upload.');
            return;
        }

        await finishUploadSession(sessionKey);
        await message.reply('❌ Mode upload dibatalkan.');
        return;
    }
}

/**
 * Check if user is in upload session
 */
function isInUploadSession(chatId, accountId) {
    const sessionKey = getSessionKey(accountId, chatId);
    return uploadSessions.has(sessionKey);
}

module.exports = {
    handleImageKitUpload,
    isInUploadSession
};
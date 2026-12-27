const axios = require('axios');
const { MessageMedia } = require('whatsapp-web.js');

async function handleQRCode(client, message) {
    try {
        // Ambil text dari pesan (hapus command /qr dan spasi)
        const text = message.body.slice(4).trim();
        
        if (!text) {
            await message.reply('❌ Silakan masukkan text atau URL setelah command /qr\n\nContoh:\n/qr https://example.com\n/qr Halo Dunia');
            return;
        }

        console.log('Generating QR code for:', text);
        await message.reply('⏳ QR code sedang dibuat...');

        // Gunakan API qr-server untuk generate QR code
        const encodedText = encodeURIComponent(text);
        const qrImageUrl = `https://api.qrserver.com/v1/create-qr-code/?size=500x500&data=${encodedText}`;

        console.log('QR Code URL:', qrImageUrl);

        try {
            // Download QR code image
            const imageResponse = await axios.get(qrImageUrl, { 
                responseType: 'arraybuffer',
                timeout: 10000
            });

            console.log('QR code image downloaded. Size:', imageResponse.data.length);

            // Convert ke base64
            const imageBuffer = Buffer.from(imageResponse.data, 'binary').toString('base64');

            // Buat MessageMedia
            const media = new MessageMedia('image/png', imageBuffer, `QRCode_${Date.now()}.png`);

            console.log('MessageMedia created');

            // Kirim QR code ke WhatsApp
            await client.sendMessage(message.from, media, { 
                caption: `🔲 QR Code Generated\n\n📝 Text: ${text}`
            });

            console.log('QR code sent successfully!');

        } catch (imageError) {
            console.error('Error downloading/sending QR image:', imageError.message);
            
            // Fallback: Kirim link ke QR code
            await message.reply(`🔲 QR Code dapat diakses di:\n${qrImageUrl}\n\n💡 Atau copy URL di atas ke browser untuk download`);
        }

    } catch (error) {
        console.error('Error in QR code handler:', error.message);
        await message.reply('❌ Maaf, terjadi kesalahan saat membuat QR code. Silakan coba lagi nanti.');
    }
}

module.exports = handleQRCode;
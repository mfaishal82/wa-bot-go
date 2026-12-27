const axios = require('axios');
const { API_BASE_URL } = require('../config/api');
const { makeRequestWithRotation } = require('../utils/rapidApiKeyRotation');

async function handleHaiBot(message) {
    try {
        // Kirim pesan tunggu terlebih dahulu
        await message.reply('Tunggu sebentar, pesan anda sedang diproses oleh AI...');
        
        const text = message.body.toLowerCase().startsWith('/bot') 
            ? message.body.slice(5).trim() 
            : message.body.slice(3).trim();

        const options = {
            method: 'POST',
            url: 'https://chatgpt-42.p.rapidapi.com/conversationgpt4-2',
            headers: {
                'x-rapidapi-host': 'chatgpt-42.p.rapidapi.com',
                'Content-Type': 'application/json'
                // 'x-rapidapi-key' akan di-inject otomatis oleh makeRequestWithRotation
            },
            data: {
                max_tokens: 256,
                messages: [
                    {
                        content: `Anda adalah Amadeus, asisten AI Whatsapp yang selalu menjawab dalam bahasa Indonesia. Berikan jawaban yang sopan, informatif, dan mudah dipahami. Untuk waktu atau tanggal hari ini (jika diperlukan) adalah ${new Date().toLocaleDateString('id-ID', { day: 'numeric', month: 'long', year: 'numeric' })}`,
                        role: 'system'
                    },
                    {
                        content: text,
                        role: 'user'
                    }
                ],
                system_prompt: `Anda adalah Amadeus, asisten AI Whatsapp yang selalu menjawab dalam bahasa Indonesia. Berikan jawaban yang sopan, informatif, dan mudah dipahami. Untuk waktu atau tanggal hari ini (jika diperlukan) adalah ${new Date().toLocaleDateString('id-ID', { day: 'numeric', month: 'long', year: 'numeric' })}`,
                temperature: 0.9,
                top_k: 5,
                top_p: 0.9,
                web_access: false
            }
        };

        const response = await makeRequestWithRotation(options);

        if (response.data && response.data.status && response.data.result) {
            return response.data.result;
        } else {
            return 'Maaf, terjadi kesalahan saat memproses permintaan Anda.';
        }
    } catch (error) {
        console.error('Error detail:', error.response?.data || error.message);
        if (error.response && error.response.status === 429) {
            return 'Maaf, semua API key sudah mencapai batas. Silakan coba lagi nanti.';
        }
        return 'Terjadi kesalahan saat mencoba mendapatkan respon. Silakan coba lagi nanti.';
    }
}

async function handleDrawImage(client, message) {
    try {
        // Kirim pesan tunggu terlebih dahulu
        try {
            await message.reply('Tunggu sebentar, gambar sedang dibuat...');
        } catch (replyError) {
            console.error('Error sending loading reply:', replyError.message);
        }
        
        const prompt = message.body.slice(6).trim(); // Extract the prompt after '/draw '
        
        const options = {
            method: 'POST',
            url: 'https://chatgpt-42.p.rapidapi.com/texttoimage3',
            headers: {
                'x-rapidapi-host': 'chatgpt-42.p.rapidapi.com',
                'Content-Type': 'application/json'
                // 'x-rapidapi-key' akan di-inject otomatis
            },
            data: {
                text: prompt,
                width: 512,
                height: 512,
                steps: 1
            }
        };

        const response = await makeRequestWithRotation(options);
        
        if (response.data && response.data.generated_image) {
            const imageUrl = response.data.generated_image;
            
            // Download image and send as media
            try {
                const imageResponse = await axios.get(imageUrl, { responseType: 'arraybuffer' });
                const base64Image = Buffer.from(imageResponse.data, 'binary').toString('base64');
                const { MessageMedia } = require('whatsapp-web.js');
                const media = new MessageMedia('image/png', base64Image, 'generated_image.png');
                
                await client.sendMessage(message.from, media, {
                    caption: `✅ Gambar berhasil dibuat!\n📝 Prompt: ${prompt}`
                });
                
                console.log('Image sent successfully');
            } catch (sendError) {
                console.error('Error sending image:', sendError.message);
                // Fallback: kirim URL saja
                await message.reply(`✅ Gambar berhasil dibuat!\n📝 Prompt: ${prompt}\n\n🔗 Link: ${imageUrl}`);
            }
        } else {
            await message.reply('❌ Maaf, terjadi kesalahan saat membuat gambar.');
        }
    } catch (error) {
        console.error('Error in handleDrawImage:', error.message);
        try {
            if (error.response && error.response.status === 429) {
                await message.reply('❌ Semua API key sudah mencapai batas. Silakan coba lagi nanti.');
            } else {
                await message.reply('❌ Terjadi kesalahan saat mencoba membuat gambar. Silakan coba lagi nanti.');
            }
        } catch (replyError) {
            console.error('Error sending error reply:', replyError.message);
        }
    }
}

module.exports = { handleHaiBot, handleDrawImage };

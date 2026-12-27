const { makeRequestWithRotation } = require('../utils/rapidApiKeyRotation');

async function handleTwitter(client, message) {
    try {
        const url = message.body;
        
        // Kirim pesan proses terlebih dahulu
        await message.reply('Video sedang diproses...');

        const options = {
            method: 'POST',
            url: 'https://social-download-all-in-one.p.rapidapi.com/v1/social/autolink',
            headers: {
                'x-rapidapi-host': 'social-download-all-in-one.p.rapidapi.com',
                'Content-Type': 'application/json'
                // 'x-rapidapi-key' akan di-inject otomatis
            },
            data: { url }
        };

        const response = await makeRequestWithRotation(options);
        const data = response.data;

        if (!data.error && data.medias && data.medias.length > 0) {
            // Ambil URL video dengan kualitas tertinggi
            const videoUrl = data.medias[0].url;
            const caption = data.title ? `\n📝 Caption: ${data.title}` : '';
            const author = data.author ? `\n👤 Author: @${data.author}` : '';
            
            await message.reply(`✨ Video Twitter berhasil ditemukan!${author}${caption}\n\n🎥 Link video:\n${videoUrl}`);
        } else {
            await message.reply('Maaf, tidak dapat menemukan video Twitter tersebut.');
        }
    } catch (error) {
        console.error('Error downloading Twitter video:', error.response ? error.response.data : error);
        
        if (error.response && error.response.status === 429) {
            await message.reply('Maaf, semua API key sudah mencapai batas. Silakan coba lagi nanti.');
        } else {
            await message.reply('Maaf, terjadi kesalahan saat memproses video Twitter.');
        }
    }
}

module.exports = handleTwitter;

const { MessageMedia } = require('whatsapp-web.js');
const { makeRequestWithRotation } = require('../utils/rapidApiKeyRotation');

async function handleFacebook(client, message) {
    const facebookUrlPattern = /https?:\/\/(?:[a-zA-Z0-9-]+\.)?(?:facebook\.com|fb\.watch)\/.+/;
    const url = message.body.match(facebookUrlPattern)[0];

    // Kirim pesan sedang memproses di awal
    console.log('Sedang memproses video...');
    await message.reply('Sedang memproses video...');

    const options = {
        method: 'GET',
        url: 'https://facebook-reel-and-video-downloader.p.rapidapi.com/app/main.php',
        params: {
          url: url
        },
        headers: {
          'x-rapidapi-host': 'facebook-reel-and-video-downloader.p.rapidapi.com'
          // 'x-rapidapi-key' akan di-inject otomatis
        }
      };

    try {
        const response = await makeRequestWithRotation(options);
        
        if (response.data.success) {
            let videoUrl = null;
            const title = response.data.title || 'Tidak ada judul';

            // Parsing response API baru
            if (response.data.links) {
                videoUrl = response.data.links['Download High Quality'] || response.data.links['Download Low Quality'];
            }
            
            // Fallback ke array media jika links tidak valid
            if (!videoUrl && response.data.media && response.data.media.length > 0) {
                const media = response.data.media[0];
                videoUrl = media.hd_url || media.sd_url;
            }

            if (videoUrl) {
                try {
                    // Langsung kirim URL video, sembunyikan judul jika hanya tulisan "Facebook"
                    const titleText = (title.trim() === 'Facebook' || title.trim() === 'Tidak ada judul') 
                        ? '' 
                        : `Judul: _${title.trim()}_\n\n`;
                        
                    await message.reply(`${titleText}Silakan klik *Baca Selengkapnya* terlebih dahulu untuk mengunduh video melalui link ini:\n ${videoUrl}`);
                } catch (error) {
                    console.error('Error:', error.message);
                    await message.reply('Terjadi kesalahan saat mengirim pesan. Silakan coba lagi.');
                }
            } else {
                await message.reply('Maaf, tidak dapat menemukan video dengan kualitas yang diinginkan.');
            }
        } else {
            await message.reply('Maaf, tidak dapat mengunduh video dari URL yang diberikan.');
        }

    } catch (error) {
        console.error('Error:', error);
        if (error.response && error.response.status === 429) {
            await message.reply('Maaf, semua API key sudah mencapai batas. Silakan coba lagi nanti.');
        } else {
            await message.reply('Terjadi kesalahan saat mencoba mengunduh atau mengirim video.');
        }
    }
}

module.exports = handleFacebook;

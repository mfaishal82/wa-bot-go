const { makeRequestWithRotation } = require('../utils/rapidApiKeyRotation');

async function handleInstagram(message) {
    const instagramUrlPattern = /https?:\/\/(www\.)?instagram\.com\/(p|reel|tv)\/[\w-]+/;
    const url = message.body.match(instagramUrlPattern)[0];

    // Kirim pesan "sedang diproses"
    await message.reply('Video sedang diproses...');

    const options = {
        method: 'GET',
        url: 'https://instagram-downloader-download-instagram-stories-videos4.p.rapidapi.com/convert',
        params: { url: url },
        headers: {
            'x-rapidapi-host': 'instagram-downloader-download-instagram-stories-videos4.p.rapidapi.com'
            // 'x-rapidapi-key' akan di-inject otomatis oleh makeRequestWithRotation
        }
    };

    try {
        const response = await makeRequestWithRotation(options);
        
        if (response.data && response.data.media && response.data.media.length > 0) {
            const mediaList = response.data.media;
            
            // Jika hanya 1 media
            if (mediaList.length === 1) {
                const media = mediaList[0];
                const mediaType = media.type === 'video' ? '🎥 Video' : '📷 Image';
                const quality = media.quality ? ` (${media.quality})` : '';
                
                const replyText = `*Instagram Download*\n\n` +
                    `${mediaType}${quality}\n\n` +
                    `Silakan klik *Baca selengkapnya* terlebih dahulu di bawah ini\n` +
                    `_Link Download_:\n${media.url}`;
                    
                return replyText;
            } 
            // Jika multiple media (carousel)
            else {
                let replyText = `*Instagram Download*\n\n` +
                    `📦 Ditemukan ${mediaList.length} media:\n\n`;
                
                mediaList.forEach((media, index) => {
                    const mediaType = media.type === 'video' ? '🎥 Video' : '📷 Image';
                    const quality = media.quality ? ` (${media.quality})` : '';
                    
                    replyText += `${index + 1}. ${mediaType}${quality}\n`;
                    replyText += `   ${media.url}\n\n`;
                });
                
                replyText += `_Silakan klik Baca selengkapnya untuk melihat semua link_`;
                
                return replyText;
            }
        } else {
            return 'Maaf, tidak dapat menemukan konten untuk URL yang diberikan.';
        }
    } catch (error) {
        console.error('Instagram Handler Error:', error.message);
        
        // Check if it's a rate limit error that exhausted all keys
        if (error.response && error.response.status === 429) {
            return 'Maaf, semua API key sudah mencapai batas. Silakan coba lagi nanti.';
        }
        
        return 'Terjadi kesalahan saat mencoba mengunduh konten.';
    }
}

module.exports = handleInstagram;

const { makeRequestWithRotation } = require('../utils/rapidApiKeyRotation');

async function handleYouTube(client, message) {
    const youtubeUrlPattern = /https?:\/\/(www\.)?(youtube\.com\/watch\?v=[\w-]+|youtu\.be\/[\w-]+|youtube\.com\/shorts\/[\w-]+)/;

    console.log("Checking URL:", message.body);

    const match = message.body.match(youtubeUrlPattern);
    if (!match) {
        console.log("URL tidak cocok dengan pattern");
        return;
    }

    const url = match[0];
    console.log("Matched URL:", url);

    // Kirim pesan "sedang diproses"
    await message.reply('Video sedang diproses...');

    const options = {
        method: 'GET',
        url: 'https://social-media-video-downloader.p.rapidapi.com/smvd/get/youtube',
        params: { url: url },
        headers: {
            'x-rapidapi-host': 'social-media-video-downloader.p.rapidapi.com'
            // 'x-rapidapi-key' akan di-inject otomatis
        }
    };

    try {
        const response = await makeRequestWithRotation(options);

        if (response.data.success) {
            // Filter video links yang memiliki audio (video+audio)
            const videoLinks = response.data.links.filter(link =>
                link.quality && link.quality.includes('video_render')
            );

            // Prioritas resolusi
            const resolutions = ['720p', '480p', '360p'];
            let selectedVideo;

            // Cari video sesuai urutan prioritas
            for (const res of resolutions) {
                selectedVideo = videoLinks.find(link => link.quality.includes(res));
                if (selectedVideo) break;
            }

            if (selectedVideo) {
                const replyText = `*${response.data.title}*\n\n` +
                    `Uploader: ${response.data.author.name}\n` +
                    `Durasi: ${Math.floor(response.data.stats.lengthSeconds / 60)}:${String(response.data.stats.lengthSeconds % 60).padStart(2, '0')}\n` +
                    `Resolusi: ${selectedVideo.height}p\n\n` +
                    `Link Download:\n${selectedVideo.link}`;
                await message.reply(replyText);
            } else {
                await message.reply('Maaf, tidak dapat menemukan video dengan kualitas yang diinginkan.');
            }
        } else {
            await message.reply('Maaf, tidak dapat memproses video YouTube tersebut.');
        }
    } catch (error) {
        console.error('Error detail:', error.response?.data || error.message);
        
        if (error.response && error.response.status === 429) {
            await message.reply('Maaf, semua API key sudah mencapai batas. Silakan coba lagi nanti.');
        } else {
            await message.reply('Terjadi kesalahan saat mencoba mengunduh video.');
        }
    }
}

module.exports = handleYouTube;

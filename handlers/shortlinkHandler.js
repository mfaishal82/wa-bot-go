const axios = require('axios');
const { API_BASE_URL } = require('../config/api');
const getBotMenu = require('./menuHandler');

async function handleShortlink(message) {
    try {
        // Ambil URL dari pesan (hapus command /short dan spasi)
        const url = message.body.slice(7).trim();
        
        if (!url) {
            return "Silakan masukkan URL yang ingin diperpendek setelah command /short";
        }

        // TinyURL API endpoint dan token
        const apiUrl = `https://api.tinyurl.com/create?api_token=${TINYURL_API_KEY}`;
        const reqBody = {
            url: url,
            domain: "tinyurl.com",
            description: "shortened by bot"
        };
        const headers = {
            'accept': 'application/json',
            'Content-Type': 'application/json'
        };
        
        const response = await axios.post(apiUrl, reqBody, { headers });
        const data = response.data;
        
        if (data && data.data && data.data.tiny_url) {
            return `✨ Link pendek berhasil dibuat!\n\n🔗 ${data.data.tiny_url}\n\n ${getBotMenu()}`;
        } else {
            return "Maaf, tidak dapat membuat shortlink untuk URL tersebut.";
        }
    } catch (error) {
        console.error('Error creating shortlink:', error.response ? error.response.data : error);
        return "Maaf, terjadi kesalahan saat membuat shortlink.";
    }
}

module.exports = handleShortlink;
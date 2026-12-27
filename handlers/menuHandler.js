const ownerMenuLine = () => {
    const portfolio = (process.env.OWNER_PORTFOLIO_URL || "").trim();
    const github = (process.env.OWNER_GITHUB_URL || "").trim();
    if (portfolio && github) return `Kunjungi web portfolio sederhana saya di: ${portfolio} atau github saya ${github}\n`;
    if (portfolio) return `Kunjungi web portfolio sederhana saya di: ${portfolio}\n`;
    if (github) return `Kunjungi github saya di: ${github}\n`;
    return "";
};

const getBotMenu = () => {
    return "\nList perintah:\n" +
        "1. ```/bot``` (masukkan pertanyaan yg ingin ditanyakan ke AI)\n" +
        "2. ```/draw``` (masukkan prompt gambar yg ingin dibuatkan oleh AI)\n" +
        "3. ```/azan <kota>``` (cek jadwal shalat & subscribe untuk mendapatkan notifikasi)\n" +
        "4. ```/short``` (masukkan URL yang ingin diperpendek)\n" +
        "5. ```/qr``` (buat QR code dari text atau URL)\n" +
        "6. ```/wiki``` (cari informasi di Wikipedia)\n" +
        "7. ```/pdf``` (kirim file gambar JPG/PNG untuk dikonversi ke PDF)\n" +
        "8. ```/jpg``` (kirim file PDF untuk dikonversi ke JPG)\n" +
        "9. ```/upload``` (upload gambar ke cloud storage dan dapatkan link/ URL - _kirim gambar dengan caption /upload atau ketik /upload untuk mode batch_)\n" +
        "10. Youtube/Instagram/Facebook/Linkedin video downloader. Langsung kirim linknya yg ingin didownload.\n" +
        "11. ...Fitur lainnya menyusul🚀\n\n" +
        ownerMenuLine() +
        "Terima kasih!";
};

module.exports = getBotMenu;

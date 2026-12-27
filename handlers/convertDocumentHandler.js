const ILovePDFApi = require('@ilovepdf/ilovepdf-nodejs');
const ILovePDFFile = require('@ilovepdf/ilovepdf-nodejs/ILovePDFFile');
const fs = require('fs');
const path = require('path');
const { MessageMedia } = require('whatsapp-web.js');
const Jimp = require('jimp');

// Cleanup old temp files (lebih dari 1 jam)
function cleanupOldTempFiles() {
    try {
        const tempDir = path.join(__dirname, '../temp');
        if (!fs.existsSync(tempDir)) return;

        const files = fs.readdirSync(tempDir);
        const now = Date.now();
        const oneHourMs = 60 * 60 * 1000;

        files.forEach(file => {
            const filePath = path.join(tempDir, file);
            const stats = fs.statSync(filePath);
            const fileAge = now - stats.mtimeMs;

            if (fileAge > oneHourMs) {
                try {
                    fs.unlinkSync(filePath);
                    console.log('Cleaned up old temp file:', file);
                } catch (err) {
                    console.error('Error deleting temp file:', file, err.message);
                }
            }
        });
    } catch (error) {
        console.error('Error in cleanupOldTempFiles:', error.message);
    }
}

// Run cleanup setiap 30 menit
setInterval(cleanupOldTempFiles, 30 * 60 * 1000);

async function handleDocumentConversion(client, message) {
    let inputFilePath = null;

    try {
        const messageBody = message.body.toLowerCase();
        let taskType;
        let sourceFormat;
        let targetFormat;

        // /pdf = gambar (jpg, png) → PDF (imagepdf)
        // /jpg = PDF → JPG (pdfjpg)
        if (messageBody.startsWith('/pdf')) {
            sourceFormat = 'image';
            targetFormat = 'pdf';
            taskType = 'imagepdf';
        } else if (messageBody.startsWith('/jpg')) {
            sourceFormat = 'pdf';
            targetFormat = 'jpg';
            taskType = 'pdfjpg';
        } else {
            return;
        }

        // Baca env keys di saat digunakan, bukan saat file diload
        const PUBLIC_KEY = process.env.ILOVEPDF_PUBLIC_KEY;
        const SECRET_KEY = process.env.ILOVEPDF_SECRET_KEY;

        // console.log('🔍 ILovePDF Debug:', {
        //     command: messageBody,
        //     PUBLIC_KEY: PUBLIC_KEY ? '✓ SET' : '❌ NOT SET',
        //     SECRET_KEY: SECRET_KEY ? '✓ SET' : '❌ NOT SET',
        //     allEnv: Object.keys(process.env).filter(k => k.includes('ILOVEPDF'))
        // });

        if (!PUBLIC_KEY || !SECRET_KEY) {
            await message.reply('❌ API Key ILovePDF belum dikonfigurasi. Hubungi admin.');
            console.error('❌ ILovePDF Keys tidak ditemukan di process.env');
            return;
        }

        // Check if message has media
        if (!message.hasMedia) {
            await message.reply(`❌ Silakan kirimkan file ${sourceFormat.toUpperCase()} untuk dikonversi ke ${targetFormat.toUpperCase()}`);
            return;
        }

        // Download media
        const media = await message.downloadMedia();

        if (!media) {
            await message.reply('❌ Gagal mengunduh file');
            return;
        }

        // Validate file type
        const fileName = message.filename || 'document';
        let fileExtension = path.extname(fileName).toLowerCase().slice(1);

        // Fallback: detect dari MIME type jika extension kosong
        if (!fileExtension && media.mimetype) {
            if (media.mimetype.includes('image/jpeg') || media.mimetype.includes('image/jpg')) {
                fileExtension = 'jpg';
            } else if (media.mimetype.includes('image/png')) {
                fileExtension = 'png';
            } else if (media.mimetype.includes('pdf')) {
                fileExtension = 'pdf';
            }
        }

        // console.log('Conversion Debug:', {
        //     command: messageBody,
        //     filename: fileName,
        //     fileExtension: fileExtension,
        //     mimetype: media.mimetype,
        //     sourceFormat: sourceFormat,
        //     targetFormat: targetFormat,
        //     taskType: taskType
        // });

        // Validate
        if (sourceFormat === 'image' && !['jpg', 'jpeg', 'png', 'gif'].includes(fileExtension.toLowerCase())) {
            await message.reply(`❌ File harus berformat gambar (JPG/PNG/GIF). Anda mengirim .${fileExtension || 'unknown'}`);
            return;
        }

        if (sourceFormat === 'pdf' && fileExtension.toLowerCase() !== 'pdf') {
            await message.reply(`❌ File harus berformat PDF. Anda mengirim .${fileExtension || 'unknown'}`);
            return;
        }

        // Convert base64 to buffer
        const buffer = Buffer.from(media.data, 'base64');

        // Create temp directory
        const tempDir = path.join(__dirname, '../temp');
        if (!fs.existsSync(tempDir)) {
            fs.mkdirSync(tempDir, { recursive: true });
        }

        inputFilePath = path.join(tempDir, `temp_${Date.now()}.${fileExtension}`);
        fs.writeFileSync(inputFilePath, buffer);

        // Send conversion message
        await message.reply('⏳ Sedang mengkonversi file...');

        // console.log('Starting ILovePDF conversion:', { taskType, inputFile: inputFilePath });

        try {
            // Initialize ILovePDF API
            const instance = new ILovePDFApi(PUBLIC_KEY, SECRET_KEY);
            const task = instance.newTask(taskType);

            // console.log('Task instance created for:', taskType);

            // Start task
            await task.start();
            // console.log('Task started successfully');

            // Add file
            const ilovepdfFile = new ILovePDFFile(inputFilePath);
            // console.log('ILovePDF file object created');

            await task.addFile(ilovepdfFile);
            // console.log('File added to task successfully');

            // Process conversion
            // console.log('Processing conversion...');
            await task.process();
            // console.log('Conversion processed successfully');

            // Download result
            // console.log('Downloading converted file...');
            let data = await task.download();
            console.log('File downloaded successfully, size:', data.length);

            // Prepare output
            const outputFileName = `${path.basename(fileName, path.extname(fileName))}.${targetFormat}`;

            console.log('Output file name:', outputFileName);
            console.log('File size before compression:', (data.length / 1024 / 1024).toFixed(2), 'MB');

            // WhatsApp file size limit: 16MB untuk document, 5MB lebih aman
            const MAX_FILE_SIZE = 15 * 1024 * 1024; // 15MB
            const COMPRESSION_THRESHOLD = 3 * 1024 * 1024; // 3MB

            // Compress JPG jika terlalu besar
            if (targetFormat === 'jpg' && data.length > COMPRESSION_THRESHOLD) {
                console.log('File terlalu besar, melakukan kompres...');

                try {
                    const image = await Jimp.read(data);
                    
                    // Kompresi bertahap sampai ukuran < 15MB
                    let quality = 80;
                    let width = image.bitmap.width;
                    let height = image.bitmap.height;

                    // Resize jika dimensi terlalu besar
                    if (width > 4096 || height > 4096) {
                        const maxDimension = 4096;
                        if (width > height) {
                            image.resize(maxDimension, Jimp.AUTO);
                        } else {
                            image.resize(Jimp.AUTO, maxDimension);
                        }
                        console.log(`Resized from ${width}x${height} to ${image.bitmap.width}x${image.bitmap.height}`);
                    }

                    // Kompresi bertahap
                    do {
                        data = await image.quality(quality).getBufferAsync(Jimp.MIME_JPEG);
                        console.log(`Quality ${quality}%: ${(data.length / 1024 / 1024).toFixed(2)} MB`);
                        
                        if (data.length <= MAX_FILE_SIZE) break;
                        
                        quality -= 10;
                        
                        // Jika quality sudah terlalu rendah, resize lagi
                        if (quality < 40) {
                            const currentWidth = image.bitmap.width;
                            const currentHeight = image.bitmap.height;
                            image.resize(Math.floor(currentWidth * 0.8), Math.floor(currentHeight * 0.8));
                            console.log(`Further resize to ${image.bitmap.width}x${image.bitmap.height}`);
                            quality = 60; // Reset quality setelah resize
                        }

                    } while (data.length > MAX_FILE_SIZE && quality >= 20);

                    console.log('File size after compression:', (data.length / 1024 / 1024).toFixed(2), 'MB');

                    if (data.length > MAX_FILE_SIZE) {
                        await message.reply(`⚠️ File terlalu besar setelah kompresi (${(data.length / 1024 / 1024).toFixed(2)} MB). Maksimal 15MB. Silakan coba dengan file yang lebih kecil.`);
                        return;
                    }

                } catch (compressError) {
                    console.error('Compression error:', compressError.message);
                    // Check file size tanpa kompresi
                    if (data.length > MAX_FILE_SIZE) {
                        await message.reply(`⚠️ File terlalu besar (${(data.length / 1024 / 1024).toFixed(2)} MB) dan gagal dikompres. Maksimal 15MB.`);
                        return;
                    }
                }
            }

            // Check file size limit untuk semua format
            if (data.length > MAX_FILE_SIZE) {
                await message.reply(`⚠️ File terlalu besar (${(data.length / 1024 / 1024).toFixed(2)} MB). Maksimal 15MB untuk dikirim via WhatsApp.`);
                return;
            }

            const base64Data = data.toString('base64');

            console.log('Base64 data length:', base64Data.length);
            console.log('Final file size:', (data.length / 1024 / 1024).toFixed(2), 'MB');

            // Determine MIME type
            let mimeType;
            if (targetFormat === 'pdf') {
                mimeType = 'application/pdf';
            } else if (targetFormat === 'jpg') {
                mimeType = 'image/jpeg';
            }

            console.log('MIME type:', mimeType);

            // Send converted file dengan retry mechanism
            const messageMedia = new MessageMedia(mimeType, base64Data, outputFileName);
            console.log('MessageMedia created, attempting to send...');

            let sendSuccess = false;
            let lastError = null;

            // Try to send with retry (max 3 attempts)
            for (let attempt = 1; attempt <= 3; attempt++) {
                try {
                    console.log(`Send attempt ${attempt}/3...`);
                    
                    await client.sendMessage(message.from, messageMedia, {
                        caption: `✅ File berhasil dikonversi!\n📄 ${outputFileName}\n${sourceFormat.toUpperCase()} → ${targetFormat.toUpperCase()}\nUkuran: ${(data.length / 1024 / 1024).toFixed(2)} MB\n\nSisa konversi: ${task.remainingFiles || 'N/A'}`
                    });

                    console.log('Message sent successfully');
                    sendSuccess = true;
                    break;

                } catch (sendError) {
                    lastError = sendError;
                    console.error(`Send attempt ${attempt} failed:`, sendError.message);
                    
                    if (attempt < 3) {
                        // Wait 2 seconds before retry
                        await new Promise(resolve => setTimeout(resolve, 2000));
                    }
                }
            }

            // Jika masih gagal setelah 3x retry
            if (!sendSuccess) {
                console.error('All send attempts failed:', lastError);
                throw new Error(`Gagal mengirim file setelah 3x percobaan: ${lastError.message}`);
            }

        } catch (conversionError) {
            console.error('Conversion error details:', {
                message: conversionError.message,
                stack: conversionError.stack,
                code: conversionError.code,
                response: conversionError.response?.data || 'No response data'
            });
            throw conversionError;
        }

    } catch (error) {
        console.error('Error in conversion:', {
            message: error.message,
            stack: error.stack,
            name: error.name
        });
        const errorMsg = error.message || 'Unknown error';
        await message.reply(`❌ Gagal mengkonversi file: ${errorMsg}`);
    } finally {
        // Cleanup input file
        if (inputFilePath && fs.existsSync(inputFilePath)) {
            try {
                fs.unlinkSync(inputFilePath);
                console.log('Cleaned up input file:', inputFilePath);
            } catch (err) {
                console.error('Error deleting input file:', err.message);
            }
        }
    }
}

module.exports = handleDocumentConversion;

const axios = require('axios');

async function handleWikipedia(message) {
    try {
        // Ambil query dari pesan (hapus command /wiki dan spasi)
        const query = message.body.slice(6).trim();

        if (!query) {
            return '❌ Silakan masukkan topik yang ingin dicari setelah command /wiki\n\nContoh:\n/wiki Albert Einstein\n/wiki Python programming\n/wiki Jakarta';
        }

        console.log('Searching Wikipedia for:', query);

        // Coba search di Wikipedia Indonesia terlebih dahulu
        let searchResult = await searchWikipediaAndGetContent(query, 'id');
        let language = 'Indonesia';

        // Jika tidak ada hasil di Wikipedia Indonesia, coba English
        if (!searchResult) {
            console.log('No results in Indonesian Wikipedia, trying English Wikipedia...');
            searchResult = await searchWikipediaAndGetContent(query, 'en');
            language = 'English';
        }

        if (!searchResult) {
            return `❌ Tidak ada hasil untuk pencarian: "${query}"\n\nTidak ditemukan di Wikipedia Indonesia maupun Wikipedia Inggris.\nSilakan coba dengan topik lain.`;
        }

        const { pageTitle, extract, url } = searchResult;
        console.log('Found page:', pageTitle, 'in', language, 'Wikipedia');
        console.log('Extract length:', extract ? extract.length : 0);
        console.log('URL:', url);

        // Limit extract to reasonable length untuk WhatsApp
        let displayExtract = extract || '';
        if (displayExtract.length > 800) {
            displayExtract = displayExtract.substring(0, 800) + '...';
        }

        // Format response
        let replyText = `📚 *${pageTitle}*\n`;
        replyText += `🌐 (${language} Wikipedia)\n\n`;

        if (displayExtract) {
            replyText += `${displayExtract}\n\n`;
        } else {
            replyText += `[Konten tidak tersedia]\n\n`;
        }

        replyText += `🔗 Read more:\n${url}`;

        console.log('Wikipedia search completed successfully');

        return replyText;

    } catch (error) {
        console.error('Error in Wikipedia handler:', error.message);
        console.error('Error stack:', error.stack);
        return '❌ Maaf, terjadi kesalahan saat mencari di Wikipedia. Silakan coba lagi nanti.';
    }
}

async function searchWikipediaAndGetContent(query, language = 'id') {
    try {
        const baseUrl = language === 'id'
            ? 'https://id.wikipedia.org/w/api.php'
            : 'https://en.wikipedia.org/w/api.php';

        console.log(`Searching ${language} Wikipedia for: ${query}`);

        // Step 1: Search untuk mendapatkan page title
        const searchResponse = await axios.get(baseUrl, {
            params: {
                action: 'query',
                format: 'json',
                srsearch: query,
                list: 'search',
                srlimit: 3,
                srwhat: 'text'
            },
            timeout: 10000
        });

        console.log(`Search response status: ${searchResponse.status}`);

        const searchResults = searchResponse.data.query.search;

        if (!searchResults || searchResults.length === 0) {
            console.log(`No search results found in ${language} Wikipedia`);
            return null;
        }

        const firstResult = searchResults[0];
        const pageTitle = firstResult.title;

        console.log(`Found article: "${pageTitle}"`);

        // Step 2: Ambil konten lengkap dari halaman
        const contentResponse = await axios.get(baseUrl, {
            params: {
                action: 'query',
                format: 'json',
                titles: pageTitle,
                prop: 'extracts|info',
                explaintext: true,
                exintro: true,
                exlimit: 1,
                inprop: 'url',
                redirects: true
            },
            timeout: 10000
        });

        console.log(`Content response status: ${contentResponse.status}`);

        const pages = contentResponse.data.query.pages;

        if (!pages) {
            console.log('No pages in content response');
            return null;
        }

        // Ambil page pertama
        const pageKey = Object.keys(pages)[0];
        const pageData = pages[pageKey];

        // console.log('Page data keys:', Object.keys(pageData));
        // console.log('Page missing:', pageData.missing);
        // console.log('Has extract:', !!pageData.extract);

        // Cek jika halaman tidak ditemukan
        if (pageData.missing !== undefined) {
            console.log(`Page "${pageTitle}" is missing`);
            return null;
        }

        const extract = pageData.extract || '';
        const url = pageData.canonicalurl || `${language === 'id' ? 'https://id.wikipedia.org' : 'https://en.wikipedia.org'}/wiki/${encodeURIComponent(pageTitle.replace(/\s+/g, '_'))}`;

        console.log(`Successfully retrieved content. Extract: ${extract.substring(0, 100)}...`);

        return {
            pageTitle: pageTitle,
            extract: extract,
            url: url,
            language: language
        };

    } catch (error) {
        console.error(`Error in searchWikipediaAndGetContent (${language}):`, error.message);
        if (error.response) {
            console.error('Response status:', error.response.status);
            console.error('Response data:', error.response.data);
        }
        return null;
    }
}

module.exports = handleWikipedia;

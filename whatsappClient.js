const { Client, LocalAuth } = require('whatsapp-web.js');
const qrcode = require('qrcode-terminal');
const { handleHaiBot, handleDrawImage } = require('./handlers/ai-bot');
const handleFacebook = require('./handlers/facebookHandler');
const handleYouTube = require('./handlers/youtubeHandler');
const handleInstagram = require('./handlers/instagramHandler');
const handlePrayerTimes = require('./handlers/prayerHandler');
const handleTwitter = require('./handlers/twitterHandler');
const handlePixeldrain = require('./handlers/pixeldrainHandler');
const handleShortlink = require('./handlers/shortlinkHandler');
const handleQRCode = require('./handlers/qrcodeHandler');
const handleWikipedia = require('./handlers/wikipediaHandler');
const handleDocumentConversion = require('./handlers/convertDocumentHandler');
const getBotMenu = require('./handlers/menuHandler');

// Sapaan ke owner dari environment (OWNER_NAME / OWNER_ALIASES, pisahkan koma),
// agar nama tidak hardcoded di kode.
const isOwnerGreeting = (lower) => {
    const aliases = [process.env.OWNER_NAME || "", ...(process.env.OWNER_ALIASES || "").split(",")]
        .map((a) => a.trim().toLowerCase()).filter(Boolean);
    return aliases.some((alias) => ["halo kak ", "halo ", "hai kak ", "hai "]
        .some((prefix) => lower.includes(prefix + alias)));
};
const { addSubscriber, removeSubscriber } = require('./handlers/prayerSubscriptionHandler');
const { handleImageKitUpload, isInUploadSession } = require('./handlers/imagekitHandler');

const facebookUrlPattern = /https?:\/\/(?:[a-zA-Z0-9-]+\.)?(?:facebook\.com|fb\.watch)\/.+/;
const youtubeUrlPattern = /https?:\/\/(www\.)?(youtube\.com\/watch\?v=[\w-]+|youtu\.be\/[\w-]+|youtube\.com\/shorts\/[\w-]+)/;
const instagramUrlPattern = /https?:\/\/(www\.)?instagram\.com\/(p|reel|tv)\/[\w-]+/;
const twitterUrlPattern = /https?:\/\/((?:x|twitter)\.com)\/.+/;
const pixeldrainPattern = /https?:\/\/(www\.)?pixeldrain\.com\/(u|l)\/[\w-]+/;

// Builds and starts one WhatsApp client for a given account id. Each account
// gets its own Puppeteer/Chromium instance and its own LocalAuth session
// (stored under .wwebjs_auth/session-<accountId>), so multiple accounts can
// be logged in at the same time without clobbering each other's session.
function createAccount(accountId) {
    const log = (...args) => console.log(`[${accountId}]`, ...args);
    const logWarn = (...args) => console.warn(`[${accountId}]`, ...args);
    const logError = (...args) => console.error(`[${accountId}]`, ...args);

    const client = new Client({
        authStrategy: new LocalAuth({ clientId: accountId }),
        authTimeoutMs: 120000, // default is 30s, too short to open WhatsApp and scan the QR
        qrMaxRetries: 5,
        puppeteer: {
            headless: true,
            protocolTimeout: 120000,
            args: [
                "--no-sandbox",
                "--disable-setuid-sandbox",
                "--disable-dev-shm-usage",
                "--disable-popup-blocking",
                "--disable-extensions",
                "--disable-gpu",
                "--disable-software-rasterizer",
                "--no-first-run"
                // --single-process/--no-zygote removed: running Chromium as a single OS
                // process is known to make it stop responding to internal WhatsApp Web
                // events after the first bit of work (matches "only the first message
                // after each restart gets processed"), even though it keeps answering
                // external CDP calls like page.evaluate().
            ],
            executablePath: process.env.PUPPETEER_EXECUTABLE_PATH || undefined,
        },
        // webVersionCache is a top-level Client option, not a puppeteer option — it was
        // previously nested under `puppeteer` (silently ignored) and pinned to a WhatsApp
        // Web build from ~20 months ago, which loaded and authenticated fine but left the
        // client stuck forever (no 'ready', no error) because internal sync events the
        // library waits on never fired against the current backend.
        webVersionCache: {
            type: 'local',
        },
    });

    // When the client receives a QR-Code
    client.on('qr', (qr) => {
        log('Scan the QR code below to connect this account:');
        qrcode.generate(qr, { small: true });
    });

    // Object to track processed messages
    const processedMessages = new Set();

    async function handleIncomingMessage(message) {
        // message.id._serialized is undefined against the current WhatsApp Web build
        // (its _serialized getter doesn't survive serialization across the puppeteer
        // boundary — it shows up under a mangled key like `$1` instead). Several
        // whatsapp-web.js internals (downloadMedia, forward, reactions, etc.) read
        // this.id._serialized directly, so patch it back onto the same message
        // instance before any handler — ours or the library's — relies on it.
        if (!message.id._serialized) {
            message.id._serialized = message.id.$1 ||
                `${message.id.fromMe}_${message.id.remote}_${message.id.id}${message.id.participant ? '_' + message.id.participant : ''}`;
        }

        const isGroupMsg = message.from.endsWith('@g.us');
        const isNewsletter = message.from.endsWith('@newsletter');
        const isStatus = message.from === 'status@broadcast'; // Filter status/story WA

        // Abaikan pesan dari newsletter dan status
        if (isNewsletter || isStatus) {
            return;
        }

        // Log pesan yang masuk (hanya group yang di-tag, atau personal)
        if (!isGroupMsg || (isGroupMsg && message.mentionedIds.length > 0)) {
            log({
                time: new Date().toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' }),
                from: message.from,
                body: message.body,
                isGroup: isGroupMsg,
                mentioned: message.mentionedIds
            });
        }

        // Check if the message has already been processed.
        // message.id._serialized is undefined against the current WhatsApp Web
        // build (its _serialized getter doesn't survive serialization across the
        // puppeteer boundary), which made every message collide on the same
        // `undefined` key and get silently dropped after the first one. message.id.id
        // is WhatsApp's own per-message unique id and doesn't have that problem.
        const messageKey = message.id.id;
        if (processedMessages.has(messageKey)) {
            return; // If already processed, ignore
        }

        // Mark the message as processed, keeping memory bounded by pruning oldest IDs
        processedMessages.add(messageKey);
        if (processedMessages.size > 2000) {
            const oldest = processedMessages.values().next().value;
            processedMessages.delete(oldest);
        }

        let messageBody = message.body;

        // Check if message is from group
        if (isGroupMsg) {
            // Group messages harus memiliki mentions untuk diproses
            if (!message.mentionedIds || message.mentionedIds.length === 0) {
                return; // Ignore group messages without mentions
            }

            // Check if bot is mentioned via Contact.isMe (handles both @c.us and @lid IDs).
            // getMentions() resolves each mentioned contact through the WhatsApp Web store,
            // which can hang indefinitely for contacts the client hasn't cached yet
            // (commonly @lid contacts on a freshly started/other-user session). A timeout
            // with a permissive fallback prevents the bot from going silent forever on
            // messages that already contain a mention.
            let isBotMentioned;
            try {
                const mentions = await Promise.race([
                    message.getMentions(),
                    new Promise((_, reject) => setTimeout(() => reject(new Error('getMentions timeout')), 8000))
                ]);
                isBotMentioned = mentions.some(contact => contact.isMe);
            } catch (mentionError) {
                logWarn(`getMentions failed/timed out (${mentionError.message}), assuming bot is mentioned`);
                isBotMentioned = true;
            }

            log(`Checking mention: BotMentioned=${isBotMentioned}`);

            if (!isBotMentioned) {
                log('Bot ignored group message: Not mentioned');
                return; // Ignore if bot is not mentioned
            }

            // Clean the message body from mentions
            // Extract all phone numbers from mentioned IDs and remove them from message
            message.mentionedIds.forEach(id => {
                const mentionedPhone = id.split('@')[0];
                // Remove @phoneNumber or @businessid patterns
                const mentionRegex = new RegExp(`@${mentionedPhone.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\s*`, 'g');
                messageBody = messageBody.replace(mentionRegex, '');
            });
            messageBody = messageBody.trim(); // Remove extra spaces
        }



        try {
            let replyText;

            // Check if user is in upload session for this account
            const inUploadSession = isInUploadSession(message.from, accountId);

            // If in upload session, handle upload commands
            if (inUploadSession && (message.hasMedia || messageBody.toLowerCase() === '/done' || messageBody.toLowerCase() === '/cancel')) {
                await handleImageKitUpload(client, message, accountId);
                return;
            }

            // Handle /upload command (start session or quick upload)
            if (messageBody.toLowerCase() === '/upload' || (message.hasMedia && messageBody.toLowerCase() === '/upload')) {
                await handleImageKitUpload(client, message, accountId);
                return;
            }

            if (messageBody === 'Hello') {
                replyText = 'Hello! How can I assist you today?\n' + getBotMenu();
            } else if (messageBody.toLowerCase() === 'how are you?') {
                replyText = 'I am just a bot, but I am here to help you! \n' + getBotMenu();
            } else if (
                messageBody.toLowerCase().includes("assalamu'alaikum") ||
                messageBody.toLowerCase().includes("assalamualaikum") ||
                messageBody.toLowerCase().includes("السلام عليكم")) {
                replyText = "Wa'alaikumussalam! Ini adalah bot yang menjawab pesan anda secara otomatis.\n" + getBotMenu();
            } else if (isOwnerGreeting(messageBody.toLowerCase())) {
                replyText = "Halo! Ini adalah bot yang menjawab pesan anda secara otomatis.\n" + getBotMenu();
            } else if (messageBody.toLowerCase() === '/menu') {
                replyText = getBotMenu();
            } else if (messageBody.toLowerCase().startsWith('/short')) {
                replyText = await handleShortlink(message);
            } else if (messageBody.toLowerCase().startsWith('/qr')) {
                await handleQRCode(client, message);
                return;
            } else if (messageBody.toLowerCase().startsWith('/bot') || messageBody.toLowerCase().startsWith('/ai')) {
                message.body = messageBody;
                replyText = await handleHaiBot(message);
            } else if (messageBody.toLowerCase().startsWith('/draw')) {
                message.body = messageBody;
                await handleDrawImage(client, message);
                return;
            } else if (facebookUrlPattern.test(messageBody)) {
                message.body = messageBody;
                await handleFacebook(client, message);
                return;
            } else if (messageBody.toLowerCase().startsWith('/azan ')) {
                message.body = messageBody;
                try {
                    // Send loading message
                    try {
                        await message.reply('⏳ Sedang mengambil data waktu shalat...');
                    } catch (replyError) {
                        logError('Error sending loading reply:', replyError.message);
                    }

                    // Fetch prayer times with timeout
                    const timeoutPromise = new Promise((_, reject) =>
                        setTimeout(() => reject(new Error('Prayer times fetch timeout')), 15000)
                    );
                    replyText = await Promise.race([handlePrayerTimes(message), timeoutPromise]);
                } catch (error) {
                    logError('Error in /azan handler:', error.message);
                    replyText = 'Maaf, terjadi kesalahan saat mengambil jadwal shalat. Silakan coba lagi nanti.';
                }
            } else if (messageBody.toLowerCase().startsWith('/wiki ')) {
                message.body = messageBody;
                replyText = await handleWikipedia(message);
            } else if (pixeldrainPattern.test(messageBody)) {
                await handlePixeldrain(client, message);
                return;
            } else if (twitterUrlPattern.test(messageBody)) {
                await handleTwitter(client, message);
                return;
            } else if (youtubeUrlPattern.test(messageBody)) {
                await handleYouTube(client, message);
                return;
            } else if (instagramUrlPattern.test(messageBody)) {
                replyText = await handleInstagram(message);
            } else if (messageBody.toLowerCase().startsWith('/pdf') || messageBody.toLowerCase().startsWith('/jpg')) {
                await handleDocumentConversion(client, message);
                return;
            } else if (messageBody.toLowerCase().match(/^\/(subscribe|subs)\s+/)) {
                const phoneNumber = message.from;
                // Extract city name setelah command
                const match = messageBody.match(/^\/(subscribe|subs)\s+(.+)$/i);
                const city = match ? match[2].trim() : '';

                if (city.length === 0) {
                    replyText = `Format: /subscribe <nama_kota> atau /subs <nama_kota>\n\nContoh: /subscribe Jakarta atau /subs Jakarta`;
                } else {
                    const result = addSubscriber(phoneNumber, city, accountId);
                    if (result.success) {
                        replyText = `✅ Terima kasih! Anda telah berlangganan notifikasi shalat untuk wilayah/kota *${city}*.\n\nAnda akan menerima notifikasi otomatis setiap waktu shalat tiba.`;
                    } else {
                        replyText = `⚠️ ${result.message}`;
                    }
                }
            } else if (messageBody.toLowerCase().match(/^\/(unsubscribe|unsubs)\s+/)) {
                const phoneNumber = message.from;
                // Extract city name setelah command
                const match = messageBody.match(/^\/(unsubscribe|unsubs)\s+(.+)$/i);
                const city = match ? match[2].trim() : '';

                if (city.length === 0) {
                    replyText = `Format: /unsubscribe <nama_kota> atau /unsubs <nama_kota>\n\nContoh: /unsubscribe Jakarta atau /unsubs Jakarta`;
                } else {
                    const result = removeSubscriber(phoneNumber, city);
                    if (result.success) {
                        replyText = `✅ Anda telah berhenti berlangganan notifikasi shalat untuk *${city}*.`;
                    } else {
                        replyText = `⚠️ ${result.message}`;
                    }
                }
            } else {
                return;
            }

            if (replyText) {
                await message.reply(replyText);
            }
        } catch (error) {
            logError('Error details:', error);
            await message.reply('Sorry, I am unable to process your request at the moment. Please try again later.');
        }
    }

    client.on('message', handleIncomingMessage);

    // whatsapp-web.js never emits 'message' for messages where fromMe is true
    // (it emits 'message_create' for those, then returns early), so a message
    // sent to "Kirim pesan ke diri sendiri" (self-chat) never reaches the bot
    // via 'message' at all. Handle self-chat specifically via 'message_create'.
    //
    // The account's own id shows up in two different forms depending on context
    // (e.g. "628...@c.us" as a sender vs "...@lid" as a chat/recipient), so a
    // self-chat message's `to` won't string-match its own `from`. Resolve both
    // forms once when ready and match `to` against either.
    let ownIds = new Set();
    client.on('ready', async () => {
        try {
            const ids = await client.pupPage.evaluate(() => {
                const MeUser = window.require('WAWebUserPrefsMeUser');
                return [MeUser.getMaybeMePnUser?.()?._serialized, MeUser.getMaybeMeLidUser?.()?._serialized].filter(Boolean);
            });
            ownIds = new Set(ids);
        } catch (error) {
            logError('Failed to resolve own ids for self-chat detection:', error.message);
        }
    });

    // Replies the bot sends in self-chat are themselves fromMe messages in that
    // same chat, so they'd otherwise loop back into this same listener. Track
    // ids of messages the bot sends via reply() during self-chat handling and
    // skip them if they come back around as their own message_create event.
    const ownSentMessageIds = new Set();

    client.on('message_create', async (message) => {
        if (!message.fromMe || !ownIds.has(message.to)) return;
        if (ownSentMessageIds.has(message.id.id)) return;

        const originalReply = message.reply.bind(message);
        message.reply = async (...args) => {
            const sent = await originalReply(...args);
            if (sent?.id?.id) {
                ownSentMessageIds.add(sent.id.id);
                if (ownSentMessageIds.size > 2000) {
                    const oldest = ownSentMessageIds.values().next().value;
                    ownSentMessageIds.delete(oldest);
                }
            }
            return sent;
        };

        await handleIncomingMessage(message);
    });

    // Start your client. initialize() rejects (e.g. 'auth timeout' if the QR
    // isn't scanned in time) without emitting a client event, so without this
    // catch the rejection goes unhandled and crashes the whole process.
    let clientReady = false;
    client.once('ready', () => { clientReady = true; });

    function startClient() {
        clientReady = false;
        client.initialize().catch((error) => {
            logError('Client initialize failed, retrying in 5s:', error);
            setTimeout(startClient, 5000);
        });
        watchForStuckReady();
    }

    // When resuming an already-synced saved session, WhatsApp Web's internal
    // 'change:hasSynced' event can already have fired before whatsapp-web.js
    // attaches its listener for it, so 'ready' never emits even though the page
    // itself is fully loaded and authenticated. If that happens, nudge it by
    // directly invoking the page binding whatsapp-web.js was waiting on.
    async function watchForStuckReady() {
        await new Promise((resolve) => setTimeout(resolve, 25000));
        if (clientReady || !client.pupPage) return;
        try {
            // Check hasSynced directly rather than window.WWebJS: WWebJS is only
            // created BY the stuck callback (chicken-and-egg), so it won't exist yet
            // in exactly the case we're trying to detect.
            const synced = await client.pupPage.evaluate(() => {
                try {
                    return window.require('WAWebSocketModel').Socket.hasSynced === true
                        && typeof window.onAppStateHasSyncedEvent === 'function';
                } catch (e) {
                    return false;
                }
            });
            if (synced) {
                logWarn('Client looks synced but "ready" never fired — manually triggering onAppStateHasSyncedEvent');
                await client.pupPage.evaluate(() => window.onAppStateHasSyncedEvent());
            } else {
                // Not synced yet (genuinely still loading) — check again shortly.
                setTimeout(watchForStuckReady, 10000);
            }
        } catch (error) {
            logError('watchForStuckReady error:', error.message);
        }
    }

    startClient();

    return client;
}

// Registry of every account this process manages, keyed by account id.
const accounts = new Map();

// Account ids come from the WA_ACCOUNTS env var (comma-separated, e.g.
// "sales,support"). With none set, a single account named "default" is used —
// note that "default" still goes through LocalAuth with an explicit clientId,
// so on a project that predates multi-account support this puts the session
// in a new .wwebjs_auth/session-default folder and requires re-scanning the
// QR code once, even for a single-account setup.
function getConfiguredAccountIds() {
    const raw = process.env.WA_ACCOUNTS || '';
    const ids = raw.split(',').map((id) => id.trim()).filter(Boolean);
    return ids.length > 0 ? ids : ['default'];
}

// Creates (once) and starts every configured account's client.
function initAccounts() {
    if (accounts.size > 0) return accounts;
    for (const accountId of getConfiguredAccountIds()) {
        accounts.set(accountId, createAccount(accountId));
    }
    return accounts;
}

function listAccountIds() {
    return Array.from(accounts.keys());
}

function getDefaultAccountId() {
    return accounts.keys().next().value;
}

// Resolves an account id to its Client. Falls back to the default (first
// configured) account when accountId is omitted/undefined/null, so single-account callers
// don't need to know about accounts at all. Returns undefined for an unknown id.
function getClient(accountId) {
    if (accountId === undefined || accountId === null || accountId === '') {
        return accounts.get(getDefaultAccountId());
    }
    return accounts.get(accountId);
}

module.exports = {
    initAccounts,
    listAccountIds,
    getDefaultAccountId,
    getClient,
};

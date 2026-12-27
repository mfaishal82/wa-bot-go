require('dotenv').config();

// whatsapp-web.js can race when exposing page bindings (e.g. onQRChangedEvent)
// during rapid page navigations on startup. The binding is already usable when
// this happens, so it's safe to swallow instead of crashing the process.
process.on('uncaughtException', (err) => {
    if (err && err.message && err.message.includes('already exists!')) {
        console.warn('⚠️  Ignored benign puppeteer binding race:', err.message);
        return;
    }
    console.error('Uncaught exception:', err);
    process.exit(1);
});

const express = require('express');
const app = express();
const port = process.env.PORT || 4000;

// Import routes
const { setupHealthRoutes } = require('./routes/healthRoutes');
const { setupMessageRoutes } = require('./routes/messageRoutes');
const { setupPrayerRoutes } = require('./routes/prayerRoutes');

// Import services
const { initAccounts, listAccountIds, getDefaultAccountId, getClient } = require('./whatsappClient');
const { startPrayerNotificationSchedule } = require('./services/prayerNotificationService');
const { startCacheCleanupSchedule } = require('./utils/cacheCleanup');

// Middleware
app.use(express.json());

// Initialize every configured WhatsApp account (WA_ACCOUNTS env var,
// comma-separated; defaults to a single "default" account)
initAccounts();

// Setup routes
setupHealthRoutes(app);
setupMessageRoutes(app, getClient, listAccountIds);
setupPrayerRoutes(app, getClient);

// Prayer notification scheduler: queries getClient(sub.accountId)
// so each subscriber receives notifications from the account they subscribed to.
startPrayerNotificationSchedule(getClient);
console.log('🕌 Prayer notification scheduler initialized across all configured accounts.');

// Start automatic daily browser cache cleanup (03:00 WIB)
startCacheCleanupSchedule();

// Start server
app.listen(port, () => {
    console.log(`Server listening on port ${port} 🚀`);
    console.log(`Accounts configured: ${listAccountIds().join(', ')}`);
});
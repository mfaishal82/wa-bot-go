const { getApiKeysStatus } = require('../utils/rapidApiKeyRotation');

function setupApiKeyRoutes(app) {
    // Get status of all API keys
    app.get('/api-keys/status', (req, res) => {
        try {
            const status = getApiKeysStatus();
            res.json({
                success: true,
                keys: status,
                totalKeys: status.length,
                note: 'Rotation is stateless - always starts from first key on each request',
                timestamp: new Date().toISOString()
            });
        } catch (error) {
            res.status(500).json({
                success: false,
                error: error.message
            });
        }
    });
}

module.exports = { setupApiKeyRoutes };

function setupHealthRoutes(app) {
    // GET / - Health check endpoint
    app.get('/', (req, res) => {
        res.status(200).json({
            message: 'WA bot running normally 🏃‍♂️',
            timestamp: new Date().toISOString(),
            status: 'online'
        });
    });

    // GET /health - Detailed health check
    app.get('/health', (req, res) => {
        res.status(200).json({
            status: 'healthy',
            uptime: process.uptime(),
            timestamp: new Date().toISOString(),
            memory: process.memoryUsage(),
            version: process.version
        });
    });
}

module.exports = { setupHealthRoutes };
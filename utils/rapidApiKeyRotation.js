const axios = require('axios');

/**
 * Load all RapidAPI keys from environment
 * Supports: rapid_api_key, rapid_api_key2, rapid_api_key3, etc.
 */
function loadApiKeys() {
    const keys = [];
    
    // Load rapid_api_key (first key without number)
    if (process.env.rapid_api_key) {
        keys.push({
            key: process.env.rapid_api_key,
            name: 'rapid_api_key'
        });
    }
    
    // Load rapid_api_key2, rapid_api_key3, etc.
    let index = 2;
    while (true) {
        const keyName = `rapid_api_key${index}`;
        const keyValue = process.env[keyName];
        
        if (!keyValue) break;
        
        keys.push({
            key: keyValue,
            name: keyName
        });
        index++;
    }
    
    if (keys.length === 0) {
        console.warn('⚠️ No RapidAPI keys found in environment variables!');
    } else {
        console.log(`✅ Loaded ${keys.length} RapidAPI key(s)`);
    }
    
    return keys;
}

// Load API keys once at startup
const API_KEYS = loadApiKeys();

/**
 * Check if error is rate limit (429)
 */
function isRateLimitError(error) {
    return error.response && error.response.status === 429;
}

/**
 * Make request with automatic key rotation on rate limit
 * STATELESS: Always starts from first key on each request
 * 
 * @param {Object} options - Axios request options
 * @param {Number} maxRetries - Maximum number of retries (default: number of keys)
 * @returns {Promise<Object>} - Axios response
 */
async function makeRequestWithRotation(options, maxRetries = null) {
    if (API_KEYS.length === 0) {
        throw new Error('No RapidAPI keys available');
    }
    
    if (!maxRetries) {
        maxRetries = API_KEYS.length;
    }
    
    let lastError = null;
    
    // Loop through all available keys (ALWAYS START FROM INDEX 0)
    for (let keyIndex = 0; keyIndex < maxRetries && keyIndex < API_KEYS.length; keyIndex++) {
        try {
            const currentKey = API_KEYS[keyIndex];
            
            // Inject current API key into headers
            if (!options.headers) {
                options.headers = {};
            }
            options.headers['x-rapidapi-key'] = currentKey.key;
            
            // Make request
            console.log(`📡 Making request with API key: ${currentKey.name} (attempt ${keyIndex + 1}/${maxRetries})`);
            const response = await axios.request(options);
            
            // Success! Return immediately
            return response;
            
        } catch (error) {
            lastError = error;
            const currentKey = API_KEYS[keyIndex];
            
            // Check if it's a rate limit error
            if (isRateLimitError(error)) {
                console.warn(`⚠️ Rate limit reached (429) on ${currentKey.name}`);
                
                // Check if there's a next key available
                if (keyIndex + 1 < API_KEYS.length) {
                    const nextKey = API_KEYS[keyIndex + 1];
                    console.log(`🔄 Switching to next API key: ${currentKey.name} → ${nextKey.name}`);
                    // Continue to next iteration with next key
                    continue;
                } else {
                    console.error('❌ All API keys exhausted');
                    break;
                }
            } else {
                // For non-rate-limit errors, throw immediately
                console.error(`❌ Request failed with error: ${error.message}`);
                throw error;
            }
        }
    }
    
    // If we're here, all retries failed
    console.error(`❌ All ${maxRetries} retry attempts failed`);
    throw lastError;
}

/**
 * Get list of all API keys (for monitoring)
 */
function getApiKeysStatus() {
    return API_KEYS.map((key, index) => ({
        name: key.name,
        index: index
    }));
}

module.exports = {
    makeRequestWithRotation,
    getApiKeysStatus,
    isRateLimitError
};

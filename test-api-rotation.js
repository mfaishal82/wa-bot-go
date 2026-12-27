/**
 * Test script untuk demonstrasi API Key Rotation (STATELESS)
 * 
 * Script ini untuk testing sistem rotasi API key tanpa perlu menjalankan bot WhatsApp
 * Setiap request SELALU dimulai dari key pertama
 * 
 * Cara menjalankan:
 * node test-api-rotation.js
 */

require('dotenv').config();
const { 
    makeRequestWithRotation, 
    getApiKeysStatus
} = require('./utils/rapidApiKeyRotation');

console.log('🧪 Testing RapidAPI Key Rotation System (STATELESS)\n');
console.log('='.repeat(60));

// Test 1: Show loaded keys
console.log('\n📋 Test 1: Loaded API Keys');
console.log('-'.repeat(60));
const status = getApiKeysStatus();
console.log(`Total keys loaded: ${status.length}`);
status.forEach((key, index) => {
    console.log(`  ${index + 1}. ${key.name}`);
});

if (status.length === 0) {
    console.log('\n❌ No API keys found!');
    console.log('💡 Add API keys to your .env file:');
    console.log('   rapid_api_key=your_key_here');
    console.log('   rapid_api_key2=your_second_key');
    console.log('   rapid_api_key3=your_third_key');
    process.exit(1);
}

// Test 2: Simulate multiple requests
async function testMultipleRequests() {
    console.log('\n✅ Test 2: Simulating Multiple Requests');
    console.log('-'.repeat(60));
    console.log('ℹ️  Each request ALWAYS starts from key 1\n');
    
    const options = {
        method: 'GET',
        url: 'https://jsonplaceholder.typicode.com/posts/1',
        headers: {}
    };
    
    for (let i = 1; i <= 3; i++) {
        console.log(`\n🔹 Request #${i}:`);
        try {
            const response = await makeRequestWithRotation(options);
            console.log(`   ✅ Success! Status: ${response.status}`);
        } catch (error) {
            console.log(`   ❌ Failed: ${error.message}`);
        }
    }
}

// Run all tests
async function runAllTests() {
    await testMultipleRequests();
    
    console.log('\n' + '='.repeat(60));
    console.log('✅ All tests completed!\n');
    
    console.log('💡 Key Points:');
    console.log('   ✓ Setiap request SELALU mulai dari rapid_api_key');
    console.log('   ✓ Jika key1 kena 429, otomatis coba key2');
    console.log('   ✓ Request berikutnya akan mulai dari key1 lagi');
    console.log('   ✓ Tidak ada state yang disimpan antar request');
    console.log('');
    console.log('🔗 Check status: GET http://localhost:4000/api-keys/status');
    console.log('');
}

// Run tests
runAllTests().catch(error => {
    console.error('\n❌ Test failed:', error.message);
    process.exit(1);
});

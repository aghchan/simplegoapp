const { withKit } = require('@simplegoapp/kit/metro');
const { getDefaultConfig } = require('expo/metro-config');

module.exports = withKit(getDefaultConfig(__dirname), { reservedPaths: require('./reserved-paths.json') });

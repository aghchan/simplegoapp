const { transformIgnorePatterns: presets } = require('jest-expo/jest-preset');

// the kit is shipped as source, so jest compiles it as it does the packages the preset already names
const transformIgnorePatterns = presets.map((pattern) => pattern.replace('(?!(', '(?!(@simplegoapp|'));
const ignored = ['<rootDir>/dist/', '<rootDir>/dist-ios/', '<rootDir>/e2e/'];

const project = (name, other, options) => ({
  displayName: name,
  preset: `jest-expo/${name}`,
  testMatch: ['<rootDir>/src/**/*.test.{ts,tsx}'],
  testPathIgnorePatterns: ['/node_modules/', `\\.${other}\\.test\\.tsx?$`, ...ignored],
  modulePathIgnorePatterns: ignored,
  transformIgnorePatterns,
  // the kit's own, by path: the fixture is the kit's proof, and an app writes its own
  setupFilesAfterEnv: [`<rootDir>/../test/setup.${name}.ts`],
  ...options,
});

module.exports = {
  verbose: true,
  projects: [
    project('ios', 'web'),
    project('web', 'ios', { testEnvironment: '<rootDir>/../test/environment.web.js' }),
  ],
};

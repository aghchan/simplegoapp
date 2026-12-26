const project = (name, other) => ({
  displayName: name,
  preset: `jest-expo/${name}`,
  testMatch: ['<rootDir>/src/**/*.test.{ts,tsx}'],
  testPathIgnorePatterns: ['/node_modules/', `\\.${other}\\.test\\.tsx?$`],
  setupFilesAfterEnv: [`<rootDir>/test/setup.${name}.ts`],
});

module.exports = { verbose: true, projects: [project('ios', 'web'), project('web', 'ios')] };

const { createRequire } = require('module');

// jest-expo's own copy: a second one, listed by the kit, could be of another version
const { default: Jsdom } = createRequire(require.resolve('jest-expo/package.json'))('jest-environment-jsdom');

/** jsdom with the parts of a browser's `fetch` it leaves out, which are Node's */
module.exports = class extends Jsdom {
  async setup() {
    await super.setup();
    const { global: page } = this;
    class PageRequest extends Request {
      constructor(input, init) {
        // a browser resolves an address against its page, and Node refuses one that is not whole
        super(typeof input === 'string' ? new URL(input, page.location.href) : input, init);
      }
    }
    Object.assign(page, { Request: PageRequest, Response, Headers, ReadableStream, AbortController, AbortSignal });
  }
};

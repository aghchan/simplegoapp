// Holds a web-only screen to its bundle: node check-bundles.mjs [webDir=dist] [iosDir=dist-ios]
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const webOnly = 'sga-fixture-web-only-7d1c';
const plain = 'sga-fixture-plain-4b9e';
const [webDir = 'dist', iosDir = 'dist-ios'] = process.argv.slice(2);

/** whether any file under the directory holds the marker, read as bytes: a compiled bundle is not text */
function holds(directory, marker) {
  return readdirSync(directory, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .some((entry) => readFileSync(join(entry.parentPath, entry.name)).includes(marker));
}

const broken = [
  [!holds(webDir, webOnly), 'the web-only marker is not in the web export'],
  [holds(iosDir, webOnly), 'the web-only marker is in the iPhone bundle'],
  // without this one, a bundle that hid every string would pass the line above
  [!holds(iosDir, plain), 'the plain marker is not in the iPhone bundle'],
].find(([failed]) => failed);

if (broken) {
  console.error(broken[1]);
  process.exit(1);
}

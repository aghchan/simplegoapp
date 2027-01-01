import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

import { RETURN_ADDRESS } from './src/client/returnAddress';

type Line = { indent: number; text: string };

const framework = 'github.com/aghchan/simplegoapp';
const required = ['client/package.json', 'go.mod', 'config.yml', 'client/src/app'];
const platforms = ['web', 'ios', 'android', 'native'];
const kitForm = '"@simplegoapp/kit": "github:aghchan/simplegoapp#<commit or tag>&path:/kit"';

/** the file's text, or null when nothing can be read there */
function read(path: string): string | null {
  try {
    return readFileSync(path, 'utf8');
  } catch {
    return null;
  }
}

function isDirectory(path: string): boolean {
  try {
    return statSync(path).isDirectory();
  } catch {
    return false;
  }
}

/** every file under root/directory, as sorted paths from root with `/` between parts; [] when it cannot be read */
function files(root: string, directory: string): string[] {
  try {
    return readdirSync(join(root, directory), { withFileTypes: true })
      .flatMap((entry) => {
        const path = `${directory}/${entry.name}`;

        return entry.isDirectory() ? files(root, path) : [path];
      })
      .sort();
  } catch {
    return [];
  }
}

/** a YAML text's lines that say something, each with its indentation and without its comment */
function yamlLines(text: string): Line[] {
  return text
    .split('\n')
    .map((line) => line.replace(/(^|\s)#.*$/, '').trimEnd())
    .filter((line) => line.trim() !== '')
    .map((line) => ({ indent: line.length - line.trimStart().length, text: line.trim() }));
}

/** the lines under the line at index: those that follow it with a deeper indentation */
function under(lines: Line[], index: number): Line[] {
  const rest = lines.slice(index + 1);
  const end = rest.findIndex((line) => line.indent <= lines[index].indent);

  return end === -1 ? rest : rest.slice(0, end);
}

/**
 * What the key, bare or in quotes, holds among the nearest entries of lines: its line's text and the lines under it;
 * null for none.
 */
function entry(lines: Line[], key: string): { value: string; inside: Line[] } | null {
  const indent = Math.min(...lines.map((line) => line.indent));
  const values = lines.map((line) =>
    line.indent === indent ? line.text.match(/^(['"]?)([^'":\s]+)\1\s*:(?:\s+(.*))?$/) : null);
  const index = values.findIndex((match) => match?.[2] === key);

  return index === -1 ? null : { value: values[index]?.[3]?.trim() ?? '', inside: under(lines, index) };
}

/** a flow mapping's start, `{`, after any directive, `---`, anchor and tag, on its own line or not */
const flowStart = /^(?:%.*\n|---\s+|[&!][^\s{]*\s*)*\{/;

/** whether an entry's value, on its line or under it, is a flow mapping, `{…}`, in which this reader finds no key */
function inFlow(found: { value: string; inside: Line[] } | null): boolean {
  return found !== null && flowStart.test([found.value, ...found.inside.map((line) => line.text)].join('\n').trimStart());
}

/** whether the whole text is one flow mapping, in which this reader finds no key */
const allFlow = (lines: Line[]): boolean => flowStart.test(lines.map((line) => line.text).join('\n'));

/** whether one of the nearest entries of lines writes its key in the `? key` form, which this reader does not follow */
function hasAskedKey(lines: Line[]): boolean {
  const indent = Math.min(...lines.map((line) => line.indent));

  return lines.some((line) => line.indent === indent && /^\?(\s|$)/.test(line.text));
}

const unquoted = (value: string): string => value.replace(/^(['"])(.*)\1$/, '$2');

/** the version go.mod requires the framework at, or null */
function frameworkVersion(goMod: string): string | null {
  for (const line of goMod.split('\n')) {
    const version = line.match(/^\s*(?:require\s+)?github\.com\/aghchan\/simplegoapp\s+(v\S+)/)?.[1];
    if (version) return version;
  }

  return null;
}

/** the commit or tag the manifest takes the kit at, or null when the kit is no dependency of that form */
function kitRef(manifest: string): string | null {
  try {
    const kit: unknown = JSON.parse(manifest)?.dependencies?.['@simplegoapp/kit'];

    if (typeof kit !== 'string') return null;

    return kit.match(/^github:aghchan\/simplegoapp#([^&#]+)&path:\/kit$/)?.[1] ?? null;
  } catch {
    return null;
  }
}

function sameCommit(ref: string, version: string): boolean {
  if (!/^[0-9a-f]{40}$/.test(ref)) return ref === version;

  return /^v\d+\.\d+\.\d+-.+-[0-9a-f]{12}$/.test(version) && version.endsWith(`-${ref.slice(0, 12)}`);
}

function kitProblems(manifest: string | null, goMod: string | null): string[] {
  const ref = manifest === null ? undefined : kitRef(manifest);
  const version = goMod === null ? undefined : frameworkVersion(goMod);

  return [
    ...(ref === null ? [`\`client/package.json\` must take the kit as ${kitForm}.`] : []),
    ...(version === null ? [`\`go.mod\` does not require ${framework}.`] : []),
    ...(ref && version && !sameCommit(ref, version)
      ? [`The kit is at ${ref} and \`go.mod\` is at ${version}: both must name one commit, or one tag.`]
      : []),
  ];
}

function callProblems(path: string, text: string): string[] {
  let open = 0;

  return yamlLines(text).flatMap((line) => {
    // a `{` that an earlier line opened and none closed: a flow mapping on several lines
    const inside = open > 0;
    open += line.text.split('{').length - line.text.split('}').length;

    // GitHub reads the owner and the repository in any case
    const call = line.text.match(/^(.*)\buses['"]?\s*:\s*(['"]?)aghchan\/simplegoapp\/[^@\s'"]*@([^\s'"]*)/i);
    if (!call) return [];

    // `,` and `}` are part of a branch's name, except in a flow mapping and outside quotes, where they end the value:
    // at the first of them on the line that opens the mapping, and a single one at the ref's end on a later line
    let ref = call[3];
    if (call[2] === '' && call[1].includes('{')) ref = ref.replace(/[,}].*$/, '');
    else if (call[2] === '' && inside) ref = ref.replace(/^([^,}]*)[,}]$/, '$1');
    if (ref === 'main') return [];

    return [`\`${path}\` calls aghchan/simplegoapp at \`${ref}\`; it must be \`main\`.`];
  });
}

/** whether a `permissions:` entry gives `contents: read` and nothing else */
function readsOnly(permissions: { value: string; inside: Line[] }): boolean {
  if (permissions.value !== '') return /^\{contents:read\}$/.test(permissions.value.replace(/\s/g, ''));

  return permissions.inside.length === 1 && /^contents:\s*read$/.test(permissions.inside[0].text);
}

function permissionProblems(path: string, text: string): string[] {
  const lines = yamlLines(text);
  const jobs = lines.length === 0 ? null : entry(lines, 'jobs');
  const client = jobs === null || jobs.inside.length === 0 ? null : entry(jobs.inside, 'client');
  const unread = allFlow(lines) || inFlow(jobs) || inFlow(client)
    || [lines, jobs?.inside ?? [], client?.inside ?? []].some((inside) => inside.length > 0 && hasAskedKey(inside));
  // a shape that cannot be read here is never a pass
  if (unread) return [`\`${path}\`: write \`jobs\` and the \`client\` job as blocks, a key to a line.`];
  if (client === null) return [];

  const own = client.inside.length === 0 ? null : entry(client.inside, 'permissions');
  const permissions = own ?? entry(lines, 'permissions');
  if (permissions !== null && readsOnly(permissions)) return [];

  return [`\`${path}\`: the \`client\` job needs \`permissions: contents: read\`.`];
}

function addressProblems(config: string | null): string[] {
  const lines = config === null ? [] : yamlLines(config);
  const auth = lines.length === 0 ? null : entry(lines, 'auth');
  const unread = allFlow(lines) || inFlow(auth)
    || [lines, auth?.inside ?? []].some((inside) => inside.length > 0 && hasAskedKey(inside));
  if (unread) return ['`config.yml`: write `auth` as a block, a key to a line.'];
  const address = auth === null || auth.inside.length === 0 ? null : entry(auth.inside, 'app_redirect_uri');
  const value = address === null ? '' : unquoted(address.value);

  if (value === '' || value === RETURN_ADDRESS) return [];

  return [`\`config.yml\`: auth.app_redirect_uri must be ${RETURN_ADDRESS}.`];
}

/**
 * A name as a workflow writes it: there `$` starts the next variable, so a name ends before it, and the prefix with
 * a variable, a command or an expression directly behind it is a name built when the workflow runs. Not claimed: a
 * name that goes on with one, `EXPO_PUBLIC_API_URL$SUFFIX`, which reads as the one name before another variable.
 */
const shellName = /EXPO_PUBLIC_(?:[A-Za-z0-9_]+|\$(?:\{\{.*?\}\}|\{[^}\n]*\}|\([^)\n]*\)|[A-Za-z_][A-Za-z0-9_]*))/g;

const quote = '[\'"`]';
/** what may stand between the parts of a key's brackets: space, parentheses and comments */
const gap = String.raw`(?:[\s()]|\/\*[\s\S]*?\*\/|\/\/[^\n]*)*`;
/**
 * A name as source writes it. Expo puts in the bundle any `process.env` key that starts so, in whatever case the
 * rest is: a string in brackets after `env`, which may hold anything up to its own quote, or an identifier, with any
 * letter and `$`. An identifier is looked for anywhere, a string only as such a key: any other string is prose.
 * Not claimed: a key whose string goes on over a line's end behind a backslash, and one built when the app runs,
 * which Expo does not put in the bundle.
 */
const sourceName = new RegExp(
  String.raw`\benv(?:${quote}${gap}\])?${gap}(?:\?\.)?${gap}\[${gap}(${quote})(EXPO_PUBLIC_(?:\\.|(?!\1)[^\\\n])*)\1${gap}\]` +
    String.raw`|EXPO_PUBLIC_[\p{ID_Continue}$\u200c\u200d]+`,
  'gu',
);

/** source with each `\u` and `\x` escape as the character it stands for, unless that one would end a string or a line */
function unescaped(source: string): string {
  return source.replace(/\\(?:u\{([0-9a-fA-F]{1,6})\}|u([0-9a-fA-F]{4})|x([0-9a-fA-F]{2}))/g, (escape, ...digits: string[]) => {
    const code = parseInt(digits.find((group) => typeof group === 'string') ?? '', 16);
    const character = code <= 0x10ffff ? String.fromCodePoint(code) : escape;

    return /['"`\\\n\r\u2028\u2029]/.test(character) ? escape : character;
  });
}

function variableProblems(path: string, text: string, pattern: RegExp): string[] {
  const names = new Set(Array.from(text.matchAll(pattern), (match) => match[2] ?? match[0]));
  names.delete('EXPO_PUBLIC_API_URL');

  return [...names]
    .sort()
    .map((name) => `\`${path}\` names ${name}; \`EXPO_PUBLIC_API_URL\` is the only \`EXPO_PUBLIC_\` variable.`);
}

/** the parts of a route file's name between its first dot and its extension */
function innerParts(path: string): string[] {
  return path.slice(path.lastIndexOf('/') + 1).split('.').slice(1, -1);
}

/**
 * One sentence for each problem of the app whose repository is at root, and [] for none. It reads text and runs
 * nothing, and it never throws: a file that is not there is one of the sentences.
 */
export function checkApp(root: string): string[] {
  const text = (path: string): string => read(join(root, path)) ?? '';
  const workflows = files(root, '.github/workflows').filter((path) => /\.ya?ml$/.test(path));
  const sources = files(root, 'client/src');
  const routes = files(root, 'client/src/app');

  return [
    ...required
      .filter((path) => (path === 'client/src/app' ? !isDirectory(join(root, path)) : read(join(root, path)) === null))
      .map((path) => `\`${path}\` is missing.`),
    ...kitProblems(read(join(root, 'client/package.json')), read(join(root, 'go.mod'))),
    ...workflows.flatMap((path) => callProblems(path, text(path))),
    ...workflows.flatMap((path) => permissionProblems(path, text(path))),
    ...addressProblems(read(join(root, 'config.yml'))),
    ...workflows.flatMap((path) => variableProblems(path, text(path), shellName)),
    ...sources.flatMap((path) => variableProblems(path, unescaped(text(path)), sourceName)),
    ...routes
      .filter((path) => platforms.includes(innerParts(path).at(-1) ?? ''))
      .map((path) => `\`${path}\`: a route file has no platform ending.`),
    ...routes
      .filter((path) => innerParts(path).some((part, index, all) => index < all.length - 1 || !platforms.includes(part)))
      .map((path) => `\`${path}\`: a route file has no dot in its name.`),
  ];
}

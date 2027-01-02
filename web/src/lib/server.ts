const NAME = /^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$/;
// These belong to the machine that served the page.
const LOCAL = /^\/api\/(login|logout|servers)([/?]|$)/;

/** The other server named in the address, '' for the machine that served the page. */
export function chosenServer(): string {
  const name = new URLSearchParams(window.location.search).get('server') ?? '';
  return NAME.test(name) ? name : '';
}

export function apiPath(path: string): string {
  const name = chosenServer();
  return name && !LOCAL.test(path) ? `/servers/${name}${path}` : path;
}

export function storageKey(key: string): string {
  const name = chosenServer();
  return name ? `${key}:${name}` : key;
}

export function serverHref(name: string): string {
  return name ? `/?server=${name}` : '/';
}

/** Loads the page again for another server. */
export function chooseServer(name: string): void {
  if (name !== chosenServer()) window.location.assign(serverHref(name));
}

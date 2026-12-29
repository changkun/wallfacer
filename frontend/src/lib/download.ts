/** Hands what is at an address to the browser, to be kept as a file with this name. */
export function download(address: string, name: string) {
  Object.assign(document.createElement('a'), { href: address, download: name }).click();
}

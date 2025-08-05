export function warn(source: string, message: string): void {
  console.warn(`[${source}] ${message}`);
}

export function debug(source: string, message: string): void {
  console.debug(`[${source}] ${message}`);
}

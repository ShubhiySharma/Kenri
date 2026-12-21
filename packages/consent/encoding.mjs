const CHUNK_SIZE = 0x8000;

/**
 * Convert a Uint8Array (or ArrayBuffer) to a standard base64 string without Node Buffer.
 */
export function bytesToBase64(input) {
  const bytes = input instanceof Uint8Array ? input : new Uint8Array(input);
  let binary = '';
  for (let i = 0; i < bytes.length; i += CHUNK_SIZE) {
    binary += String.fromCharCode(...bytes.subarray(i, i + CHUNK_SIZE));
  }
  return globalThis.btoa(binary);
}

/**
 * Decode a base64 (or base64url) string to a Uint8Array without Node Buffer.
 */
export function base64ToBytes(encoded) {
  if (typeof encoded !== 'string') {
    throw new Error('Encoded value must be a base64 string');
  }
  const normalized = encoded.replace(/-/g, '+').replace(/_/g, '/');
  const padded = normalized.padEnd(normalized.length + ((4 - (normalized.length % 4)) % 4), '=');
  const binary = globalThis.atob(padded);
  const out = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) {
    out[i] = binary.charCodeAt(i);
  }
  return out;
}

/**
 * Convert a Uint8Array (or ArrayBuffer) to an unpadded base64url string.
 */
export function bytesToBase64Url(input) {
  return bytesToBase64(input).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

/**
 * Decode a base64url string to a Uint8Array.
 */
export function base64UrlToBytes(encoded) {
  return base64ToBytes(encoded);
}

// ADR-0006: AES-256-GCM vault with PBKDF2-HMAC-SHA256 (>= 600,000 iterations).
import { bytesToBase64, base64ToBytes } from './encoding.mjs';

export const MIN_PBKDF2_ITERATIONS = 600_000;

const subtle = () => globalThis.crypto.subtle;

export async function deriveVaultKey(passphrase, saltBytes, iterations = MIN_PBKDF2_ITERATIONS) {
  if (iterations < MIN_PBKDF2_ITERATIONS) {
    throw new Error(`PBKDF2 iterations must be >= ${MIN_PBKDF2_ITERATIONS}`);
  }
  const baseKey = await subtle().importKey(
    'raw',
    new TextEncoder().encode(passphrase),
    'PBKDF2',
    false,
    ['deriveKey'],
  );
  return subtle().deriveKey(
    { name: 'PBKDF2', salt: saltBytes, iterations, hash: 'SHA-256' },
    baseKey,
    { name: 'AES-GCM', length: 256 },
    false,
    ['encrypt', 'decrypt'],
  );
}

export async function encryptVault(passphrase, profileObj, iterations = MIN_PBKDF2_ITERATIONS) {
  const salt = globalThis.crypto.getRandomValues(new Uint8Array(16));
  const nonce = globalThis.crypto.getRandomValues(new Uint8Array(12)); // 96-bit nonce
  const key = await deriveVaultKey(passphrase, salt, iterations);
  const plaintext = new TextEncoder().encode(JSON.stringify(profileObj));
  const ciphertext = new Uint8Array(await subtle().encrypt({ name: 'AES-GCM', iv: nonce }, key, plaintext));
  return {
    kdf: 'PBKDF2-HMAC-SHA256',
    iterations,
    salt: bytesToBase64(salt),
    nonce: bytesToBase64(nonce),
    ciphertext: bytesToBase64(ciphertext),
  };
}

export async function decryptVault(passphrase, envelope) {
  const salt = base64ToBytes(envelope.salt);
  const nonce = base64ToBytes(envelope.nonce);
  const ciphertext = base64ToBytes(envelope.ciphertext);
  const key = await deriveVaultKey(passphrase, salt, envelope.iterations);
  const plainBuf = await subtle().decrypt({ name: 'AES-GCM', iv: nonce }, key, ciphertext);
  return JSON.parse(new TextDecoder().decode(plainBuf));
}

// #68: WebAuthn PRF key-derivation option (32-byte PRF output -> HKDF/AES-256-GCM).
export async function deriveVaultKeyFromPRF(prfOutputBytes, saltBytes) {
  const baseKey = await subtle().importKey('raw', prfOutputBytes, 'HKDF', false, ['deriveKey']);
  return subtle().deriveKey(
    { name: 'HKDF', hash: 'SHA-256', salt: saltBytes, info: new TextEncoder().encode('kenri-vault-v1') },
    baseKey,
    { name: 'AES-GCM', length: 256 },
    false,
    ['encrypt', 'decrypt'],
  );
}

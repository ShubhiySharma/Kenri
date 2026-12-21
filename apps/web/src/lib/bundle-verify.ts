// Client-side bundle verification: real SHA-256 entry digests and ECDSA
// P-256 signature checking via WebCrypto, matching tools/bundle (Go).
//
// The Go tool signs sha256(json.Marshal(entries)) with ECDSA ASN.1/DER.
// Here we rebuild the same canonical payload (sorted keys, Go's HTML
// escaping), convert the DER signature to the raw r||s form WebCrypto
// expects, and verify against a configured public key — never a key
// that arrives inside the bundle itself.
export interface BundleManifest {
  entries: Record<string, string>;
  rulepacks: Array<{
    schema_version: number;
    id: string;
    version: string;
    status: string;
    jurisdiction: string;
    authority: string;
    effective: { from: string; to?: string | null };
    inputs: Array<{ id: string; type: string; currency?: string; mutable?: boolean; ask?: string }>;
    parameters?: unknown[];
    derived?: unknown[];
    criteria: Array<{ id: string; kind: string; when?: string; source: string; clause: string; reason_key?: string; text_key?: string }>;
  }>;
  signature_hex: string;
  public_key_pem?: string;
}

export interface BundleVerification {
  ok: boolean;
  errors: string[];
}

const HEX_64 = /^[0-9a-f]{64}$/i;

export function isValidBundle(data: unknown): data is BundleManifest {
  if (!data || typeof data !== "object") return false;
  const b = data as BundleManifest;
  if (!b.entries || typeof b.entries !== "object" || Array.isArray(b.entries)) return false;
  const digests = Object.values(b.entries);
  if (digests.length === 0 || !digests.every((d) => typeof d === "string" && HEX_64.test(d))) return false;
  if (!Array.isArray(b.rulepacks) || b.rulepacks.length === 0) return false;
  if (!b.rulepacks.every((r) => r && typeof r.id === "string" && r.id !== "")) return false;
  return typeof b.signature_hex === "string" && /^[0-9a-f]+$/i.test(b.signature_hex);
}

/** Canonical signed payload: Go json.Marshal of a map (sorted keys). */
export function canonicalEntriesPayload(entries: Record<string, string>): string {
  const sorted: Record<string, string> = {};
  for (const key of Object.keys(entries).sort()) sorted[key] = entries[key];
  return JSON.stringify(sorted)
    .replace(/</g, "\\u003c")
    .replace(/>/g, "\\u003e")
    .replace(/&/g, "\\u0026");
}

export function hexToBytes(hex: string): Uint8Array {
  if (!/^[0-9a-f]*$/i.test(hex) || hex.length % 2 !== 0) {
    throw new Error("invalid hex string");
  }
  const bytes = new Uint8Array(hex.length / 2);
  for (let i = 0; i < bytes.length; i++) {
    bytes[i] = parseInt(hex.slice(i * 2, i * 2 + 2), 16);
  }
  return bytes;
}

export function bytesToHex(bytes: Uint8Array): string {
  return Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}

/** Convert an ECDSA ASN.1/DER signature (Go SignASN1) to raw r||s. */
export function derSignatureToRaw(der: Uint8Array): Uint8Array {
  let offset = 0;
  const readLength = (): number => {
    const first = der[offset++];
    if (first < 0x80) return first;
    const count = first & 0x7f;
    let length = 0;
    for (let i = 0; i < count; i++) length = (length << 8) | der[offset++];
    return length;
  };
  if (der[offset++] !== 0x30) throw new Error("signature is not a DER sequence");
  readLength();
  const readInteger = (): Uint8Array => {
    if (der[offset++] !== 0x02) throw new Error("signature integer missing");
    const length = readLength();
    let value = der.slice(offset, offset + length);
    offset += length;
    while (value.length > 32 && value[0] === 0) value = value.slice(1);
    if (value.length > 32) throw new Error("signature integer too large for P-256");
    const padded = new Uint8Array(32);
    padded.set(value, 32 - value.length);
    return padded;
  };
  const raw = new Uint8Array(64);
  raw.set(readInteger(), 0);
  raw.set(readInteger(), 32);
  return raw;
}

async function importPublicKey(key: CryptoKey | string): Promise<CryptoKey> {
  if (typeof key !== "string") return key;
  const base64 = key.replace(/-----[^-]+-----/g, "").replace(/\s+/g, "");
  const der = Uint8Array.from(atob(base64), (c) => c.charCodeAt(0));
  return crypto.subtle.importKey(
    "spki",
    der,
    { name: "ECDSA", namedCurve: "P-256" },
    false,
    ["verify"],
  );
}

export async function sha256Hex(data: Uint8Array | string): Promise<string> {
  const bytes = typeof data === "string" ? new TextEncoder().encode(data) : data;
  const digest = await crypto.subtle.digest("SHA-256", bytes);
  return bytesToHex(new Uint8Array(digest));
}

/**
 * Verify a bundle end to end. `files` maps entry paths to their raw
 * contents; every entry must be present and hash to its recorded
 * digest, entries and rulepacks must not diverge in count, and the
 * signature must verify against the configured public key.
 */
export async function verifyBundle(
  data: unknown,
  files: Record<string, Uint8Array | string>,
  publicKey: CryptoKey | string,
): Promise<BundleVerification> {
  const errors: string[] = [];
  if (!isValidBundle(data)) {
    return { ok: false, errors: ["bundle manifest is malformed"] };
  }
  if (Object.keys(data.entries).length !== data.rulepacks.length) {
    errors.push(
      `entries (${Object.keys(data.entries).length}) and rulepacks (${data.rulepacks.length}) diverge`,
    );
  }
  const seenIds = new Set<string>();
  for (const rulepack of data.rulepacks) {
    if (seenIds.has(rulepack.id)) errors.push(`duplicate rulepack id ${rulepack.id}`);
    seenIds.add(rulepack.id);
  }
  for (const [path, expected] of Object.entries(data.entries)) {
    const content = files[path];
    if (content === undefined) {
      errors.push(`missing file for entry ${path}`);
      continue;
    }
    const actual = await sha256Hex(content);
    if (actual !== expected.toLowerCase()) {
      errors.push(`digest mismatch for ${path}: manifest ${expected}, actual ${actual}`);
    }
  }
  try {
    const key = await importPublicKey(publicKey);
    // WebCrypto hashes with SHA-256 itself, matching Go signing the
    // SHA-256 digest of this same canonical payload.
    const payload = new TextEncoder().encode(canonicalEntriesPayload(data.entries));
    const valid = await crypto.subtle.verify(
      { name: "ECDSA", hash: "SHA-256" },
      key,
      derSignatureToRaw(hexToBytes(data.signature_hex)),
      payload,
    );
    if (!valid) errors.push("ECDSA P-256 signature verification failed");
  } catch (err) {
    errors.push(`signature verification error: ${err instanceof Error ? err.message : String(err)}`);
  }
  return { ok: errors.length === 0, errors };
}

import { verifyReceipt } from './receipts.mjs';

const RANK = {
  self_declared: 0,
  document_extracted: 1,
  partially_verified: 1,
  issuer_verified: 2,
  verified: 2,
};

/**
 * Computes weakest-link decision assurance across all inputs used (§4.11).
 */
export function computeDecisionAssurance(provenances) {
  if (!provenances || provenances.length === 0) return 'self_declared';
  let minRank = 2;
  for (const p of provenances) {
    const r = RANK[p] ?? 0;
    if (r < minRank) minRank = r;
  }
  return minRank === 2 ? 'verified' : minRank === 1 ? 'partially_verified' : 'self_declared';
}

/**
 * Deterministic mock ClaimProvider (ADR-0006 / §6.2) for DigiLocker / SD-JWT VC flows.
 */
export class MockClaimProvider {
  constructor(id = 'mock', issuer = 'mock-issuer.kenri.local') {
    this.id = id;
    this.issuer = issuer;
  }

  async request(scope, signedReceipt, publicKey, fixtureValues = {}) {
    const valid = await verifyReceipt(publicKey, signedReceipt);
    if (!valid) {
      throw new Error('Invalid consent receipt signature');
    }
    const payload = signedReceipt.payload || {};
    if (payload.expires_at && Date.parse(payload.expires_at) <= Date.now()) {
      throw new Error('Consent receipt has expired');
    }
    // Only fields the receipt actually consented to may be released.
    if (Array.isArray(payload.scope)) {
      const outside = scope.filter((field) => !payload.scope.includes(field));
      if (outside.length > 0) {
        throw new Error(`Fields outside consent scope: ${outside.join(', ')}`);
      }
    }
    return scope.map((field) => ({
      type: field,
      value: fixtureValues[field] ?? null,
      issuer: this.issuer,
      issuedAt: signedReceipt.payload.issued_at,
      provenance: 'issuer_verified',
      proof: { alg: signedReceipt.alg, provider: this.id },
    }));
  }
}

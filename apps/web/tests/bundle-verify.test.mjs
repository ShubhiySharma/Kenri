import assert from "node:assert/strict";
import { createHash, generateKeyPairSync, sign } from "node:crypto";
import test from "node:test";
import {
  canonicalEntriesPayload,
  isValidBundle,
  verifyBundle,
} from "../src/lib/bundle-verify.ts";

function makeBundle() {
  const files = {
    "rulepacks/in/example/0.1.0.yaml": "id: in.example\n",
    "rulepacks/uk/example/0.1.0.yaml": "id: uk.example\n",
  };
  const entries = {};
  for (const [path, content] of Object.entries(files)) {
    entries[path] = createHash("sha256").update(content).digest("hex");
  }
  const { publicKey, privateKey } = generateKeyPairSync("ec", { namedCurve: "P-256" });
  // Mirror tools/bundle: ECDSA ASN.1 over sha256(json.Marshal(entries)).
  const signature = sign("sha256", Buffer.from(canonicalEntriesPayload(entries)), {
    key: privateKey,
    dsaEncoding: "der",
  });
  const bundle = {
    entries,
    rulepacks: [{ id: "in.example" }, { id: "uk.example" }],
    signature_hex: signature.toString("hex"),
  };
  const publicKeyPem = publicKey.export({ type: "spki", format: "pem" });
  return { bundle, files, publicKeyPem };
}

test("valid bundle verifies end to end", async () => {
  const { bundle, files, publicKeyPem } = makeBundle();
  assert.equal(isValidBundle(bundle), true);
  const result = await verifyBundle(bundle, files, publicKeyPem);
  assert.deepEqual(result, { ok: true, errors: [] });
});

test("tampered file content fails its digest", async () => {
  const { bundle, files, publicKeyPem } = makeBundle();
  files["rulepacks/in/example/0.1.0.yaml"] = "id: tampered\n";
  const result = await verifyBundle(bundle, files, publicKeyPem);
  assert.equal(result.ok, false);
  assert.match(result.errors.join("\n"), /digest mismatch/);
});

test("tampered manifest digest fails signature and digest", async () => {
  const { bundle, files, publicKeyPem } = makeBundle();
  bundle.entries["rulepacks/in/example/0.1.0.yaml"] = "0".repeat(64);
  const result = await verifyBundle(bundle, files, publicKeyPem);
  assert.equal(result.ok, false);
  assert.match(result.errors.join("\n"), /signature verification failed/);
});

test("entries/rulepacks divergence is rejected", async () => {
  const { bundle, files, publicKeyPem } = makeBundle();
  bundle.rulepacks = [{ id: "in.example" }];
  const result = await verifyBundle(bundle, files, publicKeyPem);
  assert.equal(result.ok, false);
  assert.match(result.errors.join("\n"), /diverge/);
});

test("missing entry file and malformed bundles are rejected", async () => {
  const { bundle, files, publicKeyPem } = makeBundle();
  delete files["rulepacks/uk/example/0.1.0.yaml"];
  const result = await verifyBundle(bundle, files, publicKeyPem);
  assert.equal(result.ok, false);
  assert.match(result.errors.join("\n"), /missing file/);

  assert.equal(isValidBundle(null), false);
  assert.equal(isValidBundle({ entries: {}, rulepacks: [], signature_hex: "ab" }), false);
  assert.equal(
    isValidBundle({ entries: { a: "not-a-digest" }, rulepacks: [{ id: "x" }], signature_hex: "ab" }),
    false,
  );
  const malformed = await verifyBundle({ nope: true }, {}, publicKeyPem);
  assert.equal(malformed.ok, false);
});

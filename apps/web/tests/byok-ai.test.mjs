import assert from "node:assert/strict";
import test from "node:test";
import { extractMetadataFromText, MAX_BULK_ROWS, parseBulkInput } from "../src/lib/byok-ai.ts";

const validRow = {
  title: "Housing Support Grant",
  region: "United Kingdom",
  category: "Housing",
  authority: "GOV.UK",
  description: "Monthly support payment for eligible low-income households.",
  source: "https://www.gov.uk/housing-benefit",
};

test("parseBulkInput parses valid JSON arrays", () => {
  const result = parseBulkInput(JSON.stringify([validRow]));
  assert.equal(result.errors.length, 0);
  assert.equal(result.valid.length, 1);
  assert.equal(result.valid[0].title, validRow.title);
});

test("parseBulkInput returns clean error on invalid JSON syntax", () => {
  const result = parseBulkInput('[{"title": "Broken JSON"');
  assert.deepEqual(result.valid, []);
  assert.equal(result.errors.length, 1);
  assert.match(result.errors[0], /Invalid JSON syntax/i);
});

test("parseBulkInput rejects non-array JSON root", () => {
  const result = parseBulkInput(JSON.stringify(validRow));
  assert.deepEqual(result.valid, []);
  assert.deepEqual(result.errors, ["JSON root must be an array."]);
});

test("parseBulkInput reports row-level error for non-object JSON elements", () => {
  const result = parseBulkInput(JSON.stringify([validRow, null, "bad"]));
  assert.equal(result.valid.length, 1);
  assert.equal(result.errors.length, 2);
  assert.match(result.errors[0], /^Row 2:/);
  assert.match(result.errors[1], /^Row 3:/);
});

test("parseBulkInput rejects oversized JSON batches (>200 rows)", () => {
  const rows = Array.from({ length: MAX_BULK_ROWS + 1 }, (_, i) => ({
    ...validRow,
    title: `Scheme ${i + 1}`,
  }));
  const result = parseBulkInput(JSON.stringify(rows));
  assert.deepEqual(result.valid, []);
  assert.equal(result.errors.length, 1);
  assert.match(result.errors[0], /maximum of 200 rows/i);
});

test("parseBulkInput handles unclosed CSV quotes in header and data rows", () => {
  const badHeader = [
    'title,region,"category,authority,description,source',
    'Grant,UK,Housing,GOV.UK,"Long enough description text",https://www.gov.uk/test',
  ].join("\n");
  const headerResult = parseBulkInput(badHeader);
  assert.deepEqual(headerResult.valid, []);
  assert.match(headerResult.errors[0], /Header row: malformed CSV \(unclosed quote\)/);

  const badRow = [
    "title,region,category,authority,description,source",
    '"Valid Grant",UK,Housing,GOV.UK,"Monthly support payment for eligible households.",https://www.gov.uk/ok',
    '"Unclosed Grant",UK,Housing,GOV.UK,"Missing closing quote here.,https://www.gov.uk/bad',
  ].join("\n");
  const rowResult = parseBulkInput(badRow);
  assert.equal(rowResult.valid.length, 1);
  assert.equal(rowResult.errors.length, 1);
  assert.match(rowResult.errors[0], /^Row 2: malformed CSV \(unclosed quote\)/);
});

test("parseBulkInput rejects oversized CSV batches (>200 rows)", () => {
  const header = "title,region,category,authority,description,source";
  const dataRow = 'Grant,UK,Housing,GOV.UK,"Monthly support payment for eligible households.",https://www.gov.uk/ok';
  const csv = [header, ...Array.from({ length: MAX_BULK_ROWS + 1 }, () => dataRow)].join("\n");
  const result = parseBulkInput(csv);
  assert.deepEqual(result.valid, []);
  assert.equal(result.errors.length, 1);
  assert.match(result.errors[0], /maximum of 200 rows/i);
});

test("parseBulkInput excludes incomplete trailing CSV rows before the limit check", () => {
  const header = " title , region , category , authority , description , source ";
  const dataRow = 'Grant,UK,Housing,GOV.UK,"Monthly support payment for eligible households.",https://www.gov.uk/ok';
  const incompleteRow = '"Unclosed Grant",UK,Housing,GOV.UK,"Missing closing quote';
  const csv = [header, ...Array.from({ length: MAX_BULK_ROWS }, () => dataRow), incompleteRow].join("\n");
  const result = parseBulkInput(csv);
  assert.equal(result.valid.length, MAX_BULK_ROWS);
  assert.equal(result.errors.length, 1);
  assert.match(result.errors[0], /^Row 201: malformed CSV \(unclosed quote\)/);
});

test("parseBulkInput validates balanced short CSV records", () => {
  const csv = [
    "title,region,category,authority,description,source",
    "Grant,UK,Housing,GOV.UK",
  ].join("\n");

  const result = parseBulkInput(csv);
  assert.deepEqual(result.valid, []);
  assert.equal(result.errors.length, 1);
  assert.match(result.errors[0], /^Row 1: invalid or missing required fields/);
});

test("parseBulkInput rejects object or array values in scalar JSON fields", () => {
  const result = parseBulkInput(JSON.stringify([
    validRow,
    { ...validRow, title: { nested: "bad" } },
    { ...validRow, slug: ["bad-slug"] },
    { ...validRow, evidence: { url: "https://example.com" } },
  ]));
  assert.equal(result.valid.length, 1);
  assert.equal(result.errors.length, 3);
  assert.match(result.errors[0], /^Row 2: field "title" must be a primitive value/);
  assert.match(result.errors[1], /^Row 3: field "slug" must be a primitive value/);
  assert.match(result.errors[2], /^Row 4: field "evidence" must be a primitive value/);
});

test("parseBulkInput preserves quoted multi-line CSV fields", () => {
  const csv = [
    "title,region,category,authority,description,source,evidence",
    '"Help to Save","United Kingdom","Income & savings","HMRC","A savings scheme',
    'that spans multiple lines.","https://www.gov.uk/help-to-save","Official guidance"',
  ].join("\n");

  const result = parseBulkInput(csv);
  assert.equal(result.errors.length, 0);
  assert.equal(result.valid.length, 1);
  assert.equal(result.valid[0].title, "Help to Save");
  assert.match(result.valid[0].description, /multiple lines/);
});

test("extractMetadataFromText recognizes supported government domains", () => {
  const cases = [
    ["https://www.gov.br/example", "Brazil", "Governo Federal do Brasil"],
    ["https://www.gob.mx/example", "Mexico", "Gobierno de México"],
    ["https://www.go.ke/example", "Kenya", "Government of Kenya"],
    ["https://www.gov.ph/example", "Philippines", "Philippine Government"],
    ["https://www.go.jp/example", "Japan", "Government of Japan"],
    ["https://www.govt.nz/example", "New Zealand", "New Zealand Government"],
    ["https://www.gov.ng/example", "Nigeria", "Federal Government of Nigeria"],
    ["https://www.gouv.fr/example", "France", "Gouvernement français"],
    ["https://www.bund.de/example", "Germany", "Bundesregierung"],
    ["https://gov.za/example", "South Africa", "South African Government"],
    ["https://www.gov.za/example", "South Africa", "South African Government"],
  ];

  for (const [source, region, authority] of cases) {
    const metadata = extractMetadataFromText(source, "Official guidance");
    assert.equal(metadata.region, region, source);
    assert.equal(metadata.authority, authority, source);
  }
});

import { draftSchemeWithAI } from "../src/lib/byok-ai.ts";

test("draftSchemeWithAI aborts with a clear timeout message", async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async (url, init) => {
    // Respect the AbortSignal if the caller passes one
    if (init?.signal) {
      await new Promise((resolve, reject) => {
        init.signal.addEventListener("abort", () => reject(new DOMException("Aborted", "AbortError")));
      });
    }
    return new Promise(() => {}); // never resolves otherwise
  };

  try {
    await assert.rejects(
      () => draftSchemeWithAI({
        provider: "gemini",
        apiKey: "test-key",
        sourceUrl: "https://www.gov.uk/example",
        sourceNotes: "Some guidance",
      }),
      /timed out/i,
    );
  } finally {
    globalThis.fetch = originalFetch;
  }
});
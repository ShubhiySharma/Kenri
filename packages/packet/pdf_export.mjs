// Client-side printable/PDF-ready packet summary generator (#61, #220).
//
// The HTML summary is deliberately answer-free: it carries the scheme,
// the outcome, official source links, clause citations and the document
// checklist, but never the citizen's eligibility answers or mapped form
// fields. Everything interpolated into the markup is escaped, and only
// http(s) URLs are rendered as links, so scheme metadata cannot inject
// markup or a javascript:/data: href into a printed packet.
import { buildChecklist } from './checklist.mjs';

const HTML_ESCAPES = {
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
};

/** Escape a value for safe interpolation into HTML text or attributes. */
export function escapeHtml(value) {
  return String(value ?? '').replace(/[&<>"']/g, (ch) => HTML_ESCAPES[ch]);
}

/**
 * Return the URL only when it is an absolute http(s) URL. Anything else
 * (javascript:, data:, protocol-relative, malformed, non-string) yields
 * null so callers can simply omit the link.
 */
export function safeHttpUrl(value) {
  if (typeof value !== 'string' || value.trim() === '') return null;
  let url;
  try {
    url = new URL(value.trim());
  } catch {
    return null;
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') return null;
  return url.href;
}

function text(value) {
  return typeof value === 'string' && value.trim() !== '' ? value.trim() : null;
}

function schemeTitle(decision, scheme) {
  return (
    text(scheme?.names?.en) ||
    text(scheme?.title) ||
    text(scheme?.name) ||
    text(decision.scheme_id) ||
    'Kenri Application Packet'
  );
}

// Checklist items carry an i18n text key (e.g. "v.enrolment_certificate").
// Until a locale bundle is wired in here, show a readable form of the key
// rather than the raw dotted identifier.
function checklistLabel(item) {
  const raw = text(item.textKey) || text(item.id) || 'Document to verify';
  const last = raw.split('.').pop();
  const words = last.replace(/[_-]+/g, ' ').trim();
  return words === '' ? raw : words.charAt(0).toUpperCase() + words.slice(1);
}

function metaRow(label, value) {
  if (!value) return '';
  return `      <div><dt>${escapeHtml(label)}</dt><dd>${escapeHtml(value)}</dd></div>\n`;
}

function linkRow(label, value) {
  const url = safeHttpUrl(value);
  if (!url) return '';
  const href = escapeHtml(url);
  return `      <div><dt>${escapeHtml(label)}</dt><dd><a href="${href}" rel="noopener noreferrer">${href}</a></dd></div>\n`;
}

function checklistHtml(decision) {
  const { items } = buildChecklist(decision);
  if (items.length === 0) {
    return '    <p>No documents to verify for this decision.</p>\n';
  }
  const verifyById = new Map(
    (Array.isArray(decision.verify) ? decision.verify : []).map((v) => [v?.id, v]),
  );
  const rows = items
    .map((item) => {
      const citation = [
        text(item.sourceId) ? `Source: ${item.sourceId}` : null,
        text(item.clause) ? `Clause ${item.clause}` : null,
      ]
        .filter(Boolean)
        .join(', ');
      const sourceUrl = safeHttpUrl(verifyById.get(item.id)?.source_url);
      const sourceLink = sourceUrl
        ? ` <a href="${escapeHtml(sourceUrl)}" rel="noopener noreferrer">official source</a>`
        : '';
      const citationHtml = citation
        ? ` <span class="citation">(${escapeHtml(citation)})</span>`
        : '';
      return `      <li><label><input type="checkbox" disabled> ${escapeHtml(checklistLabel(item))}</label>${citationHtml}${sourceLink}</li>`;
    })
    .join('\n');
  return `    <ul class="checklist">\n${rows}\n    </ul>\n`;
}

/**
 * Build a self-contained, escaped, printable HTML summary for a decision.
 *
 * @param {object} decision Decision record (scheme_id, version, outcome,
 *   as_of, decision_digest, verify[]). Answer/profile fields on the record
 *   are ignored and never rendered.
 * @param {object} [scheme] Catalog entry (names/title, authority,
 *   benefit_summary/description, official_url, application_url).
 * @returns {string} A complete HTML document with inline print styling and
 *   no external resources.
 */
export function buildPrintablePacketHtml(decision, scheme = {}) {
  if (!decision || typeof decision !== 'object' || Array.isArray(decision)) {
    throw new TypeError('buildPrintablePacketHtml: decision must be an object');
  }
  const title = schemeTitle(decision, scheme);
  const description = text(scheme?.benefit_summary) || text(scheme?.description);

  return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Kenri Application Packet — ${escapeHtml(title)}</title>
<style>
  body { font-family: system-ui, sans-serif; margin: 2rem; color: #111; line-height: 1.5; }
  h1 { font-size: 1.4rem; margin-bottom: 0.25rem; }
  .authority { color: #444; margin-top: 0; }
  dl { display: grid; grid-template-columns: max-content 1fr; gap: 0.25rem 1rem; }
  dl div { display: contents; }
  dt { font-weight: 600; }
  dd { margin: 0; overflow-wrap: anywhere; }
  .checklist { list-style: none; padding-left: 0; }
  .checklist li { margin: 0.4rem 0; }
  .citation { color: #444; }
  .note { color: #444; font-size: 0.9rem; }
  @media print {
    body { margin: 0; }
    a { color: inherit; text-decoration: none; }
    .checklist input { appearance: none; width: 0.9em; height: 0.9em; border: 1px solid #111; }
  }
</style>
</head>
<body>
  <h1>${escapeHtml(title)}</h1>
${text(scheme?.authority) ? `  <p class="authority">${escapeHtml(scheme.authority)}</p>\n` : ''}${description ? `  <p>${escapeHtml(description)}</p>\n` : ''}  <dl>
${metaRow('Scheme', text(decision.scheme_id))}${metaRow('Rulepack version', text(decision.version))}${metaRow('Outcome', text(decision.outcome))}${metaRow('As of', text(decision.as_of))}${metaRow('Decision digest', text(decision.decision_digest))}${linkRow('Official source', scheme?.official_url)}${linkRow('Apply', scheme?.application_url)}  </dl>
  <h2>Document checklist</h2>
${checklistHtml(decision)}  <p class="note">This summary contains no personal eligibility answers. Confirm the details against the official source before applying.</p>
</body>
</html>
`;
}

function looksLikeScheme(value) {
  return Boolean(
    value &&
      typeof value === 'object' &&
      !('fields' in value) &&
      ('official_url' in value || 'application_url' in value || 'authority' in value || 'names' in value),
  );
}

/**
 * Backward-compatible packet object, now with the printable HTML summary
 * attached as `html`. The mapped form fields stay on the returned object
 * for the caller that produced them, but are never copied into the HTML.
 *
 * Accepts either (decision, mappedForm, scheme) or (decision, scheme).
 */
export function buildPrintablePacket(decision, mappedForm, scheme) {
  const resolvedScheme = scheme ?? (looksLikeScheme(mappedForm) ? mappedForm : {});
  const resolvedForm = looksLikeScheme(mappedForm) && !scheme ? null : mappedForm;
  return {
    title: `Kenri Application Packet — ${decision?.scheme_id}`,
    decisionDigest: decision?.decision_digest,
    outcome: decision?.outcome,
    fields: resolvedForm?.fields || {},
    verifyItems: decision?.verify || [],
    html: buildPrintablePacketHtml(decision, resolvedScheme),
  };
}

// National identifier guard: rejects SSN & Verhoeff-valid Aadhaar numbers before storage.
const D = [
  [0,1,2,3,4,5,6,7,8,9],[1,2,3,4,0,6,7,8,9,5],[2,3,4,0,1,7,8,9,5,6],[3,4,0,1,2,8,9,5,6,7],[4,0,1,2,3,9,5,6,7,8],
  [5,9,8,7,6,0,4,3,2,1],[6,5,9,8,7,1,0,4,3,2],[7,6,5,9,8,2,1,0,4,3],[8,7,6,5,9,3,2,1,0,4],[9,8,7,6,5,4,3,2,1,0],
];
const P = [
  [0,1,2,3,4,5,6,7,8,9],[1,5,7,6,2,8,3,0,9,4],[5,8,0,3,7,9,6,1,4,2],[8,9,1,6,0,4,3,5,2,7],[9,4,5,3,1,2,6,8,7,0],
  [4,2,8,6,5,7,3,9,0,1],[2,7,9,3,8,0,6,4,1,5],[7,0,4,6,9,1,3,2,5,8],
];

export function verhoeffCheck(numStr) {
  let c = 0;
  const digits = numStr.split('').reverse().map(Number);
  for (let i = 0; i < digits.length; i++) {
    c = D[c][P[i % 8][digits[i]]];
  }
  return c === 0;
}

export function looksLikeNationalId(raw) {
  const normalized = String(raw).replace(/[\s-]/g, '');
  if (/^\d{9}$/.test(normalized) && isPlausibleSsn(normalized)) return 'US_SSN';
  if (/^[2-9]\d{11}$/.test(normalized) && verhoeffCheck(normalized)) return 'IN_AADHAAR';
  return null;
}

// SSA never issues area 000, 666, or 900-999, group 00, or serial 0000, so
// ordinary 9-digit numbers in those ranges are not SSNs.
function isPlausibleSsn(digits) {
  const area = Number(digits.slice(0, 3));
  const group = Number(digits.slice(3, 5));
  const serial = Number(digits.slice(5));
  return area >= 1 && area <= 899 && area !== 666 && group >= 1 && serial >= 1;
}

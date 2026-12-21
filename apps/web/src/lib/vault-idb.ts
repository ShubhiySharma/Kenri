// #55: IndexedDB persistence wrapper for encrypted vault envelopes.
// Only ciphertext envelopes are stored here; keys and passphrases never touch IndexedDB.
const DB_NAME = 'kenri-vault';
const DB_VERSION = 1;
const STORE = 'envelopes';

let dbPromise: Promise<IDBDatabase> | null = null;

// One shared connection, reused by every call.
function getDB(): Promise<IDBDatabase> {
  if (dbPromise) return dbPromise;
  const p = new Promise<IDBDatabase>((resolve, reject) => {
    if (typeof indexedDB === 'undefined') {
      reject(new Error('IndexedDB is not available in this browser.'));
      return;
    }
    let settled = false;
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      if (!req.result.objectStoreNames.contains(STORE)) {
        req.result.createObjectStore(STORE);
      }
    };
    req.onsuccess = () => {
      const db = req.result;
      if (settled) {
        // The open finished after we already gave up (blocked); do not leak the handle.
        db.close();
        return;
      }
      settled = true;
      // Another tab wants to upgrade or delete the database: release it.
      db.onversionchange = () => {
        db.close();
        if (dbPromise === p) dbPromise = null;
      };
      db.onclose = () => {
        if (dbPromise === p) dbPromise = null;
      };
      resolve(db);
    };
    req.onerror = () => {
      settled = true;
      reject(req.error ?? new Error('Could not open the vault database.'));
    };
    req.onblocked = () => {
      if (settled) return;
      settled = true;
      reject(new Error('The vault database is blocked by another open tab. Close other Kenri tabs and try again.'));
    };
  });
  dbPromise = p;
  // A failed open must not be cached, so the next call retries.
  p.catch(() => {
    if (dbPromise === p) dbPromise = null;
  });
  return p;
}

// Runs one operation in its own transaction and resolves when the transaction completes.
function run<T>(mode: IDBTransactionMode, op: (store: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const connection = getDB();
  return connection.then(
    (db) =>
      new Promise<T>((resolve, reject) => {
        let tx: IDBTransaction;
        let req: IDBRequest<T>;
        try {
          tx = db.transaction(STORE, mode);
          req = op(tx.objectStore(STORE));
        } catch (err) {
          // The browser may have closed this connection before onclose ran (InvalidStateError).
          // Drop the cached handle so the next call reopens cleanly.
          if (dbPromise === connection) dbPromise = null;
          try {
            db.close();
          } catch {
            // Already closed.
          }
          reject(err);
          return;
        }
        tx.oncomplete = () => resolve(req.result);
        tx.onerror = () => reject(tx.error ?? req.error);
        tx.onabort = () => reject(tx.error ?? new Error('Vault transaction was aborted.'));
      }),
  );
}

export async function saveVaultEnvelope(key: string, envelope: unknown): Promise<void> {
  await run('readwrite', (store) => store.put(envelope, key));
}

export async function loadVaultEnvelope<T = unknown>(key: string): Promise<T | null> {
  const value = await run<unknown>('readonly', (store) => store.get(key));
  return (value as T) ?? null;
}

export async function deleteVaultEnvelope(key: string): Promise<void> {
  await run('readwrite', (store) => store.delete(key));
}

// 1-click wipe: removes every stored envelope.
export async function clearVault(): Promise<void> {
  await run('readwrite', (store) => store.clear());
}

export async function listVaultKeys(): Promise<string[]> {
  const keys = await run<IDBValidKey[]>('readonly', (store) => store.getAllKeys());
  return keys.filter((k): k is string => typeof k === 'string');
}

// Releases the shared connection (used by tests, and safe to call on sign-out).
export async function closeVaultDB(): Promise<void> {
  const p = dbPromise;
  dbPromise = null;
  if (!p) return;
  try {
    (await p).close();
  } catch {
    // The open already failed; nothing to close.
  }
}

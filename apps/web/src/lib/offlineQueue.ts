import { enqueueUniqueAttempt, removeQueuedAttemptsByIds } from '../domain/rewardsAndHome';
import type { AttemptInput } from '../types/api';

const DB_NAME = 'fuwastudy_offline_v1';
const STORE_NAME = 'attempt_queue';
const FALLBACK_LS_KEY = 'fuwastudy_attempt_queue_v1';

let cachedDBPromise: Promise<IDBDatabase | null> | null = null;
let flushInFlight: Promise<number> | null = null;

function openDB(): Promise<IDBDatabase | null> {
  if (typeof indexedDB === 'undefined') {
    return Promise.resolve(null);
  }
  if (!cachedDBPromise) {
    cachedDBPromise = new Promise((resolve) => {
      const req = indexedDB.open(DB_NAME, 1);
      req.onupgradeneeded = () => {
        const db = req.result;
        if (!db.objectStoreNames.contains(STORE_NAME)) {
          db.createObjectStore(STORE_NAME, { keyPath: 'client_event_id' });
        }
      };
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => {
        cachedDBPromise = null;
        resolve(null);
      };
    });
  }
  return cachedDBPromise;
}

export async function enqueueAttempt(attempt: AttemptInput): Promise<void> {
  const db = await openDB();
  if (!db) {
    const current = readLocalFallback();
    const next = enqueueUniqueAttempt(current, attempt);
    if (next.length !== current.length) {
      writeLocalFallback(next);
    }
    return;
  }
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, 'readwrite');
    tx.objectStore(STORE_NAME).put(attempt);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error('failed to enqueue attempt'));
  });
}

export async function listQueuedAttempts(): Promise<AttemptInput[]> {
  const db = await openDB();
  if (!db) {
    return readLocalFallback();
  }
  return new Promise((resolve) => {
    const tx = db.transaction(STORE_NAME, 'readonly');
    const req = tx.objectStore(STORE_NAME).getAll();
    req.onsuccess = () => resolve((req.result as AttemptInput[]) ?? []);
    req.onerror = () => resolve([]);
  });
}

export async function clearQueuedAttempts(clientEventIds: string[]): Promise<void> {
  if (clientEventIds.length === 0) return;
  const db = await openDB();
  if (!db) {
    writeLocalFallback(removeQueuedAttemptsByIds(readLocalFallback(), clientEventIds));
    return;
  }
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, 'readwrite');
    const store = tx.objectStore(STORE_NAME);
    for (const id of clientEventIds) {
      store.delete(id);
    }
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error('failed to clear queued attempts'));
  });
}

export async function flushAttemptQueue(
  sender: (attempts: AttemptInput[]) => Promise<unknown>,
): Promise<number> {
  if (flushInFlight) {
    await flushInFlight.catch(() => 0);
  }
  const run = (async () => {
    const queued = await listQueuedAttempts();
    if (queued.length === 0) return 0;
    await sender(queued);
    await clearQueuedAttempts(queued.map((a) => a.client_event_id));
    return queued.length;
  })();
  flushInFlight = run;
  try {
    return await run;
  } finally {
    if (flushInFlight === run) {
      flushInFlight = null;
    }
  }
}

function readLocalFallback(): AttemptInput[] {
  try {
    const raw = localStorage.getItem(FALLBACK_LS_KEY);
    return raw ? (JSON.parse(raw) as AttemptInput[]) : [];
  } catch {
    return [];
  }
}

function writeLocalFallback(list: AttemptInput[]): void {
  localStorage.setItem(FALLBACK_LS_KEY, JSON.stringify(list));
}

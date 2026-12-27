import {
  ALLOWED_LOCAL_ASSET_TYPES,
  type CustomAssetRecord,
  MAX_LOCAL_ASSET_BYTES,
  MAX_LOCAL_ASSET_EDGE_PX,
  activateLocalMascot,
  computeResizedDimensions,
  moveLocalSticker,
  removeCustomAsset,
  upsertCustomAsset,
  validateLocalAssetMeta,
} from '../domain/customAssetRules';

export type LocalCustomAsset = CustomAssetRecord;
export { ALLOWED_LOCAL_ASSET_TYPES, MAX_LOCAL_ASSET_BYTES, MAX_LOCAL_ASSET_EDGE_PX };

const DB_NAME = 'fuwastudy_device_assets_v1';
const STORE_NAME = 'custom_assets';
const FALLBACK_KEY = 'fuwastudy_device_assets_fallback_v1';

let cachedAssetsDB: Promise<IDBDatabase | null> | null = null;
let storagePersistGranted = false;

function openAssetsDB(): Promise<IDBDatabase | null> {
  if (typeof indexedDB === 'undefined') {
    return Promise.resolve(null);
  }
  if (!cachedAssetsDB) {
    cachedAssetsDB = new Promise((resolve) => {
      const req = indexedDB.open(DB_NAME, 1);
      req.onupgradeneeded = () => {
        const db = req.result;
        if (!db.objectStoreNames.contains(STORE_NAME)) {
          db.createObjectStore(STORE_NAME, { keyPath: 'id' });
        }
      };
      req.onsuccess = () => {
        const db = req.result;
        db.onclose = () => {
          cachedAssetsDB = null;
        };
        db.onversionchange = () => {
          db.close();
          cachedAssetsDB = null;
        };
        resolve(db);
      };
      req.onerror = () => {
        cachedAssetsDB = null;
        resolve(null);
      };
    });
  }
  return cachedAssetsDB;
}

export async function requestPersistentStorage(): Promise<boolean> {
  if (storagePersistGranted) {
    return true;
  }
  if (typeof navigator === 'undefined' || typeof navigator.storage?.persist !== 'function') {
    return false;
  }
  try {
    const granted = await navigator.storage.persist();
    if (granted) {
      storagePersistGranted = true;
    }
    return granted;
  } catch {
    return false;
  }
}

export function validateLocalAssetFile(file: File): string | null {
  return validateLocalAssetMeta({ type: file.type, size: file.size });
}

export async function listLocalCustomAssets(): Promise<LocalCustomAsset[]> {
  const db = await openAssetsDB();
  if (!db) {
    return readFallback();
  }
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, 'readonly');
    const req = tx.objectStore(STORE_NAME).getAll();
    req.onsuccess = () => resolve((req.result as LocalCustomAsset[]) ?? []);
    req.onerror = () => reject(req.error ?? new Error('端末内アセットの読み込みに失敗しました'));
  });
}

export async function saveLocalCustomAsset(asset: LocalCustomAsset): Promise<LocalCustomAsset[]> {
  const current = await listLocalCustomAssets();
  const next = upsertCustomAsset(current, asset);
  await persistAll(next);
  return next;
}

export async function updateLocalStickerPosition(
  assetId: string,
  x: number,
  y: number,
): Promise<LocalCustomAsset[]> {
  const current = await listLocalCustomAssets();
  const next = moveLocalSticker(current, assetId, x, y);
  await persistAll(next);
  return next;
}

export async function setActiveLocalMascot(assetId: string | null): Promise<LocalCustomAsset[]> {
  const current = await listLocalCustomAssets();
  const next = activateLocalMascot(current, assetId);
  await persistAll(next);
  return next;
}

export async function deleteLocalCustomAsset(assetId: string): Promise<LocalCustomAsset[]> {
  const current = await listLocalCustomAssets();
  const next = removeCustomAsset(current, assetId);
  await persistAll(next);
  return next;
}

export function readFileAsDataURL(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result ?? ''));
    reader.onerror = () => reject(new Error('画像の読み込みに失敗しました'));
    reader.readAsDataURL(file);
  });
}

function loadImageElement(src: string): Promise<HTMLImageElement | null> {
  if (typeof Image === 'undefined') {
    return Promise.resolve(null);
  }
  return new Promise((resolve) => {
    let settled = false;
    const finish = (value: HTMLImageElement | null) => {
      if (settled) return;
      settled = true;
      globalThis.clearTimeout(timer);
      resolve(value);
    };
    const timer = globalThis.setTimeout(() => finish(null), 5000);
    const img = new Image();
    img.onload = () => finish(img);
    img.onerror = () => finish(null);
    img.src = src;
  });
}

function resolveOutputMime(fileType: string): 'image/jpeg' | 'image/webp' | 'image/png' {
  if (fileType === 'image/jpeg') return 'image/jpeg';
  if (fileType === 'image/webp') return 'image/webp';
  return 'image/png';
}

function createTempObjectUrl(file: File): string | null {
  if (typeof URL === 'undefined' || typeof URL.createObjectURL !== 'function') {
    return null;
  }
  try {
    return URL.createObjectURL(file);
  } catch {
    return null;
  }
}

function revokeTempObjectUrl(url: string | null): void {
  if (url && typeof URL !== 'undefined' && typeof URL.revokeObjectURL === 'function') {
    URL.revokeObjectURL(url);
  }
}

function encodeResizedImage(
  img: HTMLImageElement,
  fileType: string,
  maxEdge: number,
): string | null {
  const target = computeResizedDimensions(img.naturalWidth, img.naturalHeight, maxEdge);
  if (target.width <= 0 || target.height <= 0) {
    return null;
  }
  const canvas = document.createElement('canvas');
  canvas.width = target.width;
  canvas.height = target.height;
  const ctx = canvas.getContext('2d');
  if (!ctx) {
    return null;
  }
  ctx.drawImage(img, 0, 0, target.width, target.height);
  const outputMime = resolveOutputMime(fileType);
  const encoded =
    outputMime === 'image/png' ? canvas.toDataURL('image/png') : canvas.toDataURL(outputMime, 0.86);
  return encoded.startsWith('data:image/') ? encoded : null;
}

export async function compressLocalAssetFile(
  file: File,
  maxEdge = MAX_LOCAL_ASSET_EDGE_PX,
): Promise<string> {
  const rawDataUrl = await readFileAsDataURL(file);
  if (typeof document === 'undefined') {
    return rawDataUrl;
  }

  const objectUrl = createTempObjectUrl(file);
  try {
    const img = await loadImageElement(objectUrl ?? rawDataUrl);
    if (!img || img.naturalWidth <= 0 || img.naturalHeight <= 0) {
      return rawDataUrl;
    }
    const encoded = encodeResizedImage(img, file.type, maxEdge);
    if (!encoded || encoded.length >= rawDataUrl.length) {
      return rawDataUrl;
    }
    return encoded;
  } catch {
    return rawDataUrl;
  } finally {
    revokeTempObjectUrl(objectUrl);
  }
}

async function persistAll(items: LocalCustomAsset[]): Promise<void> {
  void requestPersistentStorage();
  const db = await openAssetsDB();
  if (!db) {
    writeFallback(items);
    return;
  }
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, 'readwrite');
    const store = tx.objectStore(STORE_NAME);
    store.clear();
    for (const item of items) {
      store.put(item);
    }
    tx.oncomplete = () => resolve();
    tx.onerror = () =>
      reject(tx.error ?? new Error('端末内保存に失敗しました（容量上限の可能性があります）'));
    tx.onabort = () =>
      reject(tx.error ?? new Error('端末内保存が中断されました（容量上限の可能性があります）'));
  });
}

function readFallback(): LocalCustomAsset[] {
  try {
    const raw = localStorage.getItem(FALLBACK_KEY);
    return raw ? (JSON.parse(raw) as LocalCustomAsset[]) : [];
  } catch {
    return [];
  }
}

function writeFallback(items: LocalCustomAsset[]): void {
  localStorage.setItem(FALLBACK_KEY, JSON.stringify(items));
}

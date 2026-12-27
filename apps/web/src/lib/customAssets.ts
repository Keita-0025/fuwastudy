export interface LocalCustomAsset {
  id: string;
  kind: 'mascot' | 'sticker';
  name: string;
  dataUrl: string;
  active: boolean;
  x?: number;
  y?: number;
  createdAt: string;
}

export const MAX_LOCAL_ASSET_BYTES = 5 * 1024 * 1024;
export const ALLOWED_LOCAL_ASSET_TYPES = ['image/png', 'image/jpeg', 'image/webp'];

const DB_NAME = 'fuwastudy_device_assets_v1';
const STORE_NAME = 'custom_assets';
const FALLBACK_KEY = 'fuwastudy_device_assets_fallback_v1';

let cachedAssetsDB: Promise<IDBDatabase | null> | null = null;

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
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => {
        cachedAssetsDB = null;
        resolve(null);
      };
    });
  }
  return cachedAssetsDB;
}

export function validateLocalAssetFile(file: File): string | null {
  if (!ALLOWED_LOCAL_ASSET_TYPES.includes(file.type)) {
    return 'PNG・JPEG・WebP形式の画像のみ登録できます。';
  }
  if (file.size > MAX_LOCAL_ASSET_BYTES) {
    return '画像サイズは5MB以下にしてください。';
  }
  return null;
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
  const next = current.map((item) =>
    asset.kind === 'mascot' && asset.active && item.kind === 'mascot'
      ? { ...item, active: false }
      : item,
  );
  const idx = next.findIndex((i) => i.id === asset.id);
  if (idx >= 0) next[idx] = asset;
  else next.unshift(asset);

  await persistAll(next);
  return next;
}

export async function updateLocalStickerPosition(
  assetId: string,
  x: number,
  y: number,
): Promise<LocalCustomAsset[]> {
  const current = await listLocalCustomAssets();
  const next = current.map((item) => (item.id === assetId ? { ...item, x, y } : item));
  await persistAll(next);
  return next;
}

export async function setActiveLocalMascot(assetId: string | null): Promise<LocalCustomAsset[]> {
  const current = await listLocalCustomAssets();
  const next = current.map((item) =>
    item.kind === 'mascot' ? { ...item, active: item.id === assetId } : item,
  );
  await persistAll(next);
  return next;
}

export async function deleteLocalCustomAsset(assetId: string): Promise<LocalCustomAsset[]> {
  const current = await listLocalCustomAssets();
  const next = current.filter((item) => item.id !== assetId);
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

async function persistAll(items: LocalCustomAsset[]): Promise<void> {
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
    tx.onerror = () => reject(tx.error ?? new Error('端末内保存に失敗しました（容量上限の可能性があります）'));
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

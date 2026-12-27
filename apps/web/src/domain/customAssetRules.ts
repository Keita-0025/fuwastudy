export interface CustomAssetRecord {
  id: string;
  kind: 'mascot' | 'sticker';
  name: string;
  dataUrl: string;
  active: boolean;
  x?: number;
  y?: number;
  createdAt: string;
}

export interface AssetFileMeta {
  type: string;
  size: number;
}

export const MAX_LOCAL_ASSET_BYTES = 5 * 1024 * 1024;
export const MAX_LOCAL_ASSET_EDGE_PX = 512;
export const ALLOWED_LOCAL_ASSET_TYPES = ['image/png', 'image/jpeg', 'image/webp'] as const;

export function computeResizedDimensions(
  width: number,
  height: number,
  maxEdge = MAX_LOCAL_ASSET_EDGE_PX,
): { width: number; height: number } {
  if (width <= 0 || height <= 0 || maxEdge <= 0) {
    return { width: 0, height: 0 };
  }
  const longest = Math.max(width, height);
  if (longest <= maxEdge) {
    return { width: Math.round(width), height: Math.round(height) };
  }
  const scale = maxEdge / longest;
  return {
    width: Math.max(1, Math.round(width * scale)),
    height: Math.max(1, Math.round(height * scale)),
  };
}

export function validateLocalAssetMeta(file: AssetFileMeta): string | null {
  if (!(ALLOWED_LOCAL_ASSET_TYPES as readonly string[]).includes(file.type)) {
    return 'PNG・JPEG・WebP形式の画像のみ登録できます。';
  }
  if (file.size > MAX_LOCAL_ASSET_BYTES) {
    return '画像サイズは5MB以下にしてください。';
  }
  return null;
}

export function upsertCustomAsset(
  current: readonly CustomAssetRecord[],
  asset: CustomAssetRecord,
): CustomAssetRecord[] {
  const deactivateOtherMascots = asset.kind === 'mascot' && asset.active;
  const next = current.map((item) =>
    deactivateOtherMascots && item.kind === 'mascot' ? { ...item, active: false } : item,
  );
  const idx = next.findIndex((item) => item.id === asset.id);
  if (idx >= 0) {
    next[idx] = asset;
    return next;
  }
  return [asset, ...next];
}

export function activateLocalMascot(
  current: readonly CustomAssetRecord[],
  assetId: string | null,
): CustomAssetRecord[] {
  return current.map((item) =>
    item.kind === 'mascot' ? { ...item, active: item.id === assetId } : item,
  );
}

export function moveLocalSticker(
  current: readonly CustomAssetRecord[],
  assetId: string,
  x: number,
  y: number,
): CustomAssetRecord[] {
  return current.map((item) => (item.id === assetId ? { ...item, x, y } : item));
}

export function removeCustomAsset(
  current: readonly CustomAssetRecord[],
  assetId: string,
): CustomAssetRecord[] {
  return current.filter((item) => item.id !== assetId);
}

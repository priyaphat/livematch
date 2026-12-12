const DRAFT_PREFIX = 'livematch.registrationDraft.v1.';
const IMAGE_DB = 'livematch.registrationDraftImages.v1';
const IMAGE_TTL = 24 * 60 * 60 * 1000;

export interface DraftImages {
  teamLogoUrl: string;
  photoUrl: string;
  partnerPhotoUrl: string;
}

type ImageAccess = { id: string; key: number[] };
type ImageRecord = { id: string; iv: Uint8Array<ArrayBuffer>; data: ArrayBuffer; expiresAt: number };

export function readRegistrationDraft(scope: string) {
  const saved = sessionStorage.getItem(DRAFT_PREFIX + scope);
  if (!saved) return null;
  const parsed = JSON.parse(saved) as { divisionId?: string; fields?: Record<string, unknown> };
  return {
    divisionId: typeof parsed?.divisionId === 'string' ? parsed.divisionId : '',
    fields: parsed?.fields && typeof parsed.fields === 'object' ? parsed.fields : {},
  };
}

export function writeRegistrationDraft(scope: string, divisionId: string, fields: Record<string, unknown>) {
  sessionStorage.setItem(DRAFT_PREFIX + scope, JSON.stringify({ divisionId, fields }));
}

export function clearRegistrationDraftFields(scope: string) {
  sessionStorage.removeItem(DRAFT_PREFIX + scope);
}

function imageAccess(scope: string, create: boolean): ImageAccess | null {
  const storageKey = DRAFT_PREFIX + 'images.' + scope;
  const stored = sessionStorage.getItem(storageKey);
  if (stored) return JSON.parse(stored);
  if (!create) return null;
  const access = { id: crypto.randomUUID(), key: Array.from(crypto.getRandomValues(new Uint8Array(32))) };
  sessionStorage.setItem(storageKey, JSON.stringify(access));
  return access;
}

function openImages(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(IMAGE_DB, 1);
    request.onupgradeneeded = () => request.result.createObjectStore('images', { keyPath: 'id' });
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
    request.onblocked = () => reject(new Error('เปิดพื้นที่เก็บร่างรูปภาพไม่ได้'));
  });
}

async function withImageStore<T>(mode: IDBTransactionMode, action: (store: IDBObjectStore) => IDBRequest<T>) {
  const db = await openImages();
  try {
    return await new Promise<T>((resolve, reject) => {
      const tx = db.transaction('images', mode);
      const request = action(tx.objectStore('images'));
      tx.oncomplete = () => resolve(request.result);
      tx.onabort = () => reject(tx.error ?? new Error('บันทึกร่างรูปภาพไม่สำเร็จ'));
    });
  } finally {
    db.close();
  }
}

async function pruneExpiredImages() {
  const db = await openImages();
  try {
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction('images', 'readwrite');
      const cursor = tx.objectStore('images').openCursor();
      cursor.onsuccess = () => {
        const item = cursor.result;
        if (!item) return;
        if (Number(item.value.expiresAt) <= Date.now()) item.delete();
        item.continue();
      };
      tx.oncomplete = () => resolve();
      tx.onabort = () => reject(tx.error);
    });
  } finally {
    db.close();
  }
}

export async function readRegistrationDraftImages(scope: string): Promise<DraftImages | null> {
  const access = imageAccess(scope, false);
  if (!access) return null;
  const record: ImageRecord | undefined = await withImageStore('readonly', (store) => store.get(access.id));
  if (!record) return null;
  if (record.expiresAt <= Date.now()) {
    void pruneExpiredImages().catch(() => {});
    throw new Error('ร่างรูปหมดอายุ กรุณาเลือกรูปใหม่');
  }
  const key = await crypto.subtle.importKey('raw', Uint8Array.from(access.key), 'AES-GCM', false, ['decrypt']);
  const decoded = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: record.iv }, key, record.data);
  return JSON.parse(new TextDecoder().decode(decoded)) as DraftImages;
}

export async function writeRegistrationDraftImages(scope: string, images: DraftImages) {
  const hasImages = Object.values(images).some(Boolean);
  const access = imageAccess(scope, hasImages);
  if (!access) return;
  if (!hasImages) {
    await withImageStore('readwrite', (store) => store.delete(access.id));
    return;
  }
  const key = await crypto.subtle.importKey('raw', Uint8Array.from(access.key), 'AES-GCM', false, ['encrypt']);
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const data = await crypto.subtle.encrypt(
    { name: 'AES-GCM', iv }, key, new TextEncoder().encode(JSON.stringify(images)),
  );
  await withImageStore('readwrite', (store) => store.put({ id: access.id, iv, data, expiresAt: Date.now() + IMAGE_TTL }));
  void pruneExpiredImages().catch(() => {});
}

export async function clearRegistrationDraft(scope: string) {
  clearRegistrationDraftFields(scope);
  const access = imageAccess(scope, false);
  sessionStorage.removeItem(DRAFT_PREFIX + 'images.' + scope);
  if (access) await withImageStore('readwrite', (store) => store.delete(access.id));
}

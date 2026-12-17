export const MAX_TOURNAMENT_IMAGE_BYTES = 5 * 1024 * 1024;
export const MAX_REGISTRATION_IMAGE_TOTAL_BYTES = 10 * 1024 * 1024;
export const TOURNAMENT_IMAGE_UPLOAD_HELP = 'JPEG, PNG หรือ WebP · ไฟล์ต้นฉบับไม่เกิน 5 MB · ระบบลดขนาดไฟล์โดยคงความละเอียดเดิม';

export function registrationImageBytes(dataUrl: string) {
  if (!dataUrl) return 0;
  const encoded = dataUrl.slice(dataUrl.indexOf(',') + 1);
  const padding = encoded.endsWith('==') ? 2 : encoded.endsWith('=') ? 1 : 0;
  return Math.floor(encoded.length * 3 / 4) - padding;
}

const ALLOWED_IMAGE_TYPES = new Set(['image/jpeg', 'image/png', 'image/webp']);

export interface OptimizedTournamentImage {
  file: File;
  originalSizeBytes: number;
  sizeBytes: number;
  width: number;
  height: number;
  compressed: boolean;
}

function webpFileName(name: string) {
  const base = name.replace(/\.[^.]+$/, '') || 'image';
  return `${base}.webp`;
}

async function decodeImage(file: File) {
  if ('createImageBitmap' in window) {
    try {
      const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' });
      return {
        width: bitmap.width,
        height: bitmap.height,
        draw: (context: CanvasRenderingContext2D) => context.drawImage(bitmap, 0, 0),
        close: () => bitmap.close(),
      };
    } catch {
      // Safari/WebView บางรุ่นมี createImageBitmap แต่ไม่รองรับ option; ใช้ Image fallback
    }
  }
  const url = URL.createObjectURL(file);
  const image = new Image();
  try {
    await new Promise<void>((resolve, reject) => {
      image.onload = () => resolve();
      image.onerror = () => reject(new Error('ไม่สามารถอ่านไฟล์รูปภาพได้'));
      image.src = url;
    });
    return {
      width: image.naturalWidth,
      height: image.naturalHeight,
      draw: (context: CanvasRenderingContext2D) => context.drawImage(image, 0, 0),
      close: () => URL.revokeObjectURL(url),
    };
  } catch (error) {
    URL.revokeObjectURL(url);
    throw error;
  }
}

export async function optimizeTournamentImage(file: File): Promise<OptimizedTournamentImage> {
  if (!ALLOWED_IMAGE_TYPES.has(file.type)) {
    throw new Error('รองรับรูปภาพ JPEG, PNG และ WebP เท่านั้น');
  }
  if (file.size > MAX_TOURNAMENT_IMAGE_BYTES) {
    throw new Error('ไฟล์รูปภาพต้นฉบับต้องมีขนาดไม่เกิน 5 MB');
  }
  const decoded = await decodeImage(file);
  try {
    const canvas = document.createElement('canvas');
    canvas.width = decoded.width;
    canvas.height = decoded.height;
    const context = canvas.getContext('2d');
    if (!context) throw new Error('อุปกรณ์นี้ไม่รองรับการบีบอัดรูปภาพ');
    decoded.draw(context);
    const webp = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/webp', 0.86));
    const useWebp = Boolean(webp && webp.type === 'image/webp' && webp.size > 0 && webp.size < file.size);
    const output = useWebp
      ? new File([webp!], webpFileName(file.name), { type: 'image/webp', lastModified: Date.now() })
      : file;
    return {
      file: output,
      originalSizeBytes: file.size,
      sizeBytes: output.size,
      width: decoded.width,
      height: decoded.height,
      compressed: useWebp,
    };
  } finally {
    decoded.close();
  }
}

export function formatUploadBytes(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export function blobToDataUrl(blob: Blob) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result || ''));
    reader.onerror = () => reject(new Error('อ่านไฟล์รูปภาพไม่สำเร็จ'));
    reader.readAsDataURL(blob);
  });
}

export async function optimizeTournamentImageDataUrl(file: File) {
  const optimized = await optimizeTournamentImage(file);
  return { ...optimized, dataUrl: await blobToDataUrl(optimized.file) };
}

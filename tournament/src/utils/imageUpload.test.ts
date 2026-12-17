import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  MAX_TOURNAMENT_IMAGE_BYTES,
  formatUploadBytes,
  optimizeTournamentImage,
  registrationImageBytes,
} from './imageUpload';

afterEach(() => vi.unstubAllGlobals());

describe('tournament image upload', () => {
  it('counts decoded image bytes without the data URL header or Base64 padding', () => {
    expect(registrationImageBytes('')).toBe(0);
    expect(registrationImageBytes('data:image/png;base64,AA==')).toBe(1);
    expect(registrationImageBytes('data:image/png;base64,AAA=')).toBe(2);
    expect(registrationImageBytes('data:image/png;base64,AAAA')).toBe(3);
  });

  it('rejects a source image larger than 5 MiB before decoding', async () => {
    const file = new File([new Uint8Array(MAX_TOURNAMENT_IMAGE_BYTES + 1)], 'large.jpg', { type: 'image/jpeg' });
    await expect(optimizeTournamentImage(file)).rejects.toThrow('ไม่เกิน 5 MB');
  });

  it('keeps pixel dimensions and selects a smaller WebP result', async () => {
    const close = vi.fn();
    const drawImage = vi.fn();
    const bitmap = { width: 1920, height: 1080, close };
    const createBitmap = vi.fn().mockResolvedValue(bitmap);
    vi.stubGlobal('window', { createImageBitmap: createBitmap });
    vi.stubGlobal('createImageBitmap', createBitmap);
    vi.stubGlobal('document', {
      createElement: () => ({
        width: 0,
        height: 0,
        getContext: () => ({ drawImage }),
        toBlob: (callback: (blob: Blob) => void) => callback(new Blob([new Uint8Array(20)], { type: 'image/webp' })),
      }),
    });
    const file = new File([new Uint8Array(200)], 'photo.jpg', { type: 'image/jpeg' });
    const result = await optimizeTournamentImage(file);
    expect(result.width).toBe(1920);
    expect(result.height).toBe(1080);
    expect(result.file.type).toBe('image/webp');
    expect(result.sizeBytes).toBeLessThan(result.originalSizeBytes);
    expect(drawImage).toHaveBeenCalledOnce();
    expect(close).toHaveBeenCalledOnce();
  });

  it('formats upload sizes for user feedback', () => {
    expect(formatUploadBytes(1024)).toBe('1.0 KB');
    expect(formatUploadBytes(5 * 1024 * 1024)).toBe('5.00 MB');
  });
});

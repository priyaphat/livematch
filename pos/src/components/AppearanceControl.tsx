import { useEffect, useId, useState } from 'react';
import { Palette, X } from 'lucide-react';
import {
  APPEARANCE_EVENT, POS_PALETTES, PosAppearance, PosCompatibility,
  readPosAppearance, savePosAppearance, supportsModernColors, usesLegacyAppearance,
} from '../utils/appearance';

export function AppearanceSettings() {
  const [appearance, setAppearance] = useState(readPosAppearance);
  const compatibilityId = useId();
  useEffect(() => {
    const sync = (event: Event) => setAppearance((event as CustomEvent<PosAppearance>).detail);
    window.addEventListener(APPEARANCE_EVENT, sync);
    return () => window.removeEventListener(APPEARANCE_EVENT, sync);
  }, []);

  function update(patch: Partial<PosAppearance>) {
    const next = { ...appearance, ...patch };
    setAppearance(next);
    savePosAppearance(next);
  }

  const chrome = navigator.userAgent.match(/Chrome\/([\d.]+)/)?.[1];
  return (
    <section className="space-y-3 text-slate-900 dark:text-slate-100" aria-label="การแสดงผล POS">
      <div>
        <h3 className="font-bold text-sm">สีของ POS</h3>
        <p className="text-xs text-slate-500 dark:text-slate-400">ตั้งค่าสำหรับเครื่องนี้ บันทึกอัตโนมัติ</p>
      </div>
      <div className="grid grid-cols-3 gap-2">
        {POS_PALETTES.map(palette => (
          <button key={palette.id} type="button" data-palette={palette.id}
            aria-pressed={appearance.palette === palette.id}
            onClick={() => update({ palette: palette.id })}
            className="pos-palette-option flex flex-col items-center gap-1 rounded-lg border border-slate-300 dark:border-slate-600 p-2 text-xs font-bold">
            <span className="h-6 w-8 rounded-md" style={{ backgroundColor: palette.color }} />
            {palette.label}
          </button>
        ))}
      </div>
      <label className="block text-xs font-bold" htmlFor={compatibilityId}>โหมดการแสดงผล</label>
      <select id={compatibilityId} data-testid="pos-compatibility-mode" value={appearance.compatibility}
        onChange={event => update({ compatibility: event.target.value as PosCompatibility })}
        className="w-full rounded-lg border border-slate-300 dark:border-slate-600 bg-white dark:bg-slate-800 p-2 text-sm">
        <option value="auto">อัตโนมัติ (แนะนำ)</option>
        <option value="legacy">รองรับเครื่องรุ่นเก่า</option>
        <option value="standard">มาตรฐาน</option>
      </select>
      <p className="text-xs text-slate-500 dark:text-slate-400" role="status">
        {usesLegacyAppearance(appearance) ? 'กำลังใช้โหมดรองรับเครื่องรุ่นเก่า' : 'กำลังใช้โหมดมาตรฐาน'}
        {chrome ? ' · Chrome ' + chrome : ''}<br />
        {supportsModernColors() ? 'รองรับสี CSS รุ่นใหม่' : 'ใช้สี sRGB สำหรับเบราว์เซอร์รุ่นเก่า'}
      </p>
    </section>
  );
}

export function AppearanceControl() {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (!open) return;
    const close = (event: KeyboardEvent) => { if (event.key === 'Escape') setOpen(false); };
    window.addEventListener('keydown', close);
    return () => window.removeEventListener('keydown', close);
  }, [open]);

  return (
    <div>
      <button type="button" id="nav-appearance-btn" title="ตั้งค่าสีและโหมดการแสดงผล"
        aria-label="ตั้งค่าสีและโหมดการแสดงผล" aria-expanded={open} onClick={() => setOpen(!open)}
        className="p-2 rounded-xl border border-slate-200 bg-slate-100 dark:border-slate-700 dark:bg-slate-800 pos-accent-text">
        <Palette className="w-4 h-4" />
      </button>
      {open && (
        <>
          <button type="button" aria-label="ปิดการตั้งค่าการแสดงผล" className="fixed inset-0 z-40 cursor-default" onClick={() => setOpen(false)} />
          <div role="dialog" aria-label="ตั้งค่าการแสดงผล" className="absolute right-2 top-full z-50 w-80 max-w-[calc(100vw-1rem)] rounded-xl border border-slate-200 bg-white p-4 shadow-xl dark:border-slate-700 dark:bg-slate-900">
            <button type="button" aria-label="ปิด" onClick={() => setOpen(false)} className="absolute top-3 right-3 p-1 text-slate-500 dark:text-slate-300"><X className="w-5 h-5" /></button>
            <AppearanceSettings />
          </div>
        </>
      )}
    </div>
  );
}


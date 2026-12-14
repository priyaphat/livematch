import React, { useEffect, useRef, useState } from 'react';
import { X } from 'lucide-react';
import { ApiError, apiFetch, apiFetchBlob } from '../../services/api';
import {
  formatUploadBytes,
  MAX_REGISTRATION_IMAGE_TOTAL_BYTES,
  optimizeTournamentImage,
  TOURNAMENT_IMAGE_UPLOAD_HELP,
  type OptimizedTournamentImage,
} from '../../utils/imageUpload';
import { TeamNameInput } from '../common/TeamNameInput';

export interface EditCredentials {
  code: string;
  verification: string;
}

const editPath = '/api/public-tournament/player-status/edit';
const memberFields = [
  ['firstName', 'ชื่อ'], ['lastName', 'นามสกุล'], ['nickname', 'ชื่อเล่น'], ['phone', 'เบอร์โทร'], ['email', 'อีเมล'],
] as const;
type Member = Record<typeof memberFields[number][0], string>;
const imageSlots = [['teamLogo', 'โลโก้ทีม'], ['playerPhoto', 'รูปนักกีฬาคนที่ 1'], ['partnerPhoto', 'รูปนักกีฬาคนที่ 2']] as const;
type ImageSlot = typeof imageSlots[number][0];
type Images = Partial<Record<ImageSlot, OptimizedTournamentImage>>;
interface EditDetails {
  id: string;
  version: number;
  teamName: string;
  skillVideoUrl: string;
  members: Member[];
  canEditNames: boolean;
  hasImage: Partial<Record<ImageSlot, boolean>>;
  externalImages: Partial<Record<ImageSlot, string>>;
}
const inputClass = 'min-h-11 w-full rounded-lg border border-[#E2DFD5] bg-white px-3 text-sm disabled:opacity-70 dark:border-[#25354C] dark:bg-[#0B121C]';

export function useVerifiedPlayerImage(credentials: EditCredentials | null, slot: ImageSlot, hasImage?: boolean, image?: OptimizedTournamentImage) {
  const [preview, setPreview] = useState('');
  useEffect(() => {
    const controller = new AbortController();
    let localUrl = '';
    const showBlob = (blob: Blob) => {
      if (controller.signal.aborted) return;
      localUrl = URL.createObjectURL(blob);
      setPreview(localUrl);
    };
    setPreview('');
    if (image) {
      showBlob(image.file);
    } else if (hasImage && credentials) {
      void apiFetchBlob(`${editPath}/image`, {
        method: 'POST', body: JSON.stringify({ ...credentials, slot }),
        signal: controller.signal, headers: { Accept: 'image/*' },
      }).then(showBlob).catch(() => {});
    }
    return () => {
      controller.abort();
      if (localUrl) URL.revokeObjectURL(localUrl);
    };
  }, [credentials, slot, hasImage, image]);
  return preview;
}

function EditImage({ credentials, slot, label, hasImage, external, image, disabled, onSelect }: {
  credentials: EditCredentials;
  slot: ImageSlot;
  label: string;
  hasImage?: boolean;
  external?: string;
  image?: OptimizedTournamentImage;
  disabled: boolean;
  onSelect: (slot: ImageSlot, file: File) => void;
}) {
  const preview = useVerifiedPlayerImage(credentials, slot, hasImage, image);
  const src = preview || (!image ? external : '');
  return (
    <label className="flex flex-col gap-2 rounded-xl border border-[#E2DFD5] p-3 text-sm dark:border-[#25354C]">
      <span className="font-semibold">{label}</span>
      {src ? <img src={src} alt={label} className="h-20 w-20 rounded-lg object-cover" /> :
        <span className="text-xs text-[#667085] dark:text-[#9AA8BC]">ยังไม่มีรูปตัวอย่าง</span>}
      <input type="file" aria-label={`เลือกรูปใหม่สำหรับ${label}`} accept="image/jpeg,image/png,image/webp" disabled={disabled} className="w-full text-xs"
        onChange={(event) => {
          const file = event.currentTarget.files?.[0];
          event.currentTarget.value = '';
          if (file) onSelect(slot, file);
        }}
      />
      {image && <span className="text-xs">{formatUploadBytes(image.originalSizeBytes)} → {formatUploadBytes(image.sizeBytes)}</span>}
    </label>
  );
}

export function PublicPlayerEditForm({ credentials, onClose, onSaved }: {
  credentials: EditCredentials;
  onClose: () => void;
  onSaved: () => Promise<void>;
}) {
  const [details, setDetails] = useState<EditDetails | null>(null);
  const [teamName, setTeamName] = useState('');
  const [skillVideoUrl, setSkillVideoUrl] = useState('');
  const [members, setMembers] = useState<Member[]>([]);
  const [images, setImages] = useState<Images>({});
  const [reload, setReload] = useState(0);
  const [error, setError] = useState('');
  const [stale, setStale] = useState(false);
  const [processing, setProcessing] = useState(false);
  const [saving, setSaving] = useState(false);
  const inFlight = useRef(false);
  const dialog = useRef<HTMLDialogElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    const modal = dialog.current;
    if (!modal) return;
    const previousFocus = document.activeElement;
    const previousOverflow = document.body.style.overflow;
    modal.showModal();
    document.body.style.overflow = 'hidden';
    heading.current?.focus({ preventScroll: true });
    return () => {
      modal.close();
      document.body.style.overflow = previousOverflow;
      if (previousFocus instanceof HTMLElement && previousFocus.isConnected) previousFocus.focus({ preventScroll: true });
    };
  }, []);

  useEffect(() => {
    let cancelled = false;
    setDetails(null);
    setError('');
    setStale(false);
    setImages({});
    void apiFetch<EditDetails>(editPath, {
      method: 'POST', body: JSON.stringify(credentials),
    }).then((result) => {
      if (cancelled) return;
      setDetails(result);
      setTeamName(result.teamName);
      setSkillVideoUrl(result.skillVideoUrl || '');
      setMembers(result.members);
    }).catch((failure) => {
      if (!cancelled) setError(failure instanceof Error ? failure.message : 'โหลดข้อมูลใบสมัครไม่สำเร็จ');
    });
    return () => { cancelled = true; };
  }, [credentials, reload]);

  async function selectImage(slot: ImageSlot, file: File) {
    if (inFlight.current) return;
    inFlight.current = true;
    setProcessing(true);
    setError('');
    try {
      const optimized = await optimizeTournamentImage(file);
      const total = optimized.sizeBytes + Object.entries(images).reduce((sum, [key, item]) => key === slot ? sum : sum + item.sizeBytes, 0);
      if (total > MAX_REGISTRATION_IMAGE_TOTAL_BYTES) throw new Error('รูปทั้งหมดหลังบีบอัดต้องไม่เกิน 10 MB');
      setImages((current) => ({ ...current, [slot]: optimized }));
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : 'เตรียมรูปภาพไม่สำเร็จ');
    } finally {
      inFlight.current = false;
      setProcessing(false);
    }
  }

  async function save(event: React.FormEvent) {
    event.preventDefault();
    if (!details || inFlight.current || stale) return;
    inFlight.current = true;
    setSaving(true);
    setError('');
    try {
      const changes = {
        ...(details.canEditNames && teamName !== details.teamName ? { teamName } : {}),
        ...(details.canEditNames && skillVideoUrl.trim() !== (details.skillVideoUrl || '') ? { skillVideoUrl: skillVideoUrl.trim() } : {}),
        members: members.map((member, index) => Object.fromEntries(memberFields
          .filter(([key]) => member[key] !== details.members[index][key] && (details.canEditNames || key === 'phone' || key === 'email'))
          .map(([key]) => [key, member[key]]))),
      };
      const body = new FormData();
      body.set('request', JSON.stringify({ ...credentials, id: details.id, version: details.version, changes }));
      for (const [slot, image] of Object.entries(images)) body.set(slot, image.file);
      await apiFetch(editPath, { method: 'PATCH', body });
      await onSaved();
    } catch (failure) {
      setError(failure instanceof ApiError && failure.status === 413
        ? 'รูปต้องไม่เกิน 5 MB ต่อรูป และรวมหลังบีบอัดไม่เกิน 10 MB'
        : failure instanceof Error ? failure.message : 'บันทึกข้อมูลใบสมัครไม่สำเร็จ');
      setStale(failure instanceof ApiError && failure.status === 409);
    } finally {
      inFlight.current = false;
      setSaving(false);
    }
  }

  const busy = saving || processing;
  return (
    <dialog
      ref={dialog}
      id="public-player-edit-dialog"
      aria-labelledby="public-player-edit-heading"
      onCancel={(event) => {
        event.preventDefault();
        if (!inFlight.current) onClose();
      }}
      className="m-auto w-[calc(100%-2rem)] max-w-3xl overflow-hidden rounded-2xl border border-[#E2DFD5] bg-white p-0 text-[#141D2B] shadow-2xl backdrop:bg-black/60 dark:border-[#25354C] dark:bg-[#131E2E] dark:text-[#F3F5F8]"
    >
      <form onSubmit={save} noValidate className="flex max-h-[calc(100dvh-2rem)] flex-col" aria-label="แก้ไขข้อมูลการสมัคร">
        <header className="flex shrink-0 items-center justify-between gap-3 border-b border-[#E2DFD5] px-4 py-2 dark:border-[#25354C] sm:px-5">
          <h2 ref={heading} tabIndex={-1} id="public-player-edit-heading" className="font-bold">แก้ไขข้อมูลการสมัคร</h2>
          <button type="button" aria-label="ปิดหน้าต่างแก้ไข" disabled={busy} onClick={onClose}
            className="grid h-11 w-11 shrink-0 place-items-center rounded-lg hover:bg-[#EFECE4] disabled:opacity-50 dark:hover:bg-[#1B293D]">
            <X className="h-5 w-5" aria-hidden="true" />
          </button>
        </header>
        {error && <p role="alert" className="shrink-0 px-4 pt-3 text-sm text-red-700 dark:text-red-300 sm:px-5">{error}</p>}
        <div className="min-h-0 space-y-4 overflow-y-auto overscroll-contain px-4 py-4 sm:px-5">
          {!details && !error && <p role="status" className="text-sm">กำลังโหลดข้อมูล...</p>}
          {details && <>
            <label className="block space-y-1 text-sm font-semibold">
              <span>ชื่อทีม</span>
              {details.canEditNames
                ? <TeamNameInput value={teamName} onValueChange={setTeamName} className={inputClass} required disabled={busy || stale} />
                : <input value={teamName} className={inputClass} disabled />}
            </label>
            {!details.canEditNames && <p className="text-xs text-[#667085] dark:text-[#9AA8BC]">ผ่านการประเมินมือแล้ว แก้ได้เฉพาะข้อมูลติดต่อและรูปภาพ</p>}
            {details.canEditNames && <label className="block space-y-1 text-sm font-semibold">
              <span>ลิงก์คลิปประเมินมือ (ถ้ามี)</span>
              <input className={inputClass} type="url" placeholder="https://..." maxLength={2048}
                aria-describedby={!skillVideoUrl.trim() ? 'edit-skill-video-missing' : undefined}
                value={skillVideoUrl} onChange={(event) => setSkillVideoUrl(event.currentTarget.value)} disabled={busy || stale} />
              {!skillVideoUrl.trim() && <p id="edit-skill-video-missing" className="text-xs font-semibold text-red-700 dark:text-red-300">ขาดลิงก์คลิปประเมินมือ</p>}
            </label>}
            <div className="grid gap-3 sm:grid-cols-2">
              {members.map((member, index) => (
                <fieldset key={index} className="grid gap-2 rounded-xl border border-[#E2DFD5] p-3 dark:border-[#25354C]">
                  <legend className="px-1 text-sm font-semibold">นักกีฬาคนที่ {index + 1}</legend>
                  {memberFields.map(([key, label]) => {
                    const editable = details.canEditNames || key === 'phone' || key === 'email';
                    return <label key={key} className="space-y-1 text-sm">
                      <span>{label}</span>
                      <input className={inputClass} value={member[key]} type={key === 'email' ? 'email' : key === 'phone' ? 'tel' : 'text'}
                        disabled={!editable || busy || stale}
                        onChange={(event) => {
                          const value = event.currentTarget.value;
                          setMembers((current) => current.map((item, i) => i === index ? { ...item, [key]: value } : item));
                        }} />
                    </label>;
                  })}
                </fieldset>
              ))}
            </div>
            <p className="text-xs text-[#667085] dark:text-[#9AA8BC]">{TOURNAMENT_IMAGE_UPLOAD_HELP} · รวมรูปใหม่หลังบีบอัดไม่เกิน 10 MB</p>
            <div className="grid gap-3 sm:grid-cols-3">
              {imageSlots.slice(0, members.length + 1).map(([slot, label]) => (
                <EditImage key={slot} credentials={credentials} slot={slot} label={label}
                  hasImage={details.hasImage[slot]} external={details.externalImages[slot]} image={images[slot]}
                  disabled={busy || stale} onSelect={(field, file) => void selectImage(field, file)} />
              ))}
            </div>
            {processing && <p role="status" className="text-sm">กำลังบีบอัดรูปภาพ...</p>}
          </>}
        </div>
        <div className="flex shrink-0 flex-wrap justify-end gap-2 border-t border-[#E2DFD5] px-4 py-3 dark:border-[#25354C] sm:px-5">
          <button type="button" disabled={busy} onClick={onClose} className="min-h-11 rounded-lg border px-4 text-sm">ปิดแบบแก้ไข</button>
          {(stale || (!details && error)) && <button type="button" onClick={() => setReload((value) => value + 1)} className="min-h-11 px-3 text-sm underline">โหลดข้อมูลใหม่</button>}
          {details && <button disabled={busy || stale} type="submit" className="min-h-11 rounded-lg bg-[#156143] px-4 text-sm font-bold text-white disabled:opacity-50">
            {saving ? 'กำลังบันทึก...' : 'บันทึกการแก้ไข'}
          </button>}
        </div>
      </form>
    </dialog>
  );
}

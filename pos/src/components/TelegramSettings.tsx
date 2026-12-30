import React, { useEffect, useState } from 'react';
import { Bell, Save, Send } from 'lucide-react';
import { posRequest } from '../api/posCatalog';

type Link = {
  source: '' | 'booking' | 'pos';
  revision: number;
  posOn: boolean;
  primary: boolean;
  secondary: boolean;
  secondaryAvailable: boolean;
  primaryName: string;
  secondaryName: string;
  posConfigured: boolean;
  bookingConfigured: boolean;
  bookingChat: string;
  posChat: string;
};

const endpoint = '/api/admin/pos/telegram';
const inputClass = 'block mt-1.5 w-full rounded-lg border border-slate-200 dark:border-slate-700 bg-transparent px-3 py-2.5 font-normal';
const checkClass = 'size-4 shrink-0 accent-[var(--pos-accent)]';

export function TelegramSettings() {
  const [draft, setDraft] = useState<Link>();
  const [token, setToken] = useState('');
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const [dirty, setDirty] = useState(false);
  const [retry, setRetry] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    posRequest<Link>(endpoint, {signal: controller.signal})
      .then(link => { if (!controller.signal.aborted) setDraft(link); })
      .catch(e => { if (!controller.signal.aborted) setError(e.message); });
    return () => controller.abort();
  }, [retry]);

  if (!draft) return error
    ? <div role="alert">{error} <button onClick={() => {setError(''); setRetry(n => n + 1);}}>ลองอีกครั้ง</button></div>
    : <p role="status">กำลังโหลดการตั้งค่า Telegram…</p>;

  const shared = draft.source !== '';
  const borrowed = draft.source === 'booking';
  const edit = (change: Partial<Link>) => {
    setDraft({...draft, ...change});
    setStatus('');
    setError('');
    setDirty(true);
  };

  async function save(event: React.FormEvent) {
    event.preventDefault();
    if (!draft || busy) return;
    if (draft.posOn && !draft.primary && !(draft.secondaryAvailable && draft.secondary)) {
      setError('เลือกคลังที่ต้องการรับแจ้งเตือนอย่างน้อยหนึ่งคลัง');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const link = await posRequest<Link>(endpoint, {method: 'PUT', body: JSON.stringify({
        revision: draft.revision, source: draft.source, enabled: draft.posOn,
        primary: draft.primary, secondary: draft.secondary && draft.secondaryAvailable,
        botToken: borrowed ? '' : token.trim(), chatId: draft.posChat.trim(),
      })});
      setDraft(link);
      setToken('');
      setDirty(false);
      setStatus(link.posOn ? 'บันทึกแล้ว · เปิดรับแจ้งเตือน POS' : 'บันทึกแล้ว · ปิดรับแจ้งเตือน POS');
    } catch (e) {
      setError(e instanceof Error ? e.message : 'บันทึกไม่สำเร็จ');
    } finally {
      setBusy(false);
    }
  }

  return <form onSubmit={save} data-pos-editing={dirty} className="max-w-3xl mx-auto rounded-2xl border border-slate-200 bg-white text-sm text-slate-900 dark:border-slate-800 dark:bg-slate-900 dark:text-white">
    <fieldset disabled={busy} className="min-w-0 divide-y divide-slate-100 dark:divide-slate-800">
      <div className="flex flex-wrap gap-4 justify-between items-center p-5">
        <h2 className="flex items-center gap-2 font-bold text-base"><Send className="size-5 text-[var(--pos-accent-text)]"/>Telegram · สต็อกสินค้า</h2>
        <label className="flex items-center gap-2 cursor-pointer font-semibold">
          <input type="checkbox" role="switch" className={checkClass} checked={draft.posOn} onChange={e => edit({posOn:e.target.checked})}/>รับแจ้งเตือน
        </label>
      </div>
      <div className="p-5 space-y-4">
        <label className="flex gap-2 items-center font-semibold"><input className={checkClass} type="checkbox" checked={shared} onChange={e => edit({source:e.target.checked ? 'booking' : ''})}/>ใช้งานร่วมกัน</label>
        {shared && <div>
          <label className="font-medium">ใช้ Bot Token และ Chat ID จาก
            <select className={inputClass} value={draft.source} onChange={e => edit({source:e.target.value as Link['source']})}>
              <option value="booking">ระบบจองสนาม</option><option value="pos">POS</option>
            </select>
          </label>
          <p className="mt-2 text-xs leading-5 text-slate-600 dark:text-slate-300">ทั้งสองระบบจะเปลี่ยนตามต้นทาง กลุ่มเดียวกันจะได้รับสลิปและปุ่มอนุมัติการจองด้วยเมื่อเปิดรับแจ้งเตือนจองสนาม</p>
        </div>}
        {borrowed ? <p className="text-sm break-all">{draft.bookingConfigured ? 'Chat ID จากระบบจองสนาม · ' + draft.bookingChat : 'กรุณาตั้งค่า Telegram ในระบบจองสนามก่อน'}</p> :
          <div className="grid gap-4 sm:grid-cols-2">
            <label className="font-medium">Bot Token<input type="password" className={inputClass} autoComplete="new-password" placeholder={draft.posConfigured ? 'เว้นว่างเพื่อใช้ค่าเดิม' : 'กรอก Bot Token'} value={token} onChange={e => {setToken(e.target.value); edit({});}}/></label>
            <label className="font-medium">Chat ID<input className={inputClass} autoComplete="off" placeholder="กรอก Chat ID" value={draft.posChat} onChange={e => edit({posChat:e.target.value})}/></label>
          </div>}
      </div>
      <div className="p-5 space-y-3">
        <h3 className="flex gap-2 items-center font-semibold"><Bell className="size-4"/>คลังที่ต้องการติดตาม</h3>
        <div className="flex flex-wrap gap-6">
          <label className="flex gap-2 items-center"><input className={checkClass} type="checkbox" checked={draft.primary} onChange={e => edit({primary:e.target.checked})}/>{draft.primaryName}</label>
          <label className="flex gap-2 items-center"><input className={checkClass} type="checkbox" disabled={!draft.secondaryAvailable} checked={draft.secondaryAvailable && draft.secondary} onChange={e => edit({secondary:e.target.checked})}/>{draft.secondaryName}{!draft.secondaryAvailable && ' (ยังไม่เปิดใช้)'}</label>
        </div>
        <p className="text-xs leading-5 text-slate-600 dark:text-slate-300">เปิดครั้งแรกหรือเพิ่มคลัง จะได้รับสรุปรวม 1 ข้อความ จากนั้นจะแจ้งเมื่อถึงเกณฑ์ของสินค้า และอีกครั้งเมื่อหมด</p>
      </div>
      <div className="flex flex-wrap justify-end items-center gap-3 p-5">
        {status && <p role="status">{status}</p>}
        {error && <p role="alert" className="text-red-600 dark:text-red-300">{error}</p>}
        <button type="submit" disabled={!dirty || busy} className="pos-accent-fill bg-emerald-600 text-white font-bold px-5 py-2.5 rounded-xl inline-flex gap-2 items-center disabled:opacity-50"><Save className="size-4"/>{busy ? 'กำลังบันทึก…' : 'บันทึก Telegram'}</button>
      </div>
    </fieldset>
  </form>;
}

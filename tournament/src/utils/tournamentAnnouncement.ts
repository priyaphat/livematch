import { apiFetchBlob } from '../services/api';

async function playChime() {
  const AudioContextClass = window.AudioContext ||
    (window as typeof window & { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
  if (!AudioContextClass) return;
  const context = new AudioContextClass();
  try {
    if (context.state === 'suspended') await context.resume();
    const now = context.currentTime;
    const gain = context.createGain();
    gain.connect(context.destination);
    gain.gain.setValueAtTime(0.0001, now);
    gain.gain.exponentialRampToValueAtTime(0.16, now + 0.025);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + 0.48);
    [880, 1174.66].forEach((frequency, index) => {
      const oscillator = context.createOscillator();
      oscillator.type = 'sine';
      oscillator.frequency.setValueAtTime(frequency, now + index * 0.12);
      oscillator.connect(gain);
      oscillator.start(now + index * 0.12);
      oscillator.stop(now + index * 0.12 + 0.22);
    });
    await new Promise((resolve) => window.setTimeout(resolve, 560));
  } finally {
    await context.close().catch(() => undefined);
  }
}

function playAudioBlob(blob: Blob) {
  return new Promise<void>((resolve, reject) => {
    const url = URL.createObjectURL(blob);
    const audio = new Audio(url);
    const cleanup = () => URL.revokeObjectURL(url);
    audio.addEventListener('ended', () => { cleanup(); resolve(); }, { once: true });
    audio.addEventListener('error', () => { cleanup(); reject(new Error('ไม่สามารถเล่นเสียง Google TTS ได้')); }, { once: true });
    audio.play().catch((error) => { cleanup(); reject(error); });
  });
}

export async function playTournamentAnnouncement(matchId: string): Promise<'google'> {
  const cloudAudio = apiFetchBlob('/api/announcement-audio', {
    method: 'POST',
    body: JSON.stringify({ matchId }),
  });
  await playChime().catch(() => undefined);
  const blob = await cloudAudio;
  await playAudioBlob(blob);
  return 'google';
}

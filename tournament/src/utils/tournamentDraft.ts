import type { Tournament } from '../types/tournament';

const same = (left: unknown, right: unknown) => JSON.stringify(left) === JSON.stringify(right);

/** Preserve local unsaved fields when an unrelated server update arrives. */
export function reconcileTournamentDraft(base: Tournament, draft: Tournament, latest: Tournament) {
  if (base.id !== latest.id) return { draft: structuredClone(latest), conflict: false };
  const merged = structuredClone(latest);
  const baseRecord = base as unknown as Record<string, unknown>;
  const draftRecord = draft as unknown as Record<string, unknown>;
  const latestRecord = latest as unknown as Record<string, unknown>;
  const mergedRecord = merged as unknown as Record<string, unknown>;
  for (const key of Object.keys(draftRecord)) {
    if (key === 'version' || same(draftRecord[key], baseRecord[key])) continue;
    if (!same(latestRecord[key], baseRecord[key]) && !same(latestRecord[key], draftRecord[key])) {
      return { draft, conflict: true };
    }
    mergedRecord[key] = draftRecord[key];
  }
  return { draft: merged, conflict: false };
}

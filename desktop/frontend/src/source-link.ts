// SPDX-License-Identifier: Apache-2.0
import type { PlaybackIdentity } from './playback';

export type SourceLink = PlaybackIdentity & {
  sourceDigest: string;
  seconds: number;
  text?: string;
};

export type OpenSource = (source: SourceLink, returnFocus: HTMLElement) => void;
export type OpenRelationships = (entityID: string, origin?: HTMLElement) => void;

export function clockSeconds(value?: string) {
  if (!value || !/^\d+$/.test(value)) return undefined;
  const micros = Number(value);
  return Number.isSafeInteger(micros) ? micros / 1_000_000 : undefined;
}

export function clockLabel(seconds: number) {
  const whole = Math.floor(seconds);
  const minutes = Math.floor(whole / 60);
  const fraction = seconds.toFixed(6).split('.')[1].replace(/0+$/, '');
  return `${minutes}:${String(whole % 60).padStart(2, '0')}${fraction ? '.' + fraction : ''}`;
}

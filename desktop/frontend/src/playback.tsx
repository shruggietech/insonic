// SPDX-License-Identifier: Apache-2.0
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Client, result } from './client';
import { Button } from './components';

export type PlaybackIdentity = {
  mediaID: string;
  mediaRevision: number;
  recordingRevision: number;
  documentDigest: string;
  streamIndex?: number;
};

type Delivery = {
  url: string;
  mime_type: string;
  preview?: boolean;
  timeline_offset_seconds?: number;
};

type Ticket = Delivery & { seek?: number };

type Preparation = {
  key: string;
  workspace: string;
  opening: Promise<Delivery>;
  delivery?: Delivery;
  verification?: Promise<void>;
  released?: boolean;
};

function identityKey(workspace: string, request: PlaybackIdentity) {
  return JSON.stringify([workspace, request.mediaID, request.mediaRevision,
    request.recordingRevision, request.documentDigest, request.streamIndex]);
}

export function usePlayback(client: Client, onInvalidated?: () => void) {
  const [ticket, setTicket] = useState<Ticket>();
  const media = useRef<HTMLMediaElement | null>(null);
  const active = useRef<Preparation | undefined>(undefined);
  const opening = useRef(new Map<string, Preparation>());
  const requestNumber = useRef(0);
  const mounted = useRef(false);
  const onInvalidatedRef = useRef(onInvalidated);

  useLayoutEffect(() => { onInvalidatedRef.current = onInvalidated; });

  function close(preparation: Preparation | undefined) {
    if (!preparation?.delivery || preparation.released) return;
    preparation.released = true;
    void client.bridge.ClosePlayback(preparation.delivery.url).catch(() => {});
  }

  function releaseActive(pauseBuffered: boolean) {
    requestNumber.current++;
    const previous = active.current;
    active.current = undefined;
    if (media.current && (pauseBuffered || !media.current.paused)) media.current.pause();
    close(previous);
    setTicket(undefined);
  }

  function clear() { releaseActive(false); }

  function keepOnly(request: PlaybackIdentity) {
    if (active.current && active.current.key !== identityKey(client.workspace, request)) clear();
  }

  function isCurrent(preparation: Preparation) {
    return mounted.current && active.current === preparation && client.workspace === preparation.workspace;
  }

  function invalidate(preparation: Preparation) {
    if (!isCurrent(preparation)) return;
    releaseActive(true);
    onInvalidatedRef.current?.();
  }

  function verify(preparation: Preparation, delivery: Delivery) {
    preparation.verification ??= client.bridge.VerifyPlayback(delivery.url).then(response => {
      if (response.workspace_id && response.workspace_id !== preparation.workspace)
        throw new Error('The playback workspace changed.');
      if (result(response)?.valid !== true) throw new Error('Playback is no longer available.');
    }).finally(() => { preparation.verification = undefined; });
    return preparation.verification;
  }

  async function prepare(workspace: string, request: PlaybackIdentity) {
    const { mediaID, mediaRevision, recordingRevision, documentDigest, streamIndex } = request;
    let response;
    if (streamIndex === undefined) {
      response = await client.bridge.Playback(mediaID, mediaRevision, recordingRevision, documentDigest);
    } else {
      if (!client.bridge.PlaybackTrack) throw new Error('The selected audio track is unavailable.');
      response = await client.bridge.PlaybackTrack(mediaID, mediaRevision, recordingRevision, documentDigest, streamIndex);
    }
    const delivery: Delivery = result(response);
    if (!delivery?.url) throw new Error('Playback is no longer available.');
    if (response.workspace_id && response.workspace_id !== workspace) {
      void client.bridge.ClosePlayback(delivery.url).catch(() => {});
      throw new Error('The playback workspace changed.');
    }
    return delivery;
  }

  async function play(request: PlaybackIdentity, seek?: number) {
    const workspace = client.workspace;
    const key = identityKey(workspace, request);
    keepOnly(request);
    const number = ++requestNumber.current;
    let preparation = active.current;
    if (!preparation) {
      preparation = opening.current.get(key);
      if (!preparation || preparation.released) {
        const pending: Preparation = {
          key, workspace,
          opening: prepare(workspace, request).then(delivery => {
            pending.delivery = delivery;
            if (!isCurrent(pending)) close(pending);
            return delivery;
          }).finally(() => {
            if (opening.current.get(key) === pending) opening.current.delete(key);
          }),
        };
        opening.current.set(key, pending);
        preparation = pending;
      }
      active.current = preparation;
    }
    const existing = preparation.delivery;
    try {
      if (existing) await verify(preparation, existing);
      const delivery = existing ?? await preparation.opening;
      if (number === requestNumber.current && isCurrent(preparation)) setTicket({ ...delivery, seek });
    } catch (error) {
      if (number !== requestNumber.current || !isCurrent(preparation)) return;
      if (existing) {
        invalidate(preparation);
        if (onInvalidatedRef.current) return;
      } else {
        clear();
      }
      throw error;
    }
  }

  useLayoutEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      const previous = active.current;
      active.current = undefined;
      close(previous);
    };
  }, [client]);

  useEffect(() => {
    const preparation = active.current;
    if (!preparation?.delivery || preparation.delivery.url !== ticket?.url) return;
    const delivery = preparation.delivery;
    const timer = setInterval(() => {
      if (isCurrent(preparation)) void verify(preparation, delivery).catch(() => invalidate(preparation));
    }, 5000);
    return () => clearInterval(timer);
  }, [ticket?.url]);

  return { play, clear, keepOnly, ticket, media };
}

export function PlaybackPlayer({ controller, audioLabel, videoLabel, forceVideo, onDecodeError }: {
  controller: ReturnType<typeof usePlayback>;
  audioLabel?: string;
  videoLabel?: string;
  forceVideo?: boolean;
  onDecodeError?: () => void;
}) {
  const { ticket, media } = controller;
  const pendingSeek = useRef<{ url: string; seconds: number } | undefined>(undefined);
  const [playing, setPlaying] = useState(false);
  const [error, setError] = useState('');
  const applySeek = () => {
    const pending = pendingSeek.current, node = media.current;
    if (pending && node?.getAttribute('src') === pending.url) node.currentTime = pending.seconds;
  };
  const confirmSeek = () => {
    const pending = pendingSeek.current, node = media.current;
    if (pending && node?.getAttribute('src') === pending.url && node.readyState >= 2 &&
        !node.seeking && Math.abs(node.currentTime - pending.seconds) < 0.001) pendingSeek.current = undefined;
  };

  // Keep a source-clock seek pending until the decoder confirms it. Reuse
  // keeps ongoing playback position intact once the elected seek is applied.
  useLayoutEffect(() => {
    pendingSeek.current = ticket?.seek === undefined ? undefined : {
      url: ticket.url, seconds: Math.max(0, ticket.seek - (ticket.timeline_offset_seconds ?? 0)),
    };
    if (media.current && media.current.readyState >= 1) applySeek();
  }, [ticket]);
  useLayoutEffect(() => {
    setPlaying(false);
    setError('');
  }, [ticket?.url]);

  if (!ticket) return null;
  const video = forceVideo || ticket.mime_type.startsWith('video/');
  const bind = (node: HTMLMediaElement | null) => { media.current = node; };
  const toggle = async () => {
    const source = media.current;
    if (!source) return;
    setError('');
    if (!source.paused) {
      source.pause();
      return;
    }
    try {
      await source.play();
    } catch {
      if (media.current === source) setError('Playback could not start. Check the source or try again.');
    }
  };
  const events = {
    onLoadedMetadata: applySeek, onLoadedData: applySeek, onCanPlay: applySeek,
    onSeeked: confirmSeek, onPlaying: () => setPlaying(true),
    onPause: () => setPlaying(false), onEnded: () => setPlaying(false),
  };
  return <>
    <Button variant="secondary" onClick={() => void toggle()}>{playing ? 'Pause' : 'Start'} playback</Button>
    <div role="status" className="view-status">{error}</div>
    {video ? <video key={ticket.url} ref={bind} src={ticket.url} controls aria-label={videoLabel}
      onError={onDecodeError} {...events} />
      : <audio key={ticket.url} ref={bind} src={ticket.url} controls aria-label={audioLabel} {...events} />}
  </>;
}
